package ui

// Cloudy 页面骨架（AGPL-3.0，取自 Cloudy internal/app/ui_pages.go 与
// ui_skeleton.go）：section 标题、响应式卡片网格、带扫光的骨架屏、居中空态
// 与分页底部。这些与 app 状态无关，页面只传入内容和状态。
//
// docs/ui.md：section 19/700 -0.3，大 section 24/700；页边距 40；
// 骨架屏用一层扫光带在成排占位块上同步扫过（减少运动偏好时退化为静态块）。

import (
	"fmt"
	"strings"
	"time"

	"github.com/egoist/mygo/ui"
)

const (
	cloudySectionLargeSize float32 = 24
	cloudySectionTrack     float32 = 20
)

// cloudySection 是 Cloudy 的区块标题（19/700，-0.3，上 34 下 14）。
func cloudySection(c *ui.Context, title string) ui.Element {
	return ui.Text(c, title).FontSize(SectionSize).FontWeight(700).
		LetterSpacing(-0.3).Margin(34, 0, 14, 0)
}

// cloudySectionLarge 是页面转折处的区块标题（24/700，-0.4）。
func cloudySectionLarge(c *ui.Context, title string) ui.Element {
	return ui.Text(c, title).FontSize(cloudySectionLargeSize).FontWeight(700).
		LetterSpacing(-0.4).Margin(38, 0, 16, 0)
}

// cloudySectionTitle 是不带大上边距的区块标题，给已经用 Gap 管理间距的
// 各内容页共用；字形与 Cloudy section 一致（19/700，-0.3）。
func cloudySectionTitle(c *ui.Context, title string) ui.Element {
	return ui.Text(c, title).FontSize(SectionSize).FontWeight(700).
		LetterSpacing(-0.3).Margin(0, 0, 8, 0)
}

// greeting 返回 Cloudy 的时段问候（ui_kit.go:greeting）。
func greeting(now time.Time) string {
	switch h := now.Hour(); {
	case h < 5:
		return "夜深了"
	case h < 11:
		return "早上好"
	case h < 13:
		return "中午好"
	case h < 18:
		return "下午好"
	default:
		return "晚上好"
	}
}

// discoveryGreeting 是 Cloudy 首页的日历式标题：时段问候 + 昵称，下面一行
// 是日期与星期（ui_pages.go:homePage 的 heading）。
func (s *Shell) discoveryGreeting(c *ui.Context) {
	now := time.Now()
	title := greeting(now)
	if s.loggedIn {
		if name := strings.TrimSpace(s.nickname); name != "" {
			title += "，" + name
		}
	}
	week := [...]string{"星期日", "星期一", "星期二", "星期三", "星期四", "星期五", "星期六"}[int(now.Weekday())]
	cloudyHeading(c, title, fmt.Sprintf("%d月%d日 %s", int(now.Month()), now.Day(), week))
}

// cloudyHeading 是 Cloudy 的页标题（30/700，-0.6），副标题 12/600 muted
// 放在标题上方（ui_pages.go:heading）。保留 pageHeading 的旧顺序给既有
// 帧测试，页面新写法优先用本函数。
func cloudyHeading(c *ui.Context, title, subtitle string) {
	t := c.Theme()
	ui.Column(c).Gap(4).Margin(0, 0, 18, 0).Children(func() {
		if subtitle != "" {
			ui.Text(c, subtitle).FontSize(CaptionSize).FontWeight(600).
				TextColor(t.TextMuted).LetterSpacing(0.4)
		}
		ui.Text(c, title).FontSize(TitleSize).FontWeight(700).LetterSpacing(-0.6)
	})
}

// cloudyDetailHeading 是 Cloudy 详情页标题（ui_album.go:albumHeader）：
// 12/600 accent 的小类别 + 30/800 -0.6 的大标题 + 一行副文本。
func cloudyDetailHeading(c *ui.Context, badge, title, subtitle string) {
	t := c.Theme()
	ui.Column(c).Gap(4).Children(func() {
		if badge != "" {
			ui.Text(c, badge).FontSize(12).FontWeight(600).TextColor(t.Accent)
		}
		ui.Text(c, title).FontSize(TitleSize).FontWeight(800).
			LetterSpacing(-0.6).MaxLines(2).Wrap()
		if subtitle != "" {
			ui.Text(c, subtitle).FontSize(BodySize).TextColor(t.TextMuted).MaxLines(1)
		}
	})
}

// cloudyShimmer 是骨架块的绘制参数：base 是静色，sheen 是扫光带颜色，
// span 是窗口宽（扫光跨整窗同步），still 跟随系统减少运动偏好。
type cloudyShimmer struct {
	base, sheen ui.Color
	span        float32
	still       bool
}

const (
	cloudyShimmerPeriod         = 1600 * time.Millisecond
	cloudyShimmerSweep          = 1100 * time.Millisecond
	cloudyShimmerBand   float32 = 260
)

