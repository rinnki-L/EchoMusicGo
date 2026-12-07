package ui

// 「为你推荐」首页底部的「风格推荐」区块。
//
// 与同页上方的「今日为你推荐」（homeTodayPlaylists，Cloudy ui_style_daily.go
// recommendedGrid）共用同一套区块与卡片系统：
//   - 34 上边距、区块标题用 cloudySectionTitle；
//   - 按内容宽（扣侧栏）排 168 列的网格，GapX 20 / GapY 28，最多两排；
//   - 卡片用 songCard（contentCard：封面 + 标题 + 歌手，hover 上浮 5px/1.015）。
//
// 标签筛选保留原有的分组与多选语义（everyday_style_recommend 的 groups），
// 控件是胶囊 chip（Cloudy 的分段/胶囊样式）。旧的「发现」页及其 styleSection
// 已于 2026-12-04 删除。

import (
	"github.com/egoist/mygo/ui"
)

// homeStyleSection 画首页底部的风格推荐：胶囊筛选 + 封面卡网格。
func (s *Shell) homeStyleSection(c *ui.Context, t *ui.Theme) {
	ui.Column(c).FillWidth().Gap(8).MarginTop(34).Children(func() {
		cloudySectionTitle(c, "风格推荐")
		// 标签可多选：改动即按当前选择重拉（上游 toggleTag 语义）。
		// 即使歌曲区为空/出错，筛选行仍保留，便于换组合重试。
		changed := false
		for gi := range s.styleGroups {
			ui.Row(c).FillWidth().Wrap().Gap(8).AlignItems(ui.Center).Children(func() {
				if name := s.styleGroups[gi].Name; name != "" {
					ui.Text(c, name).TextColor(t.TextMuted).FontSize(CaptionSize).
						Margin(0, 8, 0, 0)
				}
				for ti := range s.styleGroups[gi].Tags {
					tag := &s.styleGroups[gi].Tags[ti]
					label := tag.Name
					if label == "" {
						label = tag.ID
					}
					if cloudyChip(c, label, tag.Selected).Clicked() {
						tag.Selected = !tag.Selected
						changed = true
					}
				}
			})
		}
		if changed {
			s.loadStyleRecommendations(s.styleTagIDs())
		}
		if stateView(c, s.styleState, s.styleErr,
			"这个偏好组合暂时没有推荐：换个标签，或点「刷新」重试") {
			return
		}
		cols := s.homeColumns(c, 168)
		width := s.homeCardWidth(c, cols)
		shown := min(len(s.styleRows), max(1, cols*2))
		ui.Grid(c).Columns(cols).GapX(20).GapY(28).Children(func() {
			for i := 0; i < shown; i++ {
				idx := i
				song := s.styleRows[i]
				s.cardEnter(c, s.contentCard(c, t, ContentCard{
					Title:    song.Title,
					Subtitle: song.Artists,
					CoverURL: song.Song.CoverURL,
					Width:    width,
					Cover:    CoverCard,
					Playing:  song.Song.ID != "" && song.Song.ID == s.currentSongID(),
					OnClick:  func() { s.playRows(s.styleRows, idx) },
				}), "home-style-"+song.Song.ID+"\x00"+song.Title)
			}
		})
	})
}

// cloudyChip 是 Cloudy 风格的胶囊筛选片：选中时 accent 底 + onAccent 字，
// 未选中时透明底 + muted 字、hover 抬起一层底色。多选用，不互斥。
func cloudyChip(c *ui.Context, label string, on bool) ui.Element {
	t := c.Theme()
	b := ui.ButtonBase(c).Height(30).PaddingX(14).Radius(999).
		AlignItems(ui.Center).Center().FocusRing(false).Label(label)
	bg := ui.Transparent
	fg := t.TextMuted
	if on {
		bg, fg = t.Accent, t.AccentText
	} else if b.Hovered() {
		bg, fg = t.SurfaceHover, t.Text
	}
	b = b.Background(b.AnimateColor("bg", bg, motionAnim(motionHover))).TextColor(fg)
	b.Children(func() {
		weight := 400
		if on {
			weight = 600
		}
		ui.Text(c, label).FontSize(13).FontWeight(weight).TextColor(fg).SingleLine()
	})
	return b
}
