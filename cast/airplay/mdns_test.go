package airplay

import (
	"encoding/binary"
	"net"
	"strings"
	"testing"
	"time"
)

func TestParseFeatures(t *testing.T) {
	got, err := ParseFeatures("0x445F8A00,0x1C340")
	if err != nil {
		t.Fatalf("ParseFeatures: %v", err)
	}
	if want := uint64(0x1C340445F8A00); got != want {
		t.Fatalf("features=%#x want %#x", got, want)
	}
	if got&(1<<9) == 0 {
		t.Error("audio bit not set")
	}
	if got&(1<<40) == 0 {
		t.Error("buffered audio bit not set")
	}
	if n, err := ParseFeatures("0x200"); err != nil || n != 0x200 {
		t.Fatalf("single features=%#x err=%v", n, err)
	}
	if n, err := ParseFeatures("512"); err != nil || n != 512 {
		t.Fatalf("decimal features=%#x err=%v", n, err)
	}
	for _, bad := range []string{"", "0x", "zz"} {
		if _, err := ParseFeatures(bad); err == nil {
			t.Errorf("ParseFeatures(%q) expected error", bad)
		}
	}
}

func TestNormalizeMAC(t *testing.T) {
	for _, in := range []string{"aa:bb:cc:dd:ee:ff", "AA-BB-CC-DD-EE-FF", "aabbccddeeff"} {
		got, ok := normalizeMAC(in)
		if !ok || got != "AA:BB:CC:DD:EE:FF" {
			t.Errorf("normalizeMAC(%q)=%q,%v", in, got, ok)
		}
	}
	for _, bad := range []string{"", "aabbccddee", "zz:bb:cc:dd:ee:ff"} {
		if _, ok := normalizeMAC(bad); ok {
			t.Errorf("normalizeMAC(%q) should fail", bad)
		}
	}
}

func TestDeviceSupportsPhase1(t *testing.T) {
	cases := []struct {
		name string
		dev  Device
		ok   bool
	}{
		{"no-raop", Device{Port: 7000}, false},
		{"plaintext", Device{RAOPPort: 5000, EncryptionTypes: []int{0}}, true},
		{"rsa", Device{RAOPPort: 5000, EncryptionTypes: []int{0, 1}}, true},
		{"unknown-et", Device{RAOPPort: 5000}, true},
		{"fairplay-only", Device{RAOPPort: 5000, EncryptionTypes: []int{3, 5}}, false},
		{"ipv6-only", Device{RAOPPort: 5000, Addresses: []net.IP{net.ParseIP("fe80::1")}}, false},
		{"dual-stack", Device{RAOPPort: 5000, Addresses: []net.IP{net.ParseIP("fe80::1"), net.ParseIP("192.168.1.20")}}, true},
	}
	for _, c := range cases {
		ok, reason := c.dev.SupportsPhase1()
		if ok != c.ok {
			t.Errorf("%s: SupportsPhase1=%v (%s) want %v", c.name, ok, reason, c.ok)
		}
		if !ok && reason == "" {
			t.Errorf("%s: unsupported without reason", c.name)
		}
	}
}

func TestDeviceBestAddress(t *testing.T) {
	d := Device{Addresses: []net.IP{net.ParseIP("fe80::1"), net.ParseIP("192.168.1.20")}}
	if got := d.BestAddress().String(); got != "192.168.1.20" {
		t.Fatalf("BestAddress=%s", got)
	}
}

// --- DNS packet fixtures -------------------------------------------------

func dnsNameWire(name string) []byte {
	var out []byte
	for _, label := range splitDNSName(name) {
		out = append(out, byte(len(label)))
		out = append(out, label...)
	}
	return append(out, 0)
}

func splitDNSName(name string) []string {
	var labels []string
	for _, label := range strings.Split(name, ".") {
		if label != "" {
			labels = append(labels, label)
		}
	}
	return labels
}

