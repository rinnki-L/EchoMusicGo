package ui

// Cloudy 主题层（2026-12-02 起）：沿用 Cloudy 的 palette / 圆角 / 字号 /
// 动效尺度，替代 S12 从上游 EchoMusicNext 抄来的深色 token。
//
// 颜色取自 Cloudy `internal/app/ui_kit.go` 的 `palette`（AGPL-3.0，
// https://github.com/nya-owo/cloudy）；默认 accent 是它的 Oklch 红，可选
// 网易云红 / 陶土 / 琥珀 / 青草 / 湖水 / 海蓝 / 紫罗兰 / 玫瑰、桌面、
// 跟随封面或自定义取色盘（ui_accent.go）。亮/暗跟随系统。
//
// 旧代码里的 colorShell / colorMain 等包级变量逐步替换为这里的 palette；
// 页面只读 c.Theme()，Shell 自己保留一份 palette 给侧栏/标题栏/播放栏。

import (
	"fmt"
	"math"
	"strings"

	"github.com/egoist/mygo/ui"
)

// Cloudy 的圆角只有四档（docs/ui.md「Corners」）：8 小件、14 卡片/行/封面、
// 20 面板、26 对话框；999 是圆形/胶囊。
const (
	RadiusSmall   float32 = 8
	CardRadius    float32 = 14
	MediaRadius   float32 = 8
	ControlRadius float32 = 8
	PaneRadius    float32 = 20
	DialogRadius  float32 = 26
)

// CoverShape 是封面的圆角语义。Cloudy 的列表封面偏 8，卡片偏 14；
// 正圆留给头像/艺人。
type CoverShape int

const (
	CoverMedia CoverShape = iota
	CoverCard
	CoverCircle
)

func (s CoverShape) radius(side float32) float32 {
	switch s {
	case CoverCard:
		return CardRadius
	case CoverCircle:
		return side / 2
	default:
		return MediaRadius
	}
}

// Cloudy 的字号：页标题 30/700，区块 19/700，正文 13.5，副文本 12。
const (
	TitleSize   float32 = 30
	SectionSize float32 = 19
	BodySize    float32 = 13.5
	CaptionSize float32 = 12
)

// PageInset 是 Cloudy 的内容页左右留白（pagePad = 40）。
const PageInset float32 = 40

// palette 是 Cloudy `ui_kit.go` 的 palette，字段一一对应。
type palette struct {
	dark      bool
	bg        ui.Color
	sidebar   ui.Color
	card      ui.Color
	text      ui.Color
	muted     ui.Color
	faint     ui.Color
	hairline  ui.Color
	hover     ui.Color
	press     ui.Color
	accent    ui.Color
	onAccent  ui.Color
	cardShade ui.Color
}

// paletteFor 返回 Cloudy 的亮/暗调色板；accent 默认用它的 Oklch 红。
func paletteFor(dark bool) palette {
	if dark {
		bg := ui.Hex("#141416")
		hover := ui.RGBA(255, 255, 255, 0.06)
		press := ui.RGBA(255, 255, 255, 0.10)
		return palette{
			dark:      true,
			bg:        bg,
			sidebar:   ui.Hex("#1c1c1f"),
			card:      hover.Over(bg),
			text:      ui.Hex("#f5f5f7"),
			muted:     ui.RGBA(235, 235, 245, 0.56),
			faint:     ui.RGBA(235, 235, 245, 0.30),
			hairline:  ui.RGBA(255, 255, 255, 0.07),
			hover:     hover,
			press:     press,
			accent:    ui.Oklch(0.66, 0.20, 22),
			onAccent:  ui.Hex("#ffffff"),
			cardShade: ui.RGBA(0, 0, 0, 0.45),
		}
	}
	bg := ui.Hex("#ffffff")
	hover := ui.RGBA(0, 0, 0, 0.04)
	press := ui.RGBA(0, 0, 0, 0.08)
	return palette{
		bg:        bg,
		sidebar:   ui.Hex("#f4f4f6"),
		card:      hover.Over(bg),
		text:      ui.Hex("#1d1d1f"),
		muted:     ui.RGBA(60, 60, 67, 0.62),
		faint:     ui.RGBA(60, 60, 67, 0.32),
		hairline:  ui.RGBA(0, 0, 0, 0.07),
		hover:     hover,
		press:     press,
		accent:    ui.Oklch(0.60, 0.21, 24),
		onAccent:  ui.Hex("#ffffff"),
		cardShade: ui.RGBA(0, 0, 0, 0.16),
	}
}

