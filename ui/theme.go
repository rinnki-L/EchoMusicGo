package ui

// 全应用深色主题：对齐上游 EchoMusicNext 的配色语义
// （modules/EchoMusic/Theme/ThemeStore.cpp:113-123 的 neutral(true)，
// 派生色见 ThemeColors.qml:16-33，语义圆角与留白见 Theme.qml:92-103）。
//
// MyGo 的 ui.Theme 只有 Background/Surface/Border/Text 这几种角色，没有
// 上游的 shell/main/player/card 四层色。这里把控件字段设成上游对得上的
// 语义值，分层色用包级颜色变量承载，由 shell.go 显式赋给面板/卡片：
//
//	Background  = shell  #171718（窗口底、侧栏）
//	Surface     = card   #343436（按钮、输入框、卡片的脸）
//	Border      =        #444446
//	Text        =        #ffffff
//	TextMuted   =        #bcbcbc
//	Accent      =        #0071e3（上游默认 accent）
//
// 面板本体（内容区/播放栏）用 colorMain #29292b，比卡片深一档。

import "github.com/egoist/mygo/ui"

// 语义圆角（Theme.qml:96-101）：卡片 10、媒体 6、控件 6。
const (
	CardRadius    float32 = 10
	MediaRadius   float32 = 6
	ControlRadius float32 = 6
)

// CoverShape 是封面的圆角语义，对齐上游 EchoCover.qml:11
// （cornerRadius: circular ? width/2 : Theme.mediaRadius）。
//
// 调用点按场景选语义，而不是各自传数字：
//   - CoverMedia：列表缩略图、播放栏、详情页侧图，6px；
//   - CoverCard：内容卡与大幅封面，10px（阶段三起内容卡统一用它）；
//   - CoverCircle：艺人头像/歌手卡，宽高一半（正圆）。
type CoverShape int

const (
	CoverMedia CoverShape = iota
	CoverCard
	CoverCircle
)

// radius 返回该语义下的圆角；CoverCircle 需要知道边长。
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

// 语义字号：页面标题 24、区块标题 18、正文 14、副文本 12。
const (
	TitleSize   float32 = 24
	SectionSize float32 = 18
	BodySize    float32 = 14
	CaptionSize float32 = 12
)

// PageInset 是内容页的全局左右留白（Theme.qml:92 pageHorizontalInset = 32）。
const PageInset float32 = 32

// 上游 neutral(true) 的九色（ThemeStore.cpp:113-123）：
// shell/sidebar/main/player/card/elevated/text/secondary/border。
var (
	colorShell     = ui.Hex("#171718") // 窗口底 + 侧栏
	colorMain      = ui.Hex("#29292b") // 内容区面板
	colorPlayer    = ui.Hex("#29292b") // 播放栏面板
	colorCard      = ui.Hex("#343436") // 卡片 / 控件脸
	colorElevated  = ui.Hex("#29292b") // 浮层底（当前与 main 同值）
	colorText      = ui.Hex("#ffffff")
	colorTextMuted = ui.Hex("#bcbcbc")
	colorBorder    = ui.Hex("#444446")
)

// 派生色（ThemeColors.qml:23-28）：
//
//	hover   = tone(白) × 0.10，压在卡片 #343436 上 → #48484a
//	pressed = tone(白) × 0.14                      → #505052
var (
	colorSurfaceHover   = ui.Hex("#48484a")
	colorSurfacePressed = ui.Hex("#505052")
)

// colorPanelShadow 是面板/播放栏的投影色：深色底上只用很低的不透明度，
// 让面板「浮起来」而不发灰。
var colorPanelShadow = ui.RGBA(0, 0, 0, 0.35)

// selectedTone 是上游 selected = accent × 0.12（ThemeColors.qml:28），
// 用于当前播放行/选中项。
func selectedTone(accent ui.Color) ui.Color { return accent.Alpha(0.12) }

// appTheme 在 MyGo DarkTheme 上覆写上游语义色。整包共用一个实例，
// 每个窗口的 View 入口用 Context.SetTheme 挂上（见 shell.go、mini.go）。
var appThemeValue = newAppTheme()

func appTheme() *ui.Theme { return appThemeValue }

func newAppTheme() *ui.Theme {
	t := ui.DarkTheme()
	t.Dark = true
	t.Background = colorShell
	t.Surface = colorCard
	t.SurfaceHover = colorSurfaceHover
	t.SurfacePressed = colorSurfacePressed
	t.Border = colorBorder
	t.Text = colorText
	t.TextMuted = colorTextMuted
	t.Accent = ui.Hex("#0071e3")
	// 上游 accentPalette（AccentPalette.cpp:137-163）对 #0071e3 的
	// hover/pressed：Lab 明度 L -0.035 / -0.065。
	t.AccentHover = ui.Hex("#0066d7")
	t.AccentPressed = ui.Hex("#005ccd")
	t.AccentText = ui.Hex("#ffffff")
	t.InactiveAccent = t.Accent
	t.Danger = ui.Hex("#ef4444")
	t.Warning = ui.Hex("#f59e0b")
	t.Success = ui.Hex("#10b981")
	t.Selection = ui.Hex("#0071e3").Alpha(0.4)
	t.Focus = ui.Hex("#0071e3").Alpha(0.6)
	t.Radius = ControlRadius
	t.Spacing = 4
	t.FontSize = BodySize
	return t
}