func dnsRR(name string, typ uint16, ttl uint32, rdata []byte) []byte {
	var out []byte
	out = append(out, dnsNameWire(name)...)
	fixed := make([]byte, 10)
	binary.BigEndian.PutUint16(fixed[0:2], typ)
	binary.BigEndian.PutUint16(fixed[2:4], 0x8001) // IN + cache flush
	binary.BigEndian.PutUint32(fixed[4:8], ttl)
	binary.BigEndian.PutUint16(fixed[8:10], uint16(len(rdata)))
	out = append(out, fixed...)
	return append(out, rdata...)
}

func srvRData(port uint16, target string) []byte {
	var out []byte
	fixed := make([]byte, 6)
	binary.BigEndian.PutUint16(fixed[4:6], port)
	out = append(out, fixed...)
	return append(out, dnsNameWire(target)...)
}

func txtRData(kv ...string) []byte {
	var out []byte
	for _, s := range kv {
		out = append(out, byte(len(s)))
		out = append(out, s...)
	}
	return out
}

func dnsPacket(records ...[]byte) []byte {
	hdr := make([]byte, 12)
	binary.BigEndian.PutUint16(hdr[2:4], 0x8400)
	binary.BigEndian.PutUint16(hdr[6:8], uint16(len(records)))
	out := append([]byte(nil), hdr...)
	for _, r := range records {
		out = append(out, r...)
	}
	return out
}

func TestParseDNSPacketAndMerge(t *testing.T) {
	const (
		apInst   = "客厅音箱._airplay._tcp.local"
		raopInst = "AABBCCDDEEFF@客厅音箱._raop._tcp.local"
		host     = "living-room.local"
	)
	records := [][]byte{
		dnsRR("_airplay._tcp.local", dnsTypePTR, 120, dnsNameWire(apInst)),
		dnsRR(apInst, dnsTypeSRV, 120, srvRData(7000, host)),
		dnsRR(apInst, dnsTypeTXT, 120, txtRData(
			"deviceid=AA:BB:CC:DD:EE:FF",
			"features=0x445F8A00,0x1C340",
			"model=AudioAccessory5,1",
			"srcvers=366.0",
		)),
		dnsRR("_raop._tcp.local", dnsTypePTR, 120, dnsNameWire(raopInst)),
		dnsRR(raopInst, dnsTypeSRV, 120, srvRData(5000, host)),
		dnsRR(raopInst, dnsTypeTXT, 120, txtRData(
			"et=0,1",
			"cn=0,1",
			"am=AudioAccessory5,1",
			"vs=366.0",
		)),
		dnsRR(host, dnsTypeA, 120, []byte{192, 168, 1, 23}),
	}
	parsed, err := parseDNSPacket(dnsPacket(records...))
	if err != nil {
		t.Fatalf("parseDNSPacket: %v", err)
	}
	cache := newMDNSCache()
	if !cache.apply(parsed, time.Now()) {
		t.Fatal("cache.apply reported no relevant records")
	}
	devs := cache.buildDevices(time.Now())
	if len(devs) != 1 {
		t.Fatalf("devices=%d want 1: %+v", len(devs), devs)
	}
	d := devs[0]
	if d.ID != "AA:BB:CC:DD:EE:FF" || d.Name != "客厅音箱" || d.Protocol != "AirPlay" {
		t.Fatalf("device=%+v", d)
	}
	if d.Port != 7000 || d.RAOPPort != 5000 {
		t.Fatalf("ports=%d/%d", d.Port, d.RAOPPort)
	}
	if d.Model != "AudioAccessory5,1" || d.SourceVersion != "366.0" {
		t.Fatalf("model/source=%q/%q", d.Model, d.SourceVersion)
	}
	if len(d.Addresses) != 1 || d.Addresses[0].String() != "192.168.1.23" {
		t.Fatalf("addresses=%v", d.Addresses)
	}
	if len(d.EncryptionTypes) != 2 || d.EncryptionTypes[1] != 1 {
		t.Fatalf("et=%v", d.EncryptionTypes)
	}
	if ok, reason := d.SupportsPhase1(); !ok {
		t.Fatalf("supports: %s", reason)
	}
}

