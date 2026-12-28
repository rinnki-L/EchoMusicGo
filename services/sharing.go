package services

// 分享编排：生成 song/album/artist/playlist/room 的 app scheme 深链、web 落地页
// 与分享文本，并可复制到剪贴板；也能从文本（含剪贴板里的邀请文案）解析回
// 分享目标。对齐上游 services/sharing/ShareTarget.cpp 与 playback/SongShareText.cpp。
//
// 纯字符串处理，不发网络请求、不碰凭证。依赖方向：services 内自足（仅引入注入的
// 剪贴板写入器与昵称来源），不 import ui。

import (
	"fmt"
	"net/url"
	"regexp"
	"sort"
	"strings"
)

const (
	// shareBase 是 web 落地页前缀（末尾带 /），对齐上游 AppConstants::shareBase。
	shareBase = "https://hoowhoami.github.io/EchoMusicNext/share/"
	// legacyShareBase 是旧版落地页前缀，解析时同样接受。
	legacyShareBase = "https://hoowhoami.github.io/EchoMusic/share/"
	// shareAppScheme 是本应用注册的 URL scheme（见 internal/platform/desktop_linux.go）。
	// 解析仍兼容旧上游的 echomusicnext://。
	shareAppScheme = "echomusic"
)

// ShareResource 是分享目标类型（对齐上游 ShareResource，去掉本仓库未实现的 plugin）。
type ShareResource string

const (
	ShareResourceSong     ShareResource = "song"
	ShareResourcePlaylist ShareResource = "playlist"
	ShareResourceArtist   ShareResource = "artist"
	ShareResourceAlbum    ShareResource = "album"
	ShareResourceRoom     ShareResource = "listen-together"
)

// Label 返回中文标签，用于分享文案（对齐 generateLabel）。
func (r ShareResource) Label() string {
	switch r {
	case ShareResourceSong:
		return "歌曲"
	case ShareResourcePlaylist:
		return "歌单"
	case ShareResourceArtist:
		return "歌手"
	case ShareResourceAlbum:
		return "专辑"
	case ShareResourceRoom:
		return "一起听房间"
	default:
		return ""
	}
}

func (r ShareResource) valid() bool { return r.Label() != "" }

// ShareTarget 是一个分享目标。Query 保留 albumId / albumAudioId / roomType /
// roomName 等额外元数据，供落地页与解析端还原。
type ShareTarget struct {
	Type  ShareResource
	ID    string
	Query map[string]string
}

var shareSongHashPattern = regexp.MustCompile(`^[a-fA-F0-9]{32}$`)

// ValidShareTarget 校验目标：ID 非空、不超长、不含 "/"；歌曲 ID 必须是 32 位
// 十六进制 hash（对齐 validShareTarget）。
func ValidShareTarget(t ShareTarget) bool {
	id := strings.TrimSpace(t.ID)
	if id == "" || len(id) > 512 || strings.Contains(id, "/") || strings.ContainsRune(id, 0) {
		return false
	}
	if t.Type == ShareResourceSong {
		return shareSongHashPattern.MatchString(id)
	}
	return t.Type.valid()
}

// cleanShareQuery 去掉键/值为空的项并 trim（对齐 cleanQuery）。
func cleanShareQuery(q map[string]string) map[string]string {
	out := make(map[string]string, len(q))
	for k, v := range q {
		kt, vt := strings.TrimSpace(k), strings.TrimSpace(v)
		if kt == "" || vt == "" {
			continue
		}
		out[kt] = vt
	}
	return out
}

// percentEncode 对齐 QUrl::toPercentEncoding：除 unreserved（A-Za-z0-9-._~）
// 外全部按 UTF-8 字节做大写十六进制百分号编码。
func percentEncode(s string) string {
	const hex = "0123456789ABCDEF"
	var b strings.Builder
	b.Grow(len(s))
	for i := 0; i < len(s); i++ {
		c := s[i]
		if (c >= 'A' && c <= 'Z') || (c >= 'a' && c <= 'z') || (c >= '0' && c <= '9') ||
			c == '-' || c == '.' || c == '_' || c == '~' {
			b.WriteByte(c)
			continue
		}
		b.WriteByte('%')
		b.WriteByte(hex[c>>4])
		b.WriteByte(hex[c&0x0f])
	}
	return b.String()
}

