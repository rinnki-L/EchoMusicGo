package ui

// 内容卡：Cloudy 的封面主导卡（AGPL-3.0，ui_pages.go coverCardOf /
// ui_search.go artistCard）。卡片本身没有底色：封面/头像 + 名字 + 一行副文本，
// hover 时封面抬起 5px 并放大 1.015，阴影加深；艺人卡是正圆头像 + 名字。

import (
	"github.com/egoist/mygo/ui"
)

const (
	contentCardPad       float32 = 0
	contentCardGap       float32 = 10
	contentCardTitleH    float32 = 36 // 13px × 两行（lineHeight 18）
	contentCardSubH      float32 = 18
	contentCardTitleSize float32 = 13
)

// ContentCard 是一张内容卡的渲染参数。Width 是整卡宽度（含内边距）。
type ContentCard struct {
	Title    string
	Subtitle string
	CoverURL string
	Width    float32
	// Cover 选封面圆角语义：CoverCard（默认，10px）或 CoverCircle（艺人，正圆）。
	Cover CoverShape
	// CoverSide 覆盖封面边长；0 表示取卡宽减内边距。
	CoverSide float32
	Selected  bool
	Playing   bool
	Hint      string // 可选 tooltip（如榜单简介）
	OnClick   func()
}

// coverSide 返回封面边长。Cloudy 的封面占满卡宽；艺人卡可另给边长。
func (card ContentCard) coverSide() float32 {
	if card.CoverSide > 0 {
		return card.CoverSide
	}
	return card.Width
}

// height 返回卡片应有的高度；调用方用它给 Grid/Scroll 定高，
// 保证同一排卡片高度一致。
func (card ContentCard) height() float32 {
	titleH := contentCardTitleH
	if card.Cover == CoverCircle {
		titleH = contentCardSubH
	}
	return card.coverSide() + contentCardGap + titleH + 2 + contentCardSubH
}

// contentCardHeight 是 height 的包内便捷入口（测试与网格定高用）。
func contentCardHeight(width float32, cover CoverShape) float32 {
	return ContentCard{Width: width, Cover: cover}.height()
}

// contentCard 画一张内容卡，返回卡片元素（方便调用方放进 Row）。
func (s *Shell) contentCard(c *ui.Context, t *ui.Theme, card ContentCard) ui.Element {
	circle := card.Cover == CoverCircle
	side := card.coverSide()
	titleH := contentCardTitleH
	titleLines := 2
	if circle {
		titleH = contentCardSubH
		titleLines = 1
	}

	col := ui.Column(c).Width(card.Width).Height(card.height()).
		Padding(0).Gap(0)
	hovered := col.Hovered()
	if circle {
		col = col.AlignItems(ui.Center)
	}
	if card.Hint != "" {
		col = col.Tooltip(card.Hint)
	}
	if card.OnClick != nil {
		col = col.OnClick(card.OnClick)
	}

	title := card.Title
	if title == "" {
		title = "未知内容"
	}
	subtitle := card.Subtitle

	col.Children(func() {
		cover := s.coverElem(c, card.CoverURL, side, side, card.Cover)
		if card.Selected || card.Playing {
			cover = cover.Border(2, t.Accent)
		}
		pose := ui.Pose{}
		if hovered {
			pose = ui.Pose{Y: -5, Scale: 1.015}
			cover.Shadow(0, 12, 28, -6, s.pal.cardShade)
		} else {
			cover.Shadow(0, 2, 8, -2, s.pal.cardShade)
		}
		cover.AnimatePose(pose, ui.Snappy)

		titleText := ui.Text(c, title).FontSize(contentCardTitleSize).FontWeight(500).
			Width(card.Width).Height(titleH).MaxLines(titleLines).Wrap().LineHeight(1.35).
			MarginTop(contentCardGap)
		subtitleText := ui.Text(c, subtitle).TextColor(t.TextMuted).FontSize(CaptionSize).
			Width(card.Width).Height(contentCardSubH).MaxLines(1).MarginTop(2)
		if circle {
			titleText.TextAlign(ui.Center)
			subtitleText.TextAlign(ui.Center)
		}
	})
	return col
}

// songCard 把一行歌曲映射成内容卡（封面 + 歌名 + 歌手）。
// 播放中给 accent 描边，与列表的 rowBackground 语义一致。
func (s *Shell) songCard(c *ui.Context, t *ui.Theme, row SearchRow, width float32, onClick func()) {
	playing := row.Song.ID != "" && row.Song.ID == s.currentSongID()
	s.contentCard(c, t, ContentCard{
		Title:    row.Title,
		Subtitle: row.Artists,
		CoverURL: row.Song.CoverURL,
		Width:    width,
		Cover:    CoverCard,
		Playing:  playing,
		OnClick:  onClick,
	})
}

// cloudyCardGrid 是 Cloudy 的推荐卡墙：列数 columns(c,168)、GapX20/GapY28，
// 卡片平分可用宽度（ui_pages.go:16-20 / ui_style_daily.go:99-109）。
func cloudyCardGrid(c *ui.Context, count, max int, build func(i int, width float32)) {
	if count <= 0 {
		return
	}
	w, _ := c.Size()
	cols := cloudyColumns(c, 168)
	width := (w - 2*PageInset - cloudySectionTrack*float32(cols-1)) / float32(cols)
	shown := min(count, max)
	ui.Grid(c).Columns(cols).GapX(cloudySectionTrack).GapY(28).Children(func() {
		for i := 0; i < shown; i++ {
			build(i, width)
		}
	})
}

// horizontalCards 画一条横向卡片带：卡片定宽、可横滚，高度按卡片算。
func horizontalCards(c *ui.Context, count int, width float32, build func(i int)) {
	// +14 给悬浮滚动条留一条不压卡片文字的通道（卡片本身高度另算）。
	ui.ScrollHorizontal(c).FillWidth().
		Height(contentCardHeight(width, CoverCard) + 14).
		Gap(8).Children(func() {
		for i := 0; i < count; i++ {
			build(i)
		}
	})
}
