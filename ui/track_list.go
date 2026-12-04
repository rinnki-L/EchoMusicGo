package ui

// 曲目详情 / 歌单详情的 Cloudy 版页头与曲目行。
//
// 页头对齐 Cloudy 1.4.2 internal/app/ui_pages.go:299-418 playlistHeader：
// 212 封面 + accent 小标（歌单 / 榜单）+ 30/800 标题 + 13 muted 元信息 +
// 胶囊动作行；返回按钮留在页头之上，标题栏的后退仍共用返回栈。
//
// 曲目行对齐 ui_pages.go:506-610 的 54 高行：序号（多选时是勾选框）+
// 38 封面 + 歌名/歌手两行 + 宽屏专辑列 + 行尾时长与动作。

import (
	"fmt"
	"time"

	"github.com/egoist/mygo/ui"
)

// detailPageHeader 画详情页头部。buttons 非 nil 时在元信息下画动作行；
// 曲目详情页没有封面数据时用占位封面，不改变行高。
func (s *Shell) detailPageHeader(c *ui.Context, t *ui.Theme, coverURL, kind, title, meta string, buttons func()) {
	ui.Row(c).FillWidth().Gap(28).AlignItems(ui.End).Padding(0, 0, 26, 0).Children(func() {
		s.coverElem(c, coverURL, 212, 212, CoverCard)
		ui.Column(c).Grow(1).Shrink(1).MinWidth(0).Gap(8).Children(func() {
			if kind != "" {
				ui.Text(c, kind).FontSize(12).FontWeight(600).TextColor(t.Accent)
			}
			ui.Text(c, title).FontSize(30).FontWeight(800).LetterSpacing(-0.6).
				MaxLines(2).LineHeight(1.2)
			if meta != "" {
				ui.Text(c, meta).FontSize(13).TextColor(t.TextMuted).MaxLines(2).Wrap()
			}
			if buttons != nil {
				ui.Row(c).Gap(8).AlignItems(ui.Center).Wrap().Children(buttons)
			}
		})
	})
}

// detailRowOpts 是详情页曲目行的状态：播放中 / 多选 / 行尾动作。
type detailRowOpts struct {
	playing   bool
	selecting bool
	selected  bool
	onToggle  func()
	onPlay    func()
	// actions 在行尾画动作（上移/下移/移出等）；selecting 为真时不画。
	actions func(c *ui.Context)
	// album 在宽内容区显示专辑列。
	album bool
}

// detailTrackRow 是 Cloudy 风格的详情页曲目行，序号与时长按 tabular 数字。
// Label 仍是「序号. 歌名 · 歌手 · 专辑 · 时长」，旧测试与无障碍定位不变。
func (s *Shell) detailTrackRow(c *ui.Context, t *ui.Theme, row SearchRow, index int, o detailRowOpts) ui.Element {
	line := fmt.Sprintf("%d. %s", index+1, row.Title)
	if row.Artists != "" {
		line += "  ·  " + row.Artists
	}
	if row.Album != "" {
		line += "  ·  " + row.Album
	}
	if row.Duration != "" {
		line += "  ·  " + row.Duration
	}
	body := ui.Row(c).FillWidth().Height(54).Gap(14).Padding(0, 12).
		Radius(CardRadius).AlignItems(ui.Center).Label(line)
	body = body.Background(rowHoverBackground(t, o.playing && !o.selecting, body.Hovered()))
	if o.selecting {
		if o.selected {
			body = body.Background(selectedTone(t.Accent))
		}
		if o.onToggle != nil {
			body = body.OnClick(o.onToggle)
		}
	} else if o.onPlay != nil {
		body = body.OnClick(o.onPlay)
	}
	titleColor := t.Text
	if o.playing {
		titleColor = t.Accent
	}
	body.Children(func() {
		ui.Box(c).Width(26).Center().Children(func() {
			switch {
			case o.selecting:
				selectionCheck(c, t, o.selected)
			default:
				ui.Textf(c, "%d", index+1).FontSize(13).FontFeatures("tnum").
					TextColor(t.TextMuted)
			}
		})
		s.coverElem(c, row.Song.CoverURL, 38, 38, CoverMedia)
		ui.Column(c).Grow(3).Basis(0).MinWidth(0).Gap(3).Children(func() {
			ui.Text(c, row.Title).FontSize(14).FontWeight(600).TextColor(titleColor).
				SingleLine().MinWidth(0)
			if row.Artists != "" {
				ui.Text(c, row.Artists).FontSize(12.5).TextColor(t.TextMuted).
					SingleLine().MinWidth(0)
			}
		})
		if o.album && row.Album != "" {
			ui.Text(c, row.Album).Grow(2).Basis(0).MinWidth(0).FontSize(12.5).
				TextColor(t.TextMuted).SingleLine()
		}
		if row.Duration != "" {
			ui.Text(c, row.Duration).FontSize(12.5).FontFeatures("tnum").
				TextColor(t.TextMuted).Width(44).TextAlign(ui.End)
		}
		if o.actions != nil && !o.selecting {
			o.actions(c)
		}
	})
	return body
}

// detailListTools 是详情页列表上方的计数行（Cloudy ui_playlist.go:517 的
// 「共 N 首 · X」）；内嵌搜索/排序/专辑索引尚未接入，属于后续功能，不画空壳。
func (s *Shell) detailListTools(c *ui.Context, t *ui.Theme, rows []SearchRow) {
	if len(rows) == 0 {
		return
	}
	var total time.Duration
	for _, row := range rows {
		if row.Song.DurationMS != nil {
			total += time.Duration(*row.Song.DurationMS) * time.Millisecond
		}
	}
	line := fmt.Sprintf("共 %d 首", len(rows))
	if total > 0 {
		m := int(total.Round(time.Minute) / time.Minute)
		switch {
		case m < 60:
			line += fmt.Sprintf(" · %d 分钟", m)
		default:
			line += fmt.Sprintf(" · %d 小时 %d 分钟", m/60, m%60)
		}
	}
	ui.Row(c).MinHeight(28).Margin(0, 12, 6, 12).AlignItems(ui.Center).Children(func() {
		ui.Text(c, line).FontSize(12.5).TextColor(t.TextMuted).SingleLine()
	})
}
