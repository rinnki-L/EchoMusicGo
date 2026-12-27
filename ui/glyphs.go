package ui

// 图标字形：标题栏、侧栏、播放栏共用的一套矢量图标。
//
// MyGo v0.11.1 没有图标字体，原生 UI 的等价物是 ui.SVG + ui.Icon：
// 图标描边取 currentColor，颜色跟随 TextColor（ui/docs 里 gallery 的
// 用法），任意尺寸都不糊。全部在包初始化时解析一次，View 里只传指针，
// 不每帧解析 SVG。
//
// 路径按 24×24 viewBox 绘制；线宽 2、圆角端点，视觉重量与上游图标一致。

import "github.com/egoist/mygo/ui"

// iconSVG 把一组图形包成统一的描边图标。
func iconSVG(shapes string) *ui.SVG {
	return ui.MustParseSVG([]byte(`<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round">` + shapes + `</svg>`))
}

// 标题栏。
var (
	iconBack    = iconSVG(`<path d="M15 18 9 12l6-6"/>`)
	iconForward = iconSVG(`<path d="M9 18l6-6-6-6"/>`)
	iconRefresh = iconSVG(`<path d="M3 12a9 9 0 0 1 15.5-6.2L21 8"/><path d="M21 3v5h-5"/>` +
		`<path d="M21 12a9 9 0 0 1-15.5 6.2L3 16"/><path d="M3 21v-5h5"/>`)
	iconMinimize = iconSVG(`<path d="M5 12h14"/>`)
	iconMaximize = iconSVG(`<rect x="5" y="5" width="14" height="14" rx="2"/>`)
	iconRestore  = iconSVG(`<rect x="4" y="8" width="12" height="12" rx="2"/>` +
		`<path d="M8 8V6a2 2 0 0 1 2-2h8a2 2 0 0 1 2 2v8a2 2 0 0 1-2 2h-2"/>`)
	iconClose = iconSVG(`<path d="M6 6l12 12M18 6 6 18"/>`)
)