// 强调色来源：空串是 Cloudy 的网易云红；cover 跟随封面；system 跟随
// 桌面的强调色；其余存 #RRGGBB。
const (
	accentCover  = "cover"
	accentSystem = "system"
)

// withAccent 换上 Cloudy 的强调色：浅色/深色各取合适的 Oklch 深浅，
// 并给窗口底与侧栏染一层淡色（ui_accent.go 的 themeAccent）。字色按
// 强调色明度取黑或白，保证按钮上的字读得清。
func (p palette) withAccent(c ui.Color) palette {
	if c.A == 0 {
		return p
	}
	p.accent = accentFor(c, p.dark)
	p.onAccent = inkOnAccent(p.accent)
	bgMix, sideMix := float32(0.20), float32(0.26)
	if p.dark {
		bgMix, sideMix = 0.14, 0.18
	}
	p.bg = p.bg.Mix(c, bgMix)
	p.sidebar = p.sidebar.Mix(c, sideMix)
	p.card = p.hover.Over(p.bg)
	return p
}

// accentFor 是 Cloudy 的 accentFor：亮色压深、暗色提亮，色度封顶 0.2。
func accentFor(c ui.Color, dark bool) ui.Color {
	l, ch, h := oklchOf(c)
	if dark {
		l = min(max(l, 0.64), 0.82)
	} else {
		l = min(max(l, 0.45), 0.60)
	}
	return ui.Oklch(float32(l), float32(min(ch, 0.20)), float32(h))
}

// inkOnAccent 给强调色上的字：够亮用近黑，否则白（Cloudy inkOnAccent）。
func inkOnAccent(accent ui.Color) ui.Color {
	if l, _, _ := oklchOf(accent); l > 0.72 {
		return ui.Hex("#1F1E1D")
	}
	return ui.Hex("#ffffff")
}

// oklchOf 返回颜色的 Oklch 明度（0~1）、色度与色相（度）。
func oklchOf(c ui.Color) (l, ch, h float64) {
	lin := func(v uint8) float64 {
		x := float64(v) / 255
		if x <= 0.04045 {
			return x / 12.92
		}
		return math.Pow((x+0.055)/1.055, 2.4)
	}
	r, g, b := lin(c.R), lin(c.G), lin(c.B)
	lr := cbrt(0.4122214708*r + 0.5363325363*g + 0.0514459929*b)
	lg := cbrt(0.2119034982*r + 0.6806995451*g + 0.1073969566*b)
	lb := cbrt(0.0883024619*r + 0.2817188376*g + 0.6299787005*b)
	l = 0.2104542553*lr + 0.7936177850*lg - 0.0040720468*lb
	a := 1.9779984951*lr - 2.4285922050*lg + 0.4505937099*lb
	bb := 0.0259040371*lr + 0.7827717662*lg - 0.8086757660*lb
	ch = math.Hypot(a, bb)
	h = math.Atan2(bb, a) * 180 / math.Pi
	if h < 0 {
		h += 360
	}
	return l, ch, h
}

func cbrt(x float64) float64 {
	if x < 0 {
		return -math.Cbrt(-x)
	}
	return math.Cbrt(x)
}

// hexOf 把颜色写成 #RRGGBB，供外观偏好落盘。
func hexOf(c ui.Color) string {
	return fmt.Sprintf("#%02X%02X%02X", c.R, c.G, c.B)
}

