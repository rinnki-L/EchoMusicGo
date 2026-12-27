// Package cast implements the UPnP/DLNA audio-casting core used by the 投屏
// feature: SSDP discovery of MediaRenderer devices, device-description parsing,
// SOAP AVTransport / RenderingControl control, and a small HTTP media relay that
// lets a renderer pull the current track (with Range) from the app.
//
// Pure Go, standard library only, no cgo. The protocol is ported from
// EchoMusicNext crates/echo-upnp (the Rust thin wrapper over vendored rupnp) and
// the Qt host's services/playback/cast (SsdpDiscovery / DlnaSession). Only the
// parts a Go desktop app needs are reproduced: SSDP search + description fetch +
// SOAP action, plus our own Range-capable relay (the Qt host used a separate
// NetworkPreferences media server; here the relay plays that role).
//
// AirPlay (RAOP) is intentionally NOT implemented: a faithful sender needs
// FairPlay/HomeKit pairing, an encrypted RTSP handshake, ALAC encoding and NTP/PTP
// timing sync. None of that is reproducible in pure Go within this track, and
// faking it would be a broken promise, so only DLNA/UPnP is offered.
package cast

import (
	"errors"
	"fmt"
	"strconv"
	"strings"
	"time"
)

// Errors returned by the cast core. Messages stay short and never embed URLs,
// signed query strings, tokens or headers (AGENTS.md「错误与日志不写凭证」).
var (
	ErrNoAVTransport = errors.New("cast: 设备没有 AVTransport，不能播放")
	ErrNoDescription = errors.New("cast: 无法获取设备描述")
	ErrBadURL        = errors.New("cast: 设备地址无效")
	ErrNoLANAddress  = errors.New("cast: 无法确定本机局域网地址")
	ErrNotConnected  = errors.New("cast: 尚未连接投放设备")
	ErrActionFailed  = errors.New("cast: 投放设备拒绝了操作")
	ErrSessionClosed = errors.New("cast: 投放会话已关闭")
)

// Source is a resolved audio source the relay fetches on the renderer's behalf.
// Headers carry any extra request headers the upstream CDN needs (e.g. UA). The
// signed query already lives in URL and is never logged.
type Source struct {
	URL     string
	Headers map[string]string
}

// Media is the metadata the renderer shows for the loaded track.
type Media struct {
	Title    string
	Artist   string
	Album    string
	CoverURL string
	Duration time.Duration
	MIME     string
}

// Status is a point-in-time view of a renderer session. Volume < 0 means the
// renderer did not report one.
type Status struct {
	Loaded   bool
	Playing  bool
	Position time.Duration
	Duration time.Duration
	Volume   float64
}

// formatTime renders a duration as the DLNA "H+:MM:SS" form used by Seek and by
// DIDL res@duration (DlnaSession::formatTime).
func formatTime(d time.Duration) string {
	s := int64(d / time.Second)
	if s < 0 {
		s = 0
	}
	return fmt.Sprintf("%d:%02d:%02d", s/3600, s/60%60, s%60)
}

// parseTime parses "H+:MM:SS[.fff]" into a duration. Returns an error for
// malformed or out-of-range values (DlnaSession::parseTime bounds).
func parseTime(v string) (time.Duration, error) {
	v = strings.TrimSpace(v)
	parts := strings.Split(v, ":")
	if len(parts) != 3 {
		return 0, fmt.Errorf("cast: 时间格式无效")
	}
	h, err := strconv.ParseInt(parts[0], 10, 64)
	if err != nil || h < 0 || h > 1000000 {
		return 0, fmt.Errorf("cast: 时间格式无效")
	}
	m, err := strconv.Atoi(parts[1])
	if err != nil || m < 0 || m >= 60 {
		return 0, fmt.Errorf("cast: 时间格式无效")
	}
	sec, err := strconv.ParseFloat(parts[2], 64)
	if err != nil || sec < 0 || sec >= 60 {
		return 0, fmt.Errorf("cast: 时间格式无效")
	}
	return time.Duration(h)*time.Hour +
		time.Duration(m)*time.Minute +
		time.Duration(sec*float64(time.Second)), nil
}