// encodedShareQuery 按键排序后编码，和 QMap 的字典序一致。
func encodedShareQuery(values map[string]string) string {
	keys := make([]string, 0, len(values))
	for k := range values {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	parts := make([]string, 0, len(keys))
	for _, k := range keys {
		parts = append(parts, percentEncode(k)+"="+percentEncode(values[k]))
	}
	return strings.Join(parts, "&")
}

// ShareAppURL 生成 echomusic://<type>/<id>?<query> 深链；非法目标返回空串。
// 解析端仍兼容旧上游的 echomusicnext://。
func ShareAppURL(t ShareTarget) string {
	if !ValidShareTarget(t) {
		return ""
	}
	id := strings.TrimSpace(t.ID)
	var b strings.Builder
	b.WriteString(shareAppScheme)
	b.WriteString("://")
	b.WriteString(string(t.Type))
	b.WriteString("/")
	b.WriteString(percentEncode(id))
	if q := encodedShareQuery(cleanShareQuery(t.Query)); q != "" {
		b.WriteString("?")
		b.WriteString(q)
	}
	out := b.String()
	if len(out) > 4096 {
		return ""
	}
	return out
}

// ShareWebURL 生成 web 落地页链接：无附加 query 时用 ?type=&id=，否则把深链
// 塞进 ?target=，对齐 shareWebUrl。
func ShareWebURL(t ShareTarget) string {
	app := ShareAppURL(t)
	if app == "" {
		return ""
	}
	var q string
	if len(cleanShareQuery(t.Query)) == 0 {
		q = encodedShareQuery(map[string]string{"type": string(t.Type), "id": strings.TrimSpace(t.ID)})
	} else {
		q = encodedShareQuery(map[string]string{"target": app})
	}
	return shareBase + "?" + q
}

// ShareText 生成分享文案：昵称缺省用 EchoMusic，标题缺省省略书名号。
func ShareText(t ShareTarget, title, sharer string) string {
	web := ShareWebURL(t)
	if web == "" {
		return ""
	}
	who := strings.TrimSpace(sharer)
	if who == "" {
		who = "EchoMusic"
	}
	suffix := ""
	if ttl := strings.TrimSpace(title); ttl != "" {
		suffix = "「" + ttl + "」"
	}
	return fmt.Sprintf("%s 给你分享了%s%s，快去看看吧\n%s", who, t.Type.Label(), suffix, web)
}

// NewSongShareTarget 由歌曲身份构造分享目标（hash 小写；albumId/albumAudioId 可选）。
func NewSongShareTarget(hash string, albumID, songID uint64) ShareTarget {
	q := map[string]string{}
	if albumID != 0 {
		q["albumId"] = fmt.Sprintf("%d", albumID)
	}
	if songID != 0 {
		q["albumAudioId"] = fmt.Sprintf("%d", songID)
	}
	return ShareTarget{Type: ShareResourceSong, ID: strings.ToLower(strings.TrimSpace(hash)), Query: q}
}

// NewRoomShareTarget 由房间 ID 与名称构造分享目标。
func NewRoomShareTarget(id, name string) ShareTarget {
	return ShareTarget{Type: ShareResourceRoom, ID: strings.TrimSpace(id),
		Query: map[string]string{"roomType": "0", "roomName": strings.TrimSpace(name)}}
}

// ShareCopier 是分享服务需要的剪贴板能力（*mygo.Clipboard 的适配由接线层提供）。
type ShareCopier interface {
	WriteText(text string) error
}

// ShareService 是分享编排入口。零值不可用，必须用 NewShare。
type ShareService struct {
	clipboard ShareCopier
	// sharer 返回当前分享者昵称；空串时 ShareText 回落到 EchoMusic。
	sharer func() string
}

// NewShare 构造分享服务。clipboard 为 nil 时 Copy 只返回文本不写剪贴板。
func NewShare(clipboard ShareCopier, sharer func() string) *ShareService {
	return &ShareService{clipboard: clipboard, sharer: sharer}
}

func (s *ShareService) sharerName() string {
	if s == nil || s.sharer == nil {
		return ""
	}
	return s.sharer()
}

// Copy 生成分享文案并写入剪贴板，返回写入的文本。目标非法时返回错误。
func (s *ShareService) Copy(t ShareTarget, title string) (string, error) {
	text := ShareText(t, title, s.sharerName())
	if text == "" {
		return "", fmt.Errorf("services: 分享目标无效")
	}
	if s != nil && s.clipboard != nil {
		if err := s.clipboard.WriteText(text); err != nil {
			return text, err
		}
	}
	return text, nil
}

// ParseShareTarget 从文本里解析分享目标：先整体解析，再在文案里找深链/落地页。
func ParseShareTarget(text string) (*ShareTarget, bool) {
	if len(text) > 65536 {
		return nil, false
	}
	if t, ok := parseShareURL(text); ok {
		return t, true
	}
	for _, m := range shareLinkPattern.FindAllString(text, -1) {
		if t, ok := parseShareURL(m); ok {
			return t, true
		}
	}
	return nil, false
}

var shareLinkPattern = regexp.MustCompile(`(?i)(?:echomusicnext|echomusic)://[^\s<>"'\x60]+|https?://[^\s<>"'\x60]+`)

// stripTrailingPunct 去掉文案里粘在链接尾部的标点（对齐 stripPunctuation）。
func stripTrailingPunct(s string) string {
	s = strings.TrimSpace(s)
	for len(s) > 0 && strings.ContainsRune(")]}>，。！？；,;>", rune(s[len(s)-1])) {
		s = s[:len(s)-1]
	}
	return s
}

// readShareQuery 解析 rawQuery。formEncoded 为真时按 application/x-www-form-
// urlencoded 语义把 + 解成空格（web 落地页）；app 深链按普通百分号编码解析，
// + 保持字面量。坏转义、空键、重复键判非法，交给调用方拒绝整条链接。
func readShareQuery(rawQuery string, formEncoded bool) (map[string]string, bool) {
	out := make(map[string]string)
	if rawQuery == "" {
		return out, true
	}
	unescape := url.PathUnescape
	if formEncoded {
		unescape = url.QueryUnescape
	}
	for _, pair := range strings.Split(rawQuery, "&") {
		if pair == "" {
			continue
		}
		rawKey, rawValue, hasValue := strings.Cut(pair, "=")
		key, err := unescape(rawKey)
		if err != nil || key == "" {
			return nil, false
		}
		value := ""
		if hasValue {
			value, err = unescape(rawValue)
			if err != nil {
				return nil, false
			}
		}
		if _, dup := out[key]; dup {
			return nil, false
		}
		out[key] = value
	}
	return cleanShareQuery(out), true
}

func parseShareURL(text string) (*ShareTarget, bool) {
	raw := stripTrailingPunct(text)
	if raw == "" || strings.Contains(raw, "#") {
		return nil, false
	}
	u, err := url.Parse(raw)
	if err != nil || u.User != nil || u.Port() != "" || len(u.String()) > 8192 {
		return nil, false
	}
	switch u.Scheme {
	case "echomusicnext", "echomusic":
		return parseAppShareURL(u)
	case "https":
		return parseWebShareURL(u)
	default:
		return nil, false
	}
}

func splitSharePath(p string) []string {
	raw := strings.Split(strings.Trim(p, "/"), "/")
	out := make([]string, 0, len(raw))
	for _, seg := range raw {
		if seg != "" {
			out = append(out, seg)
		}
	}
	return out
}

func parseAppShareURL(u *url.URL) (*ShareTarget, bool) {
	kind := ShareResource(strings.ToLower(u.Host))
	segs := splitSharePath(u.Path)
	if !kind.valid() || len(segs) > 1 {
		return nil, false
	}
	// echomusic:// 的旧式链接曾用 query 的 id；按 form 语义兼容。新的
	// echomusicnext:// 路径式深链按百分号编码解析，+ 不当空格。
	q, ok := readShareQuery(u.RawQuery, u.Scheme == "echomusic" && len(segs) == 0)
	if !ok {
		return nil, false
	}
	var id string
	if len(segs) == 1 {
		id = strings.TrimSpace(segs[0])
	} else {
		id = q["id"]
		delete(q, "id")
	}
	target := &ShareTarget{Type: kind, ID: id, Query: q}
	if !ValidShareTarget(*target) {
		return nil, false
	}
	return target, true
}

func parseWebShareURL(u *url.URL) (*ShareTarget, bool) {
	// 只接受两个已知落地页前缀；path 必须以 /share/ 开头。
	pathOK := false
	for _, base := range []string{shareBase, legacyShareBase} {
		bu, err := url.Parse(base)
		if err != nil {
			continue
		}
		if u.Host != bu.Host {
			continue
		}
		prefix := strings.TrimSuffix(bu.Path, "/")
		if u.Path == prefix || strings.HasPrefix(u.Path, prefix+"/") {
			pathOK = true
			break
		}
	}
	if !pathOK {
		return nil, false
	}
	q, ok := readShareQuery(u.RawQuery, true)
	if !ok {
		return nil, false
	}
	if nested := q["target"]; nested != "" {
		nu, err := url.Parse(nested)
		if err != nil || len(nested) > 8192 || nu.User != nil || nu.Port() != "" || nu.Fragment != "" ||
			(nu.Scheme != "echomusic" && nu.Scheme != "echomusicnext") {
			return nil, false
		}
		return parseAppShareURL(nu)
	}
	kind := ShareResource(q["type"])
	id := strings.TrimSpace(q["id"])
	if !kind.valid() || id == "" {
		// 退回路径形式 /share/<type>/<id>。
		parts := splitSharePath(u.Path)
		if len(parts) < 2 {
			return nil, false
		}
		kind = ShareResource(parts[len(parts)-2])
		id = strings.TrimSpace(parts[len(parts)-1])
	}
	if !kind.valid() {
		return nil, false
	}
	delete(q, "type")
	delete(q, "id")
	delete(q, "target")
	target := &ShareTarget{Type: kind, ID: id, Query: q}
	if !ValidShareTarget(*target) {
		return nil, false
	}
	return target, true
}