// themeFor 把 palette 映射到 MyGo 的 ui.Theme。页面只读 c.Theme()，
// Shell 另外保留 palette 给侧栏/标题栏/播放栏。
func themeFor(p palette) *ui.Theme {
	var t *ui.Theme
	if p.dark {
		t = ui.DarkTheme()
	} else {
		t = ui.LightTheme()
	}
	t.Dark = p.dark
	t.Background = p.bg
	t.Surface = p.card
	t.SurfaceHover = p.press.Over(p.bg)
	t.SurfacePressed = p.press.Over(p.bg)
	t.Border = p.hairline
	t.Text = p.text
	t.TextMuted = p.muted
	t.Accent = p.accent
	t.AccentHover = p.accent.Mix(ui.Hex("#ffffff"), 0.10)
	t.AccentPressed = p.accent.Mix(ui.Hex("#000000"), 0.10)
	t.AccentText = p.onAccent
	t.InactiveAccent = p.accent
	t.Danger = ui.Hex("#e5484d")
	t.Warning = ui.Hex("#f59e0b")
	t.Success = ui.Hex("#10b981")
	t.Selection = p.accent.Alpha(0.30)
	t.Focus = p.accent.Alpha(0.60)
	t.Radius = ControlRadius
	t.Spacing = 4
	t.FontSize = BodySize
	return t
}

// appTheme 保留给 Tester 与旧调用：Cloudy 的深色默认。新窗口用
// Shell.applyTheme(c)（跟随系统亮/暗，并按外观选择强调色）。
func appTheme() *ui.Theme { return themeFor(paletteFor(true)) }

// applyTheme 读系统外观（MyGo 每帧构建前会重置 theme），挂上 Cloudy
// theme，并返回本帧 palette。有封面主色时 accent 跟随封面。
func (s *Shell) applyTheme(c *ui.Context) palette {
	// 动效档位每帧同步：系统「减少动态效果」等同于关闭。
	motionLevel = s.motionLevel
	motionEnabled = motionLevel == motionFull && !c.Preferences().ReduceMotion
	appFontFamily = s.fontFamily
	if appFontFamily != "" {
		c.Root().Font(appFontFamily)
	}
	dark := c.Theme().Dark
	// 外观选择覆盖系统外观：1=亮、2=暗，0=跟随系统。
	if s.themeMode == 1 {
		dark = false
	} else if s.themeMode == 2 {
		dark = true
	}
	p := paletteFor(dark)
	// Cloudy 的强调色顺序：显式选的色 → 桌面/封面 → 网易云红。
	switch s.accentHex {
	case accentSystem:
		if a := c.Preferences().Accent; a.A != 0 {
			p = p.withAccent(a)
		}
	case accentCover:
		if s.hasPlaying && s.covers != nil {
			if accent, ok := s.covers.accent(s.nowPlaying.CoverURL); ok {
				p = p.withAccent(accent)
			}
		}
	default:
		if a := parseAccent(s.accentHex); a.A != 0 {
			p = p.withAccent(a)
		}
	}
	c.SetTheme(themeFor(p))
	return p
}

// normalizeThemeMode / themeModeString 在 UI 下标与偏好字符串之间转换。
func normalizeThemeMode(v string) int {
	switch strings.ToLower(strings.TrimSpace(v)) {
	case "light":
		return 1
	case "dark":
		return 2
	default:
		return 0
	}
}

func themeModeString(mode int) string {
	switch mode {
	case 1:
		return "light"
	case 2:
		return "dark"
	default:
		return "system"
	}
}

// normalizeAccentPref 收敛外观偏好：空串、system、cover 或合法 #rrggbb，
// 其余（坏偏好）回退空串（网易云红）。
func normalizeAccentPref(v string) string {
	v = strings.TrimSpace(v)
	if v == accentSystem || v == accentCover {
		return v
	}
	if parseAccent(v).A != 0 {
		return v
	}
	return ""
}

// parseAccent 只接受 #rrggbb，避免坏偏好把主题色变成透明或异常值。
func parseAccent(hex string) ui.Color {
	v := strings.TrimSpace(hex)
	if len(v) != 7 || v[0] != '#' {
		return ui.Color{}
	}
	for _, ch := range v[1:] {
		if !((ch >= '0' && ch <= '9') || (ch >= 'a' && ch <= 'f') || (ch >= 'A' && ch <= 'F')) {
			return ui.Color{}
		}
	}
	return ui.Hex(v)
}

func colorLuma(c ui.Color) float32 {
	return (0.2126*float32(c.R) + 0.7152*float32(c.G) + 0.0722*float32(c.B)) / 255
}

// selectedTone 是行/卡片的选中淡色底。Cloudy 的导航选中态用 accent 文字，
// 列表行仍用一层很淡的 accent；保留这个语义给旧代码。
func selectedTone(accent ui.Color) ui.Color { return accent.Alpha(0.12) }
