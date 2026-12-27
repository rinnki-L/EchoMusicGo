package ui

// 分享 UI：把当前专辑/歌手/歌曲/歌单目标交给 services 分享服务生成文案并复制到
// 剪贴板；另提供「从剪贴板打开分享」的极简解析入口（仅专辑/歌手可直达，其余
// 如实提示）。真正的深链/落地页/文案规则都在 services/sharing.go，ui 只承接。

import (
	"strconv"
	"strings"

	"github.com/egoist/mygo/ui"
)

// songShareTarget 由搜索/曲目行构造歌曲分享目标；hash 不是 32 位十六进制时
// 返回 false（歌曲分享要求 hash 身份）。
func songShareTarget(row SearchRow) (ShareTarget, bool) {
	hash := strings.TrimSpace(row.Song.Hash)
	if len(hash) != 32 {
		return ShareTarget{}, false
	}
	q := map[string]string{}
	if albumID, err := strconv.ParseUint(strings.TrimSpace(row.Song.AlbumID), 10, 64); err == nil && albumID != 0 {
		q["albumId"] = strconv.FormatUint(albumID, 10)
	}
	if mix, err := strconv.ParseUint(strings.TrimSpace(row.Song.ID), 10, 64); err == nil && mix != 0 {
		q["albumAudioId"] = strconv.FormatUint(mix, 10)
	}
	return ShareTarget{Kind: "song", ID: strings.ToLower(hash), Query: q}, true
}

// doShare 调用分享服务：成功后给「分享链接已复制」，未接入/失败给简要提示。
func (s *Shell) doShare(target ShareTarget, title string) {
	if s.deps.ShareCopy == nil {
		s.notice = "未接入分享服务"
		s.refresh()
		return
	}
	if err := s.deps.ShareCopy(target, title); err != nil {
		s.notice = "分享失败：" + s.briefReason(err)
		s.refresh()
		return
	}
	s.notice = "分享链接已复制"
	s.refresh()
}

// shareSongRow 分享一首歌（hash 身份）。哈希缺失时如实提示。
func (s *Shell) shareSongRow(row SearchRow) {
	target, ok := songShareTarget(row)
	if !ok {
		s.notice = "这首歌缺少可分享的哈希标识，暂时无法分享"
		s.refresh()
		return
	}
	title := row.Title
	if title == "" {
		title = songTitle(row.Song)
	}
	s.doShare(target, title)
}

// shareAlbumCurrent 分享当前专辑详情。
func (s *Shell) shareAlbumCurrent() {
	if s.albumID == 0 {
		s.notice = "这张专辑没有可用的 ID，暂时无法分享"
		s.refresh()
		return
	}
	s.doShare(ShareTarget{Kind: "album", ID: strconv.FormatUint(s.albumID, 10)}, s.albumTitle)
}

// shareArtistCurrent 分享当前歌手详情。
func (s *Shell) shareArtistCurrent() {
	if s.artistID == 0 {
		s.notice = "这位歌手没有可用的 ID，暂时无法分享"
		s.refresh()
		return
	}
	s.doShare(ShareTarget{Kind: "artist", ID: strconv.FormatUint(s.artistID, 10)}, s.artistName)
}

// sharePlaylistCurrent 分享当前歌单详情。优先用公开标识（收藏歌单用作者公开
// ID）；没有公开标识时如实提示不可分享。
func (s *Shell) sharePlaylistCurrent() {
	row := s.detailRow
	id := strings.TrimSpace(row.PublicGlobalID())
	if id == "" {
		id = strings.TrimSpace(row.GlobalID)
	}
	if id == "" {
		s.notice = "这个歌单没有可分享的公开标识，暂时无法分享"
		s.refresh()
		return
	}
	s.doShare(ShareTarget{Kind: "playlist", ID: id}, row.Title)
}

// shareButton 渲染一个「分享」胶囊按钮；被点时分享 target。deps 未接入时隐藏，
// 避免给出必然失败的动作。
func (s *Shell) shareButton(c *ui.Context, t *ui.Theme, target ShareTarget, title func() string) {
	if s.deps.ShareCopy == nil {
		return
	}
	if pillButton(c, iconShare, "分享", t.SurfaceHover, t.Text).Clicked() {
		s.doShare(target, title())
	}
}

// openShareFromClipboard 读取剪贴板文本并解析分享目标；专辑/歌手可直达详情，
// 其余类型暂不支持在应用内直接打开（如实提示，不假装支持）。
func (s *Shell) openShareFromClipboard() {
	if s.deps.ReadClipboard == nil || s.deps.ParseShareTarget == nil {
		s.notice = "未接入剪贴板分享解析服务"
		s.refresh()
		return
	}
	text, err := s.deps.ReadClipboard()
	if err != nil {
		s.notice = "读取剪贴板失败：" + s.briefReason(err)
		s.refresh()
		return
	}
	target, ok := s.deps.ParseShareTarget(text)
	if !ok {
		s.notice = "剪贴板里没有可识别的分享链接"
		s.refresh()
		return
	}
	switch target.Kind {
	case "album":
		id, err := strconv.ParseUint(strings.TrimSpace(target.ID), 10, 64)
		if err != nil || id == 0 {
			s.notice = "分享的专辑 ID 无效"
			s.refresh()
			return
		}
		s.openAlbum(id, "")
	case "artist":
		id, err := strconv.ParseUint(strings.TrimSpace(target.ID), 10, 64)
		if err != nil || id == 0 {
			s.notice = "分享的歌手 ID 无效"
			s.refresh()
			return
		}
		s.openArtist(id, "")
	default:
		s.notice = "暂不支持在应用内直接打开这类分享（" + target.Kind + "）"
		s.refresh()
	}
}