// 侧栏导航。
var (
	iconDiscover = iconSVG(`<circle cx="12" cy="12" r="9"/>` +
		`<path d="m15.5 8.5-2.1 5.4-5.4 2.1 2.1-5.4z"/>`)
	iconSearch  = iconSVG(`<circle cx="11" cy="11" r="7"/><path d="m21 21-4.3-4.3"/>`)
	iconArtists = iconSVG(`<rect x="9" y="2" width="6" height="12" rx="3"/>` +
		`<path d="M5 10v1a7 7 0 0 0 14 0v-1M12 18v4M9 22h6"/>`)
	iconFM = iconSVG(`<rect x="3" y="9" width="18" height="12" rx="2"/>` +
		`<path d="m7 9 10-6"/><circle cx="7.5" cy="15" r="1.5"/><path d="M13 13h5M13 17h5"/>`)
	iconLibrary = iconSVG(`<path d="M20.8 4.6a5.5 5.5 0 0 0-7.8 0L12 5.6l-1-1a5.5 5.5 0 1 0-7.8 7.8l1 1L12 21l7.8-7.6 1-1a5.5 5.5 0 0 0 0-7.8z"/>`)
	iconRecent  = iconSVG(`<circle cx="12" cy="12" r="9"/><path d="M12 7v5l3 2"/>`)
	iconCloud   = iconSVG(`<path d="M17.5 19H9a7 7 0 1 1 6.7-9h1.8a4.5 4.5 0 0 1 0 9z"/>`)
	iconTag     = iconSVG(`<path d="M20.59 13.41 12 22l-9-9V3h10l7.59 7.59a2 2 0 0 1 0 2.82z"/><circle cx="7.5" cy="7.5" r="1.5" fill="currentColor" stroke="none"/>`)
	// iconRadio 是电台信号（私人 FM 卡片的标签图标，同 Cloudy icons.go:94）。
	iconRadio  = iconSVG(`<circle cx="12" cy="12" r="2"/><path d="M16.24 7.76a6 6 0 0 1 0 8.49"/><path d="M7.76 16.24a6 6 0 0 1 0-8.49"/><path d="M19.07 4.93a10 10 0 0 1 0 14.14"/><path d="M4.93 19.07a10 10 0 0 1 0-14.14"/>`)
	iconImport = iconSVG(`<path d="M21 15v4a2 2 0 0 1-2 2H5a2 2 0 0 1-2-2v-4"/><path d="M7 10l5 5 5-5"/><path d="M12 15V3"/>`)
	// iconMic 是麦克风（听歌识曲页 + 侧栏/命令面板入口）。
	iconMic      = iconSVG(`<rect x="9" y="2" width="6" height="12" rx="3"/><path d="M5 10a7 7 0 0 0 14 0"/><path d="M12 17v5"/>`)
	iconSettings = iconSVG(`<circle cx="12" cy="12" r="3"/>` +
		`<path d="M19.4 15a1.7 1.7 0 0 0 .3 1.9l.1.1a2 2 0 1 1-2.8 2.8l-.1-.1a1.7 1.7 0 0 0-1.9-.3 1.7 1.7 0 0 0-1 1.5V21a2 2 0 1 1-4 0v-.1a1.7 1.7 0 0 0-1.1-1.5 1.7 1.7 0 0 0-1.9.3l-.1.1a2 2 0 1 1-2.8-2.8l.1-.1a1.7 1.7 0 0 0 .3-1.9 1.7 1.7 0 0 0-1.5-1H3a2 2 0 1 1 0-4h.1a1.7 1.7 0 0 0 1.5-1.1 1.7 1.7 0 0 0-.3-1.9l-.1-.1a2 2 0 1 1 2.8-2.8l.1.1a1.7 1.7 0 0 0 1.9.3H9a1.7 1.7 0 0 0 1-1.5V3a2 2 0 1 1 4 0v.1a1.7 1.7 0 0 0 1 1.5 1.7 1.7 0 0 0 1.9-.3l.1-.1a2 2 0 1 1 2.8 2.8l-.1.1a1.7 1.7 0 0 0-.3 1.9V9a1.7 1.7 0 0 0 1.5 1H21a2 2 0 1 1 0 4h-.1a1.7 1.7 0 0 0-1.5 1z"/>`)
)

// 播放栏。
var (
	iconPrev = iconSVG(`<path d="M19 20 9 12l10-8z" fill="currentColor" stroke="none"/>` +
		`<path d="M5 5v14"/>`)
	iconNext = iconSVG(`<path d="M5 4l10 8-10 8z" fill="currentColor" stroke="none"/>` +
		`<path d="M19 5v14"/>`)
	iconPlay  = iconSVG(`<path d="M8 5v14l11-7z" fill="currentColor" stroke="none"/>`)
	iconPause = iconSVG(`<path d="M9 5v14M15 5v14" stroke-width="3"/>`)
	iconQueue = iconSVG(`<path d="M21 15V6"/><circle cx="18.5" cy="15.5" r="2.5"/>` +
		`<path d="M12 12H3M16 6H3M12 18H3"/>`)
	iconLyrics = iconSVG(`<path d="M21 15a2 2 0 0 1-2 2H7l-4 4V5a2 2 0 0 1 2-2h14a2 2 0 0 1 2 2z"/>` +
		`<path d="M7 8h10M7 12h6"/>`)
	iconInfo = iconSVG(`<circle cx="12" cy="12" r="9"/><path d="M12 16v-4M12 8h.01"/>`)
	// iconNote 是空态/错误态的图示（Cloudy mascotView 的等价物）。
	iconNote   = iconSVG(`<path d="M9 18V5l12-2v13"/><circle cx="6" cy="18" r="3"/><circle cx="18" cy="16" r="3"/>`)
	iconVolume = iconSVG(`<path d="M11 5 6 9H2v6h4l5 4z"/>` +
		`<path d="M15.5 8.5a5 5 0 0 1 0 7M18.5 5.5a9 9 0 0 1 0 13"/>`)
	// iconCast 是投屏（设备投放）按钮。
	iconCast = iconSVG(`<path d="M2 8V6a2 2 0 0 1 2-2h16a2 2 0 0 1 2 2v12a2 2 0 0 1-2 2h-7"/>` +
		`<path d="M2 12a9 9 0 0 1 9 9"/><path d="M2 16a5 5 0 0 1 5 5"/><path d="M2 20a1 1 0 0 1 1 1"/>`)
)

