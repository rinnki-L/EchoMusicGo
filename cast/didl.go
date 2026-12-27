package cast

// DIDL-Lite 元数据构造（DlnaSession::metadata）：把当前曲目渲染成
// <DIDL-Lite><item>…<res>，作为 SetAVTransportURI 的 CurrentURIMetaData。设备
// 据此在屏幕上显示标题/歌手/专辑/封面与时长。

import (
	"bytes"
	"encoding/xml"
	"strings"
)

const (
	didlNS = "urn:schemas-upnp-org:metadata-1-0/DIDL-Lite/"
	dcNS   = "http://purl.org/dc/elements/1.1/"
	upnpNS = "urn:schemas-upnp-org:metadata-1-0/upnp/"
)

// buildDIDL builds the DIDL-Lite document for media served at mediaURL.
func buildDIDL(m Media, mediaURL string) string {
	var b bytes.Buffer
	b.WriteString(`<DIDL-Lite xmlns="` + didlNS + `" xmlns:dc="` + dcNS + `" xmlns:upnp="` + upnpNS + `">`)
	b.WriteString(`<item id="0" parentID="0" restricted="1">`)
	writeTextElement(&b, "dc:title", m.Title)
	b.WriteString(`<upnp:class>object.item.audioItem.musicTrack</upnp:class>`)
	if m.Artist != "" {
		writeTextElement(&b, "upnp:artist", m.Artist)
	}
	if m.Album != "" {
		writeTextElement(&b, "upnp:album", m.Album)
	}
	if m.CoverURL != "" {
		writeTextElement(&b, "upnp:albumArtURI", m.CoverURL)
	}
	mime := m.MIME
	if mime == "" {
		mime = "audio/mpeg"
	}
	b.WriteString(`<res protocolInfo="http-get:*:` + escapeAttr(mime) + `:*"`)
	if m.Duration > 0 {
		b.WriteString(` duration="` + formatTime(m.Duration) + `"`)
	}
	b.WriteString(`>`)
	xml.EscapeText(&b, []byte(mediaURL))
	b.WriteString(`</res>`)
	b.WriteString(`</item></DIDL-Lite>`)
	return b.String()
}

func writeTextElement(b *bytes.Buffer, name, text string) {
	b.WriteString("<" + name + ">")
	xml.EscapeText(b, []byte(text))
	b.WriteString("</" + name + ">")
}

func escapeAttr(s string) string {
	var b bytes.Buffer
	xml.EscapeText(&b, []byte(s))
	return b.String()
}

// mimeForURL guesses a DIDL mime from a URL/path extension. Falls back to audio/*
// which most renderers accept; never invents a codec.
func mimeForURL(raw string) string {
	if i := strings.IndexAny(raw, "?#"); i >= 0 {
		raw = raw[:i]
	}
	ext := ""
	if i := strings.LastIndexByte(raw, '.'); i >= 0 {
		ext = strings.ToLower(raw[i+1:])
	}
	switch ext {
	case "mp3":
		return "audio/mpeg"
	case "flac":
		return "audio/flac"
	case "m4a", "aac":
		return "audio/mp4"
	case "wav":
		return "audio/wav"
	case "ogg", "oga":
		return "audio/ogg"
	default:
		return "audio/*"
	}
}