// pageShimmer 返回页面骨架的 Cloudy 扫光参数（ui_skeleton.go:pageShimmer）。
func pageShimmer(c *ui.Context) cloudyShimmer {
	s := cloudyShimmer{base: ui.RGBA(0, 0, 0, 0.06), sheen: ui.RGBA(0, 0, 0, 0.022)}
	if c.Theme().Dark {
		s.base = ui.RGBA(255, 255, 255, 0.07)
		s.sheen = ui.RGBA(255, 255, 255, 0.13)
	}
	s.span, _ = c.Size()
	s.still = c.Preferences().ReduceMotion
	return s
}

// paint 把 r 填成一块骨架：静色，或一条绕整窗扫过的渐变带。
func (s cloudyShimmer) paint(p *ui.Painter, r ui.Rect, radius float32) {
	if s.still || r.W <= 0 {
		p.Fill(r, s.base, radius)
		return
	}
	at := time.Duration(p.Now().UnixNano() % int64(cloudyShimmerPeriod))
	if at >= cloudyShimmerSweep {
		p.Fill(r, s.base, radius)
		p.After(cloudyShimmerPeriod - at)
		return
	}
	p.AnimationFrameRate(60)
	t := float32(at) / float32(cloudyShimmerSweep)
	x := -cloudyShimmerBand/2 + t*(s.span+cloudyShimmerBand)
	if x+cloudyShimmerBand/2 < r.X || x-cloudyShimmerBand/2 > r.X+r.W {
		p.Fill(r, s.base, radius)
		return
	}
	along := func(v float32) float32 { return (v - r.X) / r.W }
	p.FillGradient(r, ui.LinearGradient{Angle: 90, Stops: []ui.GradientStop{
		{Color: s.base, At: along(x - cloudyShimmerBand/2)},
		{Color: s.sheen, At: along(x)},
		{Color: s.base, At: along(x + cloudyShimmerBand/2)},
	}}, radius)
}

// bone 是一块按布局撑开的占位块。
func (s cloudyShimmer) bone(c *ui.Context, radius float32) ui.Element {
	return ui.Box(c).Shrink(0).Draw(func(p *ui.Painter, r ui.Rect) { s.paint(p, r, radius) })
}

// text 是一条与字体行高等高的占位文字块。
func (s cloudyShimmer) text(c *ui.Context, size, lineHeight float32) ui.Element {
	return ui.Box(c).Shrink(0).Height(size * lineHeight).Draw(func(p *ui.Painter, r ui.Rect) {
		h := size * 0.78
		s.paint(p, ui.Rect{X: r.X, Y: r.Y + (r.H-h)/2, W: r.W, H: h}, h*0.32)
	})
}

// boneWidths 让占位文字的长度参差，像它们所代表的真实文字。
var cloudyBoneWidths = [...]float32{62, 44, 78, 53, 70, 38, 66, 49, 82, 57, 41, 73}

func cloudyBoneWidth(i int) float32 { return cloudyBoneWidths[i%len(cloudyBoneWidths)] }

// cloudySkeletonRows 是 Cloudy 的列表骨架：54 高行，序号 + 封面 + 两行文字。
func cloudySkeletonRows(c *ui.Context, s cloudyShimmer, n int) {
	cloudySkeletonRowsLabeled(c, s, n, "")
}

// cloudySkeletonRowsLabeled 给骨架容器加一条无障碍说明（如「曲目加载中…」），
// 视觉上仍是占位块，读屏与帧测试能读到加载状态。
func cloudySkeletonRowsLabeled(c *ui.Context, s cloudyShimmer, n int, label string) {
	col := ui.Column(c).FillWidth().Gap(2)
	if label != "" {
		col = col.Label(label)
	}
	col.Children(func() {
		for i := 0; i < n; i++ {
			ui.Row(c.Key(i)).FillWidth().Height(54).Shrink(0).
				PaddingX(12).Gap(14).AlignItems(ui.Center).Children(func() {
				ui.Box(c).Width(26).Center().Children(func() {
					s.text(c, 13, 1.3).Width(12)
				})
				s.bone(c, 8).Size(40, 40)
				ui.Column(c).Grow(3).Basis(0).MinWidth(0).Gap(3).Children(func() {
					s.text(c, 14, 1.3).WidthPercent(cloudyBoneWidth(i) * 0.8)
					s.text(c, 12.5, 1.3).WidthPercent(cloudyBoneWidth(i+5) * 0.55)
				})
				ui.Box(c).Size(32, 32)
			})
		}
	})
}

// cloudySkeletonCards 是卡片网格的骨架：方形封面 + 两行文字，宽 150 与
// contentCard 的默认卡宽一致，加载完成时布局不跳。
func cloudySkeletonCards(c *ui.Context, s cloudyShimmer, n int) {
	cloudySkeletonCardsLabeled(c, s, n, "")
}

