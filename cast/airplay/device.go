// Package airplay implements the AirPlay 1 (RAOP) sender side used by the
// 投屏 feature: mDNS discovery of _airplay._tcp / _raop._tcp receivers, the
// RTSP/RAOP handshake (OPTIONS/ANNOUNCE/SETUP/RECORD/FLUSH/TEARDOWN), NTP-style
// timing, RTP audio with a pure-Go ALAC encoder, and optional RSA/AES-CBC
// encryption.
//
// 能力边界（Phase 1）：
//   - 只实现 AirPlay 1 / RAOP。AirPlay 2 的 HomeKit pair-setup/pair-verify、
//     FairPlay 加密、二进制 plist SETUP、PTP 时钟均未实现；遇到只公布
//     _airplay._tcp（无 RAOP 端口）或 et 只含 FairPlay(3/4/5) 的设备会明确
//     拒绝连接，不伪造可用。
//   - ALAC 编码器输出合法的 ALAC uncompressed/escape 帧（无损但未压缩，
//     44.1 kHz / 16-bit / stereo 约 1.45 Mbps）；压缩预测留给后续阶段。
//   - Apple-Challenge 按 RAOP 惯例发送，但不校验 Apple-Response（发送端
//     不需要它来推流）；RSA-OAEP 只用于 SDP 的 a=rsaaeskey 会话密钥交换。
package airplay

import (
	"encoding/hex"
	"fmt"
	"net"
	"strconv"
	"strings"
)

// Device is a discovered AirPlay/RAOP receiver, merged from its _airplay._tcp
// and _raop._tcp DNS-SD records when both exist.
type Device struct {
	// ID is the canonical device identifier from the TXT `deviceid` field or
	// the RAOP instance name, formatted as AA:BB:CC:DD:EE:FF.
	ID string
	// Protocol is always "AirPlay" for discovered devices (the UI uses it to
	// distinguish AirPlay from DLNA entries).
	Protocol string
	// Name is the human-readable service name.
	Name string
	// Model is the TXT `model` (AirPlay) or `am` (RAOP) value.
	Model string
	// Manufacturer is the AirPlay TXT `manufacturer` value when present.
	Manufacturer string
	// Addresses are the resolved IPv4/IPv6 addresses of the receiver.
	Addresses []net.IP
	// Port is the AirPlay RTSP port from _airplay._tcp (0 when unknown).
	Port int
	// RAOPPort is the RTSP port from _raop._tcp (0 when no RAOP record).
	RAOPPort int
	// Features is the 64-bit AirPlay feature mask (AirPlay `features`, RAOP `ft`).
	Features uint64
	// Flags is the status/system flags from `flags` (AirPlay) or `sf` (RAOP).
	Flags uint64
	// RequiresPassword is true when the TXT `pw` field marks a password.
	RequiresPassword bool
	// EncryptionTypes is the RAOP `et` list: 0=none, 1=RSA, 3/5=FairPlay,
	// 4=MFiSAP.
	EncryptionTypes []int
	// Codecs is the RAOP `cn` list: 0=PCM, 1=ALAC, 2=AAC, 3=AAC-ELD.
	Codecs []int
	// SourceVersion is `srcvers` (AirPlay) or `vs` (RAOP).
	SourceVersion string
	// ProtocolVersion is the AirPlay `protovers` value.
	ProtocolVersion string
}

// SupportsPhase1 reports whether this device can be driven by the Phase 1
// RAOP sender. It returns a user-facing reason when unsupported.
func (d Device) SupportsPhase1() (bool, string) {
	if d.RAOPPort <= 0 {
		return false, "仅 AirPlay 2（Phase1 不支持配对/FairPlay）"
	}
	if len(d.EncryptionTypes) == 0 {
		// Legacy RAOP receivers often omit `et`; treat as plaintext-capable.
		return true, ""
	}
	rsa := false
	for _, et := range d.EncryptionTypes {
		switch et {
		case 0:
			return true, ""
		case 1:
			rsa = true
		}
	}
	if rsa {
		return true, ""
	}
	return false, "设备只支持 FairPlay 加密（Phase1 不支持）"
}

// SupportsRSA reports whether the receiver advertised RAOP RSA key exchange
// (et contains 1). Plaintext is used otherwise.
func (d Device) SupportsRSA() bool {
	for _, et := range d.EncryptionTypes {
		if et == 1 {
			return true
		}
	}
	return false
}

// BestAddress prefers IPv4 then a non-link-local IPv6 address.
func (d Device) BestAddress() net.IP {
	for _, ip := range d.Addresses {
		if ip4 := ip.To4(); ip4 != nil {
			return ip4
		}
	}
	for _, ip := range d.Addresses {
		if ip.To16() != nil && !ip.IsLinkLocalUnicast() {
			return ip
		}
	}
	if len(d.Addresses) > 0 {
		return d.Addresses[0]
	}
	return nil
}