// 内容页动作：刷新之外的编辑/更多/删除/排序等。形状按 24×24 viewBox，
// 与标题栏/播放栏同一套描边，只出现在页头与行内，不抢主按钮的 accent 色。
var (
	iconTrash = iconSVG(`<path d="M3 6h18"/><path d="M8 6V4a1 1 0 0 1 1-1h6a1 1 0 0 1 1 1v2"/>` +
		`<path d="M6 6l1 14a1 1 0 0 0 1 1h8a1 1 0 0 0 1-1l1-14"/><path d="M10 11v6M14 11v6"/>`)
	iconPencil = iconSVG(`<path d="M12 20h9"/>` +
		`<path d="M16.5 3.5a2.1 2.1 0 0 1 3 3L7 19l-4 1 1-4z"/>`)
	iconMore = iconSVG(`<circle cx="5" cy="12" r="1.6" fill="currentColor" stroke="none"/>` +
		`<circle cx="12" cy="12" r="1.6" fill="currentColor" stroke="none"/>` +
		`<circle cx="19" cy="12" r="1.6" fill="currentColor" stroke="none"/>`)
	// 红心用矢量图标，不再用 ♡/♥ 字形：符号字形会掉到回退字体，和正文的
	// 字重/字面不一致；已收藏时用实心红心区分状态。
	iconHeart       = iconSVG(`<path d="M20.8 4.6a5.5 5.5 0 0 0-7.8 0L12 5.6l-1-1a5.5 5.5 0 1 0-7.8 7.8l1 1L12 21l7.8-7.6 1-1a5.5 5.5 0 0 0 0-7.8z"/>`)
	iconHeartFilled = iconSVG(`<path d="M20.8 4.6a5.5 5.5 0 0 0-7.8 0L12 5.6l-1-1a5.5 5.5 0 1 0-7.8 7.8l1 1L12 21l7.8-7.6 1-1a5.5 5.5 0 0 0 0-7.8z" fill="currentColor" stroke="none"/>`)
	iconPlus        = iconSVG(`<path d="M12 5v14M5 12h14"/>`)
	iconCheck       = iconSVG(`<path d="m5 12 5 5L20 7"/>`)
	iconChevronDown = iconSVG(`<path d="m6 9 6 6 6-6"/>`)
	iconChevronUp   = iconSVG(`<path d="m6 15 6-6 6 6"/>`)
	iconArrowUp     = iconSVG(`<path d="M12 19V5M5 12l7-7 7 7"/>`)
	iconArrowDown   = iconSVG(`<path d="M12 5v14M19 12l-7 7-7-7"/>`)
	// iconMinus 与标题栏的最小化同形，作为「移出」的语义别名。
	iconMinus            = iconMinimize
	iconPictureInPicture = iconSVG(`<rect x="2" y="4" width="20" height="16" rx="2"/>` +
		`<rect x="12" y="12" width="7" height="5" rx="1"/>`)
	// iconTasks 是任务中心：清单 + 逐项勾选。
	iconTasks = iconSVG(`<path d="M9 6h11"/><path d="M9 12h11"/><path d="M9 18h11"/>` +
		`<path d="M3.5 6l1.2 1.2L7 4.9"/><path d="M3.5 12l1.2 1.2L7 10.9"/><path d="M3.5 18l1.2 1.2L7 16.9"/>`)
	// iconShare 是分享（连接节点）；iconBag 是已购/购物袋；iconCopy 是复制；
	// iconLink 是链接；iconListPlus 是加入歌单；iconUserPlus 是关注。
	iconShare = iconSVG(`<circle cx="18" cy="5" r="3"/><circle cx="6" cy="12" r="3"/><circle cx="18" cy="19" r="3"/>` +
		`<path d="M8.6 13.5l6.8 4M15.4 6.5l-6.8 4"/>`)
	iconBag = iconSVG(`<path d="M6.3 8h11.4a2 2 0 0 1 2 2.3l-1.3 8.2A3 3 0 0 1 15.4 21H8.6a3 3 0 0 1-3-2.5L4.3 10.3A2 2 0 0 1 6.3 8z"/>` +
		`<path d="M9 11V6a3 3 0 0 1 6 0v5"/>`)
	iconCopy = iconSVG(`<rect x="9" y="9" width="12" height="12" rx="2"/>` +
		`<path d="M5 15H4a1 1 0 0 1-1-1V4a1 1 0 0 1 1-1h10a1 1 0 0 1 1 1v1"/>`)
	iconLink = iconSVG(`<path d="M10 13a5 5 0 0 0 7 0l2-2a5 5 0 0 0-7-7l-1 1"/>` +
		`<path d="M14 11a5 5 0 0 0-7 0l-2 2a5 5 0 0 0 7 7l1-1"/>`)
	iconListPlus = iconSVG(`<path d="M3 6h12M3 12h8M3 18h8"/>` +
		`<path d="M16 15v6M13 18h6"/>`)
	iconUserPlus = iconSVG(`<circle cx="9" cy="8" r="4"/><path d="M2.5 20a6.5 6.5 0 0 1 13 0"/>` +
		`<path d="M18 8v6M15 11h6"/>`)
)

