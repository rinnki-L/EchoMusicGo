package ui

// 各页面：发现 / 搜索 / 我的歌单 / 歌单详情。
//
// 每个数据区块有自己的 generation；apply* 先比对代号，迟到的响应直接丢弃。
// 页面文案遵守三态纪律：空态写原因 + 下一步，错误只给简要原因。

import (
	"fmt"
	"strconv"

	"github.com/egoist/mygo/ui"
)

// trackRows 渲染一组曲目并处理点播。歌单详情、发现页曲目详情、搜索结果共用
// 同一份行渲染与播放路径（s.playRows），避免三处复制。
// numbered 为 true 时行首带序号（歌单/榜单类列表）。
func (s *Shell) trackRows(c *ui.Context, t *ui.Theme, list *ui.ListState, rows []SearchRow, numbered bool) {
	playingID := s.currentSongID()
	ui.List(c, list, len(rows), func(i int) {
		row := rows[i]
		idx := i
		s.songRow(c, t, row, idx, numbered, row.Song.ID == playingID, func() {
			s.playRows(rows, idx)
		}, true)
	}).Grow(1)
}

// songRow 是 Cloudy 风格的歌曲行：54 高、封面 40、圆角 14；标题 600，
// 其余信息次要色。整行保留一条完整文本作为可见文字与无障碍标签，
// 旧测试的 “1. 歌名 · 歌手” 查找路径不变。
func (s *Shell) songRow(c *ui.Context, t *ui.Theme, row SearchRow, index int, numbered, playing bool, onClick func(), withMenu ...bool) {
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
	body = body.Background(rowHoverBackground(t, playing, body.Hovered()))
	if onClick != nil {
		body = body.OnClick(onClick)
	}
	body.Children(func() {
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
		if len(withMenu) > 0 && withMenu[0] {
			more := iconButton(c, iconMore, "更多", "歌曲菜单")
			if more.Clicked() {
				b := more.Bounds()
				s.openSongMenu(b.X, b.Y+b.H+4, row, onClick)
			}
		}
	})
}

// openSongMenu 是 Cloudy 的歌曲行菜单：图标行一致、删除类动作在末组且红色。
// 「下一首播放」用队列 Append（当前实现没有指定位置的插入，追加到末尾
// 后由顺序播放接上），不假装支持插入到任意位置。
func (s *Shell) openSongMenu(x, y float32, row SearchRow, onClick func()) {
	items := []cloudyMenuItem{
		{Label: "立即播放", Icon: iconPlay, Do: onClick},
		{Label: "下一首播放", Icon: iconNext, Do: func() {
			if s.queue != nil {
				s.queue.Append(row.Song)
			}
		}},
	}
	if len(row.Song.Artists) > 0 && row.Song.Artists[0].ID != nil {
		id, name := *row.Song.Artists[0].ID, row.Song.Artists[0].Name
		items = append(items, cloudyMenuItem{Label: "查看歌手", Icon: iconArtists, Do: func() { s.openArtist(id, name) }})
	}
	if albumID, err := strconv.ParseUint(row.Song.AlbumID, 10, 64); err == nil {
		title := ""
		if row.Song.AlbumTitle != nil {
			title = *row.Song.AlbumTitle
		}
		id := albumID
		items = append(items, cloudyMenuItem{Label: "查看专辑", Icon: iconLibrary, Do: func() { s.openAlbum(id, title) }})
	}
	s.openCloudyMenu(x, y, items)
}