// RTSPPort is the port used for the RAOP handshake.
func (d Device) RTSPPort() int {
	if d.RAOPPort > 0 {
		return d.RAOPPort
	}
	return d.Port
}

// Detail renders the one-line protocol/model description shown in the UI.
func (d Device) Detail() string {
	parts := make([]string, 0, 3)
	if d.Model != "" {
		parts = append(parts, d.Model)
	}
	if d.Manufacturer != "" && d.Manufacturer != d.Model {
		parts = append(parts, d.Manufacturer)
	}
	parts = append(parts, "AirPlay")
	if ok, reason := d.SupportsPhase1(); !ok {
		parts = append(parts, reason)
	} else if d.RequiresPassword {
		parts = append(parts, "需要密码")
	}
	return strings.Join(parts, " · ")
}

// normalizeMAC parses colon/hyphen-separated or bare 12-hex MAC strings into
// uppercase AA:BB:CC:DD:EE:FF form.
func normalizeMAC(s string) (string, bool) {
	s = strings.TrimSpace(s)
	s = strings.ReplaceAll(s, "-", ":")
	if !strings.Contains(s, ":") {
		if len(s) != 12 {
			return "", false
		}
		var b strings.Builder
		for i := 0; i < 12; i += 2 {
			if i > 0 {
				b.WriteByte(':')
			}
			b.WriteString(strings.ToUpper(s[i : i+2]))
		}
		s = b.String()
	}
	parts := strings.Split(s, ":")
	if len(parts) != 6 {
		return "", false
	}
	for _, p := range parts {
		if len(p) != 2 {
			return "", false
		}
		if _, err := strconv.ParseUint(p, 16, 8); err != nil {
			return "", false
		}
	}
	return strings.ToUpper(s), true
}

// ParseFeatures parses a 64-bit AirPlay feature mask in the DNS-SD form
// "0xLOWER,0xUPPER", or a single 0x/decimal value (legacy `sf`).
func ParseFeatures(s string) (uint64, error) {
	s = strings.TrimSpace(s)
	if s == "" {
		return 0, fmt.Errorf("airplay: 空 features")
	}
	parts := strings.SplitN(s, ",", 2)
	parse := func(v string) (uint64, error) {
		v = strings.TrimSpace(v)
		if strings.HasPrefix(v, "0x") || strings.HasPrefix(v, "0X") {
			n, err := strconv.ParseUint(v[2:], 16, 64)
			if err != nil {
				return 0, fmt.Errorf("airplay: 无效 features %q", s)
			}
			return n, nil
		}
		// Bare all-digit values in the legacy `sf` field are decimal; bare
		// hex letters are hex (matches upstream parse_legacy_features).
		allDigits := true
		for _, r := range v {
			if r < '0' || r > '9' {
				allDigits = false
				break
			}
		}
		base := 16
		if allDigits {
			base = 10
		}
		n, err := strconv.ParseUint(v, base, 64)
		if err != nil {
			return 0, fmt.Errorf("airplay: 无效 features %q", s)
		}
		return n, nil
	}
	lo, err := parse(parts[0])
	if err != nil {
		return 0, err
	}
	if len(parts) == 1 {
		return lo, nil
	}
	hi, err := parse(parts[1])
	if err != nil {
		return 0, err
	}
	return lo | hi<<32, nil
}

// parseHexOrDecimal parses `flags`/`sf` values.
func parseHexOrDecimal(s string) uint64 {
	s = strings.TrimSpace(s)
	if s == "" {
		return 0
	}
	if strings.HasPrefix(s, "0x") || strings.HasPrefix(s, "0X") {
		n, _ := strconv.ParseUint(s[2:], 16, 64)
		return n
	}
	if n, err := strconv.ParseUint(s, 10, 64); err == nil {
		return n
	}
	n, _ := strconv.ParseUint(s, 16, 64)
	return n
}

// parseIntList parses comma-separated decimal byte lists (`et`, `cn`).
func parseIntList(s string) []int {
	if strings.TrimSpace(s) == "" {
		return nil
	}
	var out []int
	for _, part := range strings.Split(s, ",") {
		n, err := strconv.Atoi(strings.TrimSpace(part))
		if err == nil && n >= 0 && n <= 255 {
			out = append(out, n)
		}
	}
	return out
}

// parsePublicKey decodes a 32-byte Ed25519 public key from hex, when needed
// for future pairing phases. Phase 1 only records discovery-level presence.
func parsePublicKey(s string) ([]byte, bool) {
	s = strings.TrimSpace(s)
	if len(s) != 64 {
		return nil, false
	}
	b, err := hex.DecodeString(s)
	if err != nil || len(b) != 32 {
		return nil, false
	}
	return b, true
}