// 播放模式：顺序 / 列表循环 / 单曲循环 / 随机。
var (
	iconModeSequence = iconSVG(`<circle cx="4" cy="6" r="1" fill="currentColor" stroke="none"/>` +
		`<circle cx="4" cy="12" r="1" fill="currentColor" stroke="none"/>` +
		`<circle cx="4" cy="18" r="1" fill="currentColor" stroke="none"/>` +
		`<path d="M8 6h13M8 12h13M8 18h13"/>`)
	iconModeLoop = iconSVG(`<path d="M17 2l4 4-4 4"/><path d="M3 11v-1a4 4 0 0 1 4-4h14"/>` +
		`<path d="M7 22l-4-4 4-4"/><path d="M21 13v1a4 4 0 0 1-4 4H3"/>`)
	iconModeSingle = iconSVG(`<path d="M17 2l4 4-4 4"/><path d="M3 11v-1a4 4 0 0 1 4-4h14"/>` +
		`<path d="M7 22l-4-4 4-4"/><path d="M21 13v1a4 4 0 0 1-4 4H3"/>` +
		`<path d="M11 10h1v4"/>`)
	iconModeShuffle = iconSVG(`<path d="M16 3h5v5"/><path d="M4 20 21 3"/>` +
		`<path d="M21 16v5h-5"/><path d="M15 15l6 6"/><path d="M4 4l5 5"/>`)
)

