package ui

// 内容卡：封面主导 + 两行标题 + 一行副文本，发现页各区块共用。
//
// 形态对齐上游 Music/ContentCard.qml:26-29,49-66,127-163：
//   - 封面占满卡宽（视频卡 1.78 比例这里不做，本应用没有视频卡）；
//   - hover 时封面相对卡面上浮 4px，卡面换成 hover 面色；
//   - 标题 13px 两行、副文本 12px 一行（艺人卡 1 行标题 + 圆形封面）；
//   - 卡片圆角 Theme.cardRadius。
//
// 与上游的差异：上游卡片本身没有底色（只有封面浮起），这里保留阶段一的
// 卡片脸（Surface），hover 用 Theme.SurfaceHover 近似上游的 Lift 反馈。
// MyGo 没有布局位移，上浮用 Element.Translate 画在卡面上，不参与命中和排版。

import (
	"github.com/egoist/mygo/ui"
)

const (
	contentCardPad       float32 = 6
	contentCardGap       float32 = 6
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

// coverSide 返回封面边长。
func (card ContentCard) coverSide() float32 {
	if card.CoverSide > 0 {
		return card.CoverSide
	}
	return card.Width - contentCardPad*2
}

// height 返回卡片应有的高度；调用方用它给 Grid/Scroll 定高，
// 保证同一排卡片高度一致。
func (card ContentCard) height() float32 {
	titleH := contentCardTitleH
	if card.Cover == CoverCircle {
		titleH = contentCardSubH
	}
	return contentCardPad*2 + card.coverSide() + contentCardGap + titleH + 4 + contentCardSubH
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
		Padding(contentCardPad).Gap(contentCardGap)
	hovered := col.Hovered()
	bg := t.Surface
	if hovered {
		bg = t.SurfaceHover
	}
	col = col.Background(bg).Radius(CardRadius)
	if card.Selected || card.Playing {
		col = col.Border(1, t.Accent)
	}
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
		if hovered {
			// 上游 ContentCard.qml:54-55 的 -4px 上浮：只移动绘制，不改布局。
			cover.Translate(0, -4)
		}
		ui.Column(c).FillWidth().Gap(4).Children(func() {
			titleText := ui.Text(c, title).FontSize(contentCardTitleSize).Bold().
				Height(titleH).MaxLines(titleLines).Wrap()
			subtitleText := ui.Text(c, subtitle).TextColor(t.TextMuted).FontSize(CaptionSize).
				Height(contentCardSubH).MaxLines(1)
			if circle {
				titleText.TextAlign(ui.Center)
				subtitleText.TextAlign(ui.Center)
			}
		})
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