func cloudySkeletonCardsLabeled(c *ui.Context, s cloudyShimmer, n int, label string) {
	row := ui.Row(c).FillWidth().Wrap().Gap(10)
	if label != "" {
		row = row.Label(label)
	}
	row.Children(func() {
		for i := 0; i < n; i++ {
			ui.Column(c.Key(i)).Width(150).Gap(6).Children(func() {
				s.bone(c, CardRadius).Size(150, 150)
				s.text(c, 13, 1.3).WidthPercent(cloudyBoneWidth(i) * 0.8)
				s.text(c, 12, 1.2).WidthPercent(cloudyBoneWidth(i+3) * 0.55)
			})
		}
	})
}

// cloudyEmpty 是列表空态：居中的图示与一行说明（ui_artist.go:empty）。
func cloudyEmpty(c *ui.Context, msg string) {
	t := c.Theme()
	ui.Column(c).Padding(40, 0).Gap(12).AlignItems(ui.Center).
		AlignSelf(ui.Center).Children(func() {
		ui.Icon(c, iconNote).Size(72, 72).TextColor(t.TextMuted).Opacity(0.5)
		ui.Text(c, msg).FontSize(BodySize).TextColor(t.TextMuted)
	})
}

// cloudyCentered 是页面级错误/重试态（ui_main.go:centered）。
func cloudyCentered(c *ui.Context, msg string, retry func()) {
	t := c.Theme()
	ui.Column(c).Grow(1).Center().Gap(12).Children(func() {
		ui.Icon(c, iconNote).Size(96, 96).TextColor(t.TextMuted).Opacity(0.45)
		ui.Text(c, msg).FontSize(BodySize).TextColor(t.TextMuted)
		if retry != nil && primaryButton(c, "重试").Clicked() {
			retry()
		}
	})
}

// cloudyPaged 是分页列表的加载状态（Cloudy ui_kit.go:paged）。
type cloudyPaged struct {
	Loaded, Loading, More bool
	Err                   string
}

// cloudyPageFoot 结束一个分页列表：进入视野时自动取下一页，失败时重试。
func cloudyPageFoot(c *ui.Context, pg *cloudyPaged, next func()) {
	foot := ui.Row(c.Key("foot")).Height(56).Gap(12).Center()
	foot.Children(func() {
		switch {
		case pg.Loading:
			ui.Text(c, "正在加载…").FontSize(12.5).TextColor(c.Theme().TextMuted)
		case pg.Err != "":
			ui.Text(c, pg.Err).FontSize(12.5).TextColor(c.Theme().TextMuted)
			if ui.Button(c.Key("retry"), "重试").Clicked() {
				next()
			}
		}
	})
	_, h := c.Size()
	if b := foot.Bounds(); pg.More && !pg.Loading && pg.Err == "" && b.W > 0 && b.Y < 2*h {
		next()
	}
}

// cloudyHeadingActions 是带右侧动作的 Cloudy 页标题：副标题在标题上方，
// 与 cloudyHeading 同一套字号；动作画在标题行右缘（刷新等）。
func cloudyHeadingActions(c *ui.Context, title, subtitle string, actions ...func()) {
	t := c.Theme()
	ui.Row(c).FillWidth().Gap(12).AlignItems(ui.End).Children(func() {
		ui.Column(c).Gap(4).Grow(1).Children(func() {
			if subtitle != "" {
				ui.Text(c, subtitle).FontSize(CaptionSize).FontWeight(600).
					TextColor(t.TextMuted).LetterSpacing(0.4)
			}
			ui.Text(c, title).FontSize(TitleSize).FontWeight(700).LetterSpacing(-0.6)
		})
		for _, action := range actions {
			action()
		}
	})
}

// cloudyCard 是 Cloudy 页面里成组内容的表面卡片（圆角 + hairline + 内距）。
func cloudyCard(c *ui.Context, body func()) ui.Element {
	t := c.Theme()
	card := ui.Column(c).FillWidth().Background(t.Surface).Radius(PaneRadius).
		Border(0.5, t.Border).Padding(16)
	card.Children(body)
	return card
}

// cloudyInfoRow 在卡片里画一行「标签 / 值」；first 为假时上方画一条 hairline。
func cloudyInfoRow(c *ui.Context, label, value string, first bool) {
	t := c.Theme()
	if !first {
		ui.Box(c).FillWidth().Height(1).Background(t.Border)
	}
	ui.Row(c).FillWidth().Padding(10, 0).Gap(16).AlignItems(ui.Start).Children(func() {
		ui.Text(c, label).Width(84).FontSize(13).TextColor(t.TextMuted)
		ui.Text(c, value).FontSize(13.5).Grow(1).Wrap()
	})
}