// 新版侧栏/首页/个人页图标（为你推荐 / 每日推荐 / 排行榜 / 用户）。
var (
	iconHome = iconSVG(`<path d="M3 10.5 12 3l9 7.5"/>` +
		`<path d="M5 9.5V21h5v-6h4v6h5V9.5"/>`)
	iconCharts = iconSVG(`<path d="M3 21h18"/>` +
		`<rect x="5" y="12" width="3.5" height="8" rx="1"/>` +
		`<rect x="10.2" y="7" width="3.5" height="13" rx="1"/>` +
		`<rect x="15.5" y="10" width="3.5" height="10" rx="1"/>`)
	iconCalendar = iconSVG(`<rect x="3" y="4.5" width="18" height="16" rx="2"/>` +
		`<path d="M3 9.5h18M8 3v3M16 3v3"/>`)
	iconUser = iconSVG(`<circle cx="12" cy="8" r="4"/>` +
		`<path d="M4.5 20a7.5 7.5 0 0 1 15 0"/>`)
	// iconSparkles 是「为你推荐」的小星光。
	iconSparkles = iconSVG(`<path d="M12 3l1.9 5.1L19 10l-5.1 1.9L12 17l-1.9-5.1L5 10l5.1-1.9z"/>` +
		`<path d="M19 15l.9 2.1L22 18l-2.1.9L19 21l-.9-2.1L16 18l2.1-.9z"/>`)
	// iconHeadset 是歌单卡右上角播放数的耳机图标。
	iconHeadset = iconSVG(`<path d="M4 14v-2a8 8 0 0 1 16 0v2"/>` +
		`<rect x="2.5" y="14" width="4" height="7" rx="1.6"/>` +
		`<rect x="17.5" y="14" width="4" height="7" rx="1.6"/>`)
)

// navIcon 返回侧栏导航项的图标。
func navIcon(p page) *ui.SVG {
	switch p {
	case pageHome:
		return iconHome
	case pageDaily:
		return iconCalendar
	case pageCharts:
		return iconCharts
	case pageProfile:
		return iconUser
	case pageSearch:
		return iconSearch
	case pageArtists:
		return iconArtists
	case pagePersonalFM:
		return iconFM
	case pageLibrary:
		return iconLibrary
	case pagePlaylistTags:
		return iconTag
	case pageImportPlaylist:
		return iconImport
	case pageRecent:
		return iconRecent
	case pageCloud:
		return iconCloud
	case pageTasks:
		return iconTasks
	case pageEffects:
		return iconHeadset
	case pagePlugins, pagePluginView:
		return iconSparkles
	case pageSettings:
		return iconSettings
	case pageListenRank:
		return iconCharts
	case pageListenTogether:
		return iconUser
	case pageAudioMatch:
		return iconMic
	}
	return iconDiscover
}

// playModeIcon 返回播放模式按钮的图标；未知模式按顺序播放。
func playModeIcon(mode string) *ui.SVG {
	switch NormalizePlayMode(mode) {
	case PlayModeLoop:
		return iconModeLoop
	case PlayModeSingle:
		return iconModeSingle
	case PlayModeShuffle:
		return iconModeShuffle
	}
	return iconModeSequence
}

// iconButton 是图标按钮的统一样式：28×28 的方形、悬停淡底、
// 可聚焦（ButtonBase），label 供辅助技术与测试定位，tip 是悬停提示。
func iconButton(c *ui.Context, icon *ui.SVG, label, tip string) ui.Element {
	b := roundButton(c, 16, c.Theme().Text, label)
	if tip != "" {
		b = b.Tooltip(tip)
	}
	return b.Children(func() {
		ui.Icon(c, icon).Size(16, 16)
	})
}

// iconButtonColor 是在深色面板/Now Playing 上用的图标按钮（Cloudy 的
// onDark 白墨）：图标与 hover 底都显式给色，不继承亮色主题的文字色。
func iconButtonColor(c *ui.Context, icon *ui.SVG, label, tip string, color ui.Color) ui.Element {
	b := roundButton(c, 16, color, label)
	if tip != "" {
		b = b.Tooltip(tip)
	}
	return b.Children(func() {
		ui.Icon(c, icon).Size(16, 16).TextColor(color)
	})
}

// iconButtonMuted 是同一套样式的禁用态：图标用次要文字色，点击由调用方
// 决定是否生效（不设 Disabled，避免提示与辅助技术读不到）。
func iconButtonMuted(c *ui.Context, icon *ui.SVG, label, tip string) ui.Element {
	b := roundButton(c, 16, c.Theme().TextMuted, label)
	if tip != "" {
		b = b.Tooltip(tip)
	}
	return b.Children(func() {
		ui.Icon(c, icon).Size(16, 16).TextColor(c.Theme().TextMuted)
	})
}