func TestMDNSDisplayNamePreservesCase(t *testing.T) {
	const (
		apInst = "Living Room._airplay._tcp.local"
		host   = "living-room.local"
	)
	records := [][]byte{
		dnsRR("_airplay._tcp.local", dnsTypePTR, 120, dnsNameWire(apInst)),
		dnsRR(apInst, dnsTypeSRV, 120, srvRData(7000, host)),
		dnsRR(apInst, dnsTypeTXT, 120, txtRData("deviceid=AA:BB:CC:DD:EE:FF")),
		dnsRR(host, dnsTypeA, 120, []byte{192, 168, 1, 23}),
	}
	parsed, err := parseDNSPacket(dnsPacket(records...))
	if err != nil {
		t.Fatal(err)
	}
	cache := newMDNSCache()
	now := time.Now()
	if !cache.apply(parsed, now) {
		t.Fatal("apply reported no change")
	}
	devs := cache.buildDevices(now)
	if len(devs) != 1 || devs[0].Name != "Living Room" {
		t.Fatalf("显示名大小写丢失: %+v", devs)
	}
}

func TestMDNSTTLZeroDeletesRecords(t *testing.T) {
	const (
		apInst = "客厅音箱._airplay._tcp.local"
		host   = "living-room.local"
	)
	add := func(ttl uint32) [][]byte {
		return [][]byte{
			dnsRR("_airplay._tcp.local", dnsTypePTR, ttl, dnsNameWire(apInst)),
			dnsRR(apInst, dnsTypeSRV, ttl, srvRData(7000, host)),
			dnsRR(apInst, dnsTypeTXT, ttl, txtRData("deviceid=AA:BB:CC:DD:EE:FF")),
			dnsRR(host, dnsTypeA, ttl, []byte{192, 168, 1, 23}),
		}
	}
	now := time.Now()
	cache := newMDNSCache()
	addRecords, err := parseDNSPacket(dnsPacket(add(120)...))
	if err != nil {
		t.Fatal(err)
	}
	if !cache.apply(addRecords, now) {
		t.Fatal("apply add reported no change")
	}
	if devs := cache.buildDevices(now); len(devs) != 1 {
		t.Fatalf("devices=%d want 1", len(devs))
	}

	goodbye, err := parseDNSPacket(dnsPacket(add(0)...))
	if err != nil {
		t.Fatal(err)
	}
	if !cache.apply(goodbye, now) {
		t.Fatal("TTL=0 goodbye should report a change")
	}
	if devs := cache.buildDevices(now); len(devs) != 0 {
		t.Fatalf("TTL=0 后设备仍在: %+v", devs)
	}
}

func TestReadDNSNameCompression(t *testing.T) {
	name := "_airplay._tcp.local"
	data := dnsNameWire(name)
	ptr := []byte{0xC0, 0x00}
	data = append(data, ptr...)
	got, next, err := readDNSName(data, len(data)-2)
	if err != nil {
		t.Fatalf("readDNSName: %v", err)
	}
	if got != name || next != len(data) {
		t.Fatalf("got=%q next=%d want %q end=%d", got, next, name, len(data))
	}
}

func TestParseTXTEmptyValueAndMalformed(t *testing.T) {
	raw := txtRData("flags=0x4", "model=MacBookPro18,3", "noequals")
	txt := parseTXT(raw)
	if txt["flags"] != "0x4" || txt["model"] != "MacBookPro18,3" {
		t.Fatalf("txt=%v", txt)
	}
	if v, ok := txt["noequals"]; !ok || v != "" {
		t.Fatalf("noequals=%q,%v", v, ok)
	}
	if _, err := parseDNSPacket([]byte{1, 2}); err == nil {
		t.Fatal("short packet should fail")
	}
}
