package ui

// 各页面共用组件：搜索 / 我的歌单 / 歌单详情 / 曲目列表。
//
// 每个数据区块有自己的 generation；apply* 先比对代号，迟到的响应直接丢弃。
// 页面文案遵守三态纪律：空态写原因 + 下一步，错误只给简要原因。

import (
	"context"
	"fmt"
	"log"
	"strconv"
	"strings"

	"github.com/egoist/mygo/ui"

	"probe/domain"
)

// rowSelection 是行级多选状态：selected 控制勾选框，onToggle 在行被点时
// 切换选中（多选模式下点行不再播放）。
type rowSelection struct {
	selected bool
	onToggle func()
}

// trackRows 渲染一组曲目并处理点播。歌单详情、曲目详情、搜索结果共用
// 同一份行渲染与播放路径（s.playRows），避免三处复制。
// numbered 为 true 时行首带序号（歌单/榜单类列表）。scope 传对应列表即可在
// 多选模式下切换为「点行选中」并显示勾选框；不参与多选的列表传 none。
func (s *Shell) trackRows(c *ui.Context, t *ui.Theme, list *ui.ListState, rows []SearchRow, numbered bool, scope selectionScope) {
	playingID := s.currentSongID()
	selecting := s.selectionActiveFor(scope)
	s.entryList(c, list, len(rows), func(i int) {
		row := rows[i]
		idx := i
		var pick *rowSelection
		if selecting {
			pick = &rowSelection{
				selected: s.isSelected(idx),
				onToggle: func() { s.toggleSelection(idx, len(rows)) },
			}
		}
		s.songRow(c, t, row, idx, numbered, row.Song.ID == playingID, func() {
			s.playRows(rows, idx)
		}, pick, true)
	}).Grow(1)
}

// selectionCheck 画一个 18px 勾选框；本身不接收点击，点击由整行切换。
func selectionCheck(c *ui.Context, t *ui.Theme, checked bool) {
	box := ui.Box(c).Size(18, 18).Radius(5).Border(1, t.Border).Background(t.Surface)
	if checked {
		box = box.Background(t.Accent).Border(1, t.Accent)
	}
	box.Children(func() {
		if checked {
			ui.Icon(c, iconCheck).Size(12, 12).TextColor(t.AccentText)
		}
	})
}

// songRow 是 Cloudy 风格的歌曲行：54 高、封面 40、圆角 14；标题 600，
// 其余信息次要色。整行保留一条完整文本作为可见文字与无障碍标签，
// 旧测试的 “1. 歌名 · 歌手” 查找路径不变。pick 非 nil 时进入多选外观：
// 行首加勾选框、点行切换选中、不再播放。
func (s *Shell) songRow(c *ui.Context, t *ui.Theme, row SearchRow, index int, numbered, playing bool, onClick func(), pick *rowSelection, withMenu ...bool) {
	prefix := ""
	if numbered {
		prefix = fmt.Sprintf("%d. ", index+1)
	}
	line := prefix + row.Title + "  ·  " + row.Artists
	if row.Album != "" {
		line += "  ·  " + row.Album
	}
	if row.Duration != "" {
		line += "  ·  " + row.Duration
	}
	if row.Trailing != "" {
		line += "  ·  " + row.Trailing
	}

	body := ui.Row(c).FillWidth().Height(54).Gap(10).Padding(0, 8).
		Radius(CardRadius).Label(line)
	playTone := playing && pick == nil
	bg := rowHoverBackground(t, playTone, body.Hovered())
	if pick != nil && pick.selected {
		bg = selectedTone(t.Accent)
	}
	// hover / 正在播放的底色淡入，与按钮 hover 同一时长（motionOff 时瞬变）。
	body = body.Background(body.AnimateColor("bg", bg, motionAnim(motionHover)))
	if pick != nil {
		if pick.onToggle != nil {
			body = body.OnClick(pick.onToggle)
		}
	} else if onClick != nil {
		body = body.OnClick(onClick)
	}
	body.Children(func() {
		if pick != nil {
			selectionCheck(c, t, pick.selected)
		}
		s.coverElem(c, row.Song.CoverURL, 40, 40, CoverMedia)
		titleColor := t.Text
		if playing {
			titleColor = t.Accent
		}
		spans := []ui.Span{{Text: prefix + row.Title, Weight: 600, Color: titleColor}}
		if row.Artists != "" {
			spans = append(spans, ui.Span{Text: "  ·  " + row.Artists, Color: t.TextMuted})
		}
		if row.Album != "" {
			spans = append(spans, ui.Span{Text: "  ·  " + row.Album, Color: t.TextMuted})
		}
		if row.Duration != "" {
			spans = append(spans, ui.Span{Text: "  ·  " + row.Duration, Color: t.TextMuted})
		}
		if row.Trailing != "" {
			spans = append(spans, ui.Span{Text: "  ·  " + row.Trailing, Color: t.TextMuted})
		}
		ui.RichText(c, spans...).Grow(1).MinWidth(0).FontSize(BodySize).MaxLines(1)
		if len(withMenu) > 0 && withMenu[0] && pick == nil {
			more := iconButton(c, iconMore, "更多", "歌曲菜单")
			if more.Clicked() {
				b := more.Bounds()
				s.openSongMenu(b.X, b.Y+b.H+4, row, onClick)
			}
		}
	})
}

// songMenuOptions 给歌曲菜单补充页面上下文：非空 remove 时在菜单末组显示一条
// 危险色的「从歌单删除」。
type songMenuOptions struct {
	remove func()
}

// openSongMenu 是 Cloudy 的歌曲行菜单：图标行一致、删除类动作在末组且红色。
// 「下一首播放」把歌曲真正插到当前曲之后：顺序/列表循环下就是下一首，
// 随机/单曲循环用一次性强制下一首覆盖一次，之后恢复原模式。
// 「排队候播」追加到队列末尾。其余为加入歌单 / 歌曲详情 / 查看歌手 / 查看专辑 /
// 分享 / 复制信息；remove 非空时追加「从歌单删除」。
func (s *Shell) openSongMenu(x, y float32, row SearchRow, onClick func(), opts ...songMenuOptions) {
	var remove func()
	if len(opts) > 0 {
		remove = opts[0].remove
	}
	items := []cloudyMenuItem{
		{Label: s.tr("立即播放"), Icon: iconPlay, Do: onClick},
		{Label: s.tr("下一首播放"), Icon: iconNext, Do: func() {
			if s.queue == nil {
				return
			}
			empty := s.queue.Len() == 0
			if s.queue.InsertAfterNext(row.Song) {
				if empty {
					s.notice = "已加入播放队列"
				} else {
					s.notice = "已插入到下一首播放"
				}
				s.refresh()
			}
		}},
		{Label: s.tr("排队候播"), Icon: iconQueue, Do: func() {
			if s.queue == nil {
				return
			}
			s.queue.Append(row.Song)
			s.notice = "已加入播放队列末尾"
			s.refresh()
		}},
	}
	if s.deps.AddPlaylistTracks != nil {
		items = append(items, cloudyMenuItem{Label: s.tr("加入歌单"), Icon: iconListPlus, Do: func() {
			s.openAddSongToPlaylistMenu(x, y, row.Song)
		}})
	}
	items = append(items, cloudyMenuItem{Label: s.tr("歌曲详情"), Icon: iconInfo, Do: func() {
		s.openSongInfo(row.Song)
	}})
	if len(row.Song.Artists) > 0 && row.Song.Artists[0].ID != nil {
		id, name := *row.Song.Artists[0].ID, row.Song.Artists[0].Name
		items = append(items, cloudyMenuItem{Label: s.tr("查看歌手"), Icon: iconArtists, Do: func() { s.openArtist(id, name) }})
	}
	if albumID, err := strconv.ParseUint(row.Song.AlbumID, 10, 64); err == nil {
		title := ""
		if row.Song.AlbumTitle != nil {
			title = *row.Song.AlbumTitle
		}
		id := albumID
		items = append(items, cloudyMenuItem{Label: s.tr("查看专辑"), Icon: iconLibrary, Do: func() { s.openAlbum(id, title) }})
	}
	if remove != nil {
		items = append(items, cloudyMenuItem{Label: s.tr("从歌单删除"), Icon: iconMinus, Do: remove, Danger: true})
	}
	items = append(items,
		cloudyMenuItem{Label: s.tr("分享"), Icon: iconShare, Do: func() { s.shareSongRow(row) }},
		cloudyMenuItem{Label: s.tr("复制信息"), Icon: iconCopy, Do: func() { s.copySongInfo(row) }},
	)
	s.openCloudyMenu(x, y, items)
}

// copySongInfo 把「歌名 - 歌手 - 专辑」复制到剪贴板；未接入时给提示。
func (s *Shell) copySongInfo(row SearchRow) {
	if s.deps.CopyText == nil {
		s.notice = "未接入剪贴板，暂时无法复制"
		s.refresh()
		return
	}
	parts := make([]string, 0, 3)
	if t := strings.TrimSpace(row.Title); t != "" {
		parts = append(parts, t)
	}
	if a := strings.TrimSpace(row.Artists); a != "" {
		parts = append(parts, a)
	}
	if al := strings.TrimSpace(row.Album); al != "" {
		parts = append(parts, al)
	}
	text := strings.Join(parts, " - ")
	if text == "" {
		s.notice = "这首歌没有可复制的信息"
		s.refresh()
		return
	}
	if err := s.deps.CopyText(text); err != nil {
		s.notice = "复制失败：" + s.briefReason(err)
		s.refresh()
		return
	}
	s.notice = "已复制歌曲信息"
	s.refresh()
}

// openAddSongToPlaylistMenu 在 x,y 处弹出「加入歌单」二级菜单：只列自建歌单；
// 点击一项即把单曲加入该歌单（services.AddPlaylistTracks）。歌单尚未加载时先拉取。
func (s *Shell) openAddSongToPlaylistMenu(x, y float32, song domain.SearchSong) {
	if s.deps.AddPlaylistTracks == nil {
		s.notice = "未接入加入歌单服务"
		s.refresh()
		return
	}
	own := make([]PlaylistRow, 0, len(s.playlists))
	for _, p := range s.playlists {
		if !p.Collected() && p.CloudListID != 0 {
			own = append(own, p)
		}
	}
	if len(own) == 0 {
		if s.libraryState == stateIdle || s.libraryState == stateLoading {
			s.loadLibrary()
			s.notice = "歌单加载中，请稍后再试"
		} else if len(s.playlists) == 0 {
			s.loadLibrary()
			s.notice = "还没有自建歌单：可先去「我的歌单」新建一个"
		} else {
			s.notice = "没有可加入的自建歌单"
		}
		s.refresh()
		return
	}
	items := make([]cloudyMenuItem, 0, len(own))
	for i := range own {
		p := own[i]
		items = append(items, cloudyMenuItem{Label: p.Title, Icon: iconListPlus, Do: func() {
			s.addSongToPlaylist(p.CloudListID, p.Title, song)
		}})
	}
	s.openCloudyMenu(x, y, items)
}

// addSongToPlaylist 把单曲加入指定自建歌单；成功后提示，失败保留原因。
func (s *Shell) addSongToPlaylist(cloudListID uint64, title string, song domain.SearchSong) {
	add := s.deps.AddPlaylistTracks
	if add == nil {
		return
	}
	if title == "" {
		title = "目标歌单"
	}
	go func() {
		err := add(context.Background(), cloudListID, []domain.SearchSong{song})
		s.update(func() {
			if err != nil {
				log.Printf("ui: 加入歌单失败: %v", err)
				s.notice = "加入「" + title + "」失败：" + s.briefReason(err)
			} else {
				s.notice = "已加入「" + title + "」"
			}
			s.refresh()
		})
	}()
}
