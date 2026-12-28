package store

import (
	"errors"
	"reflect"
	"strings"
)

// errNilStore 是零值 *Store 的统一错误，避免各调用点各写一份。
var errNilStore = errors.New("store: 缺少存储")

// 配置偏好（音量 / 默认音质 / 主题 / 上次页面）走 JSON，理由见
// docs/architecture/06-delivery-plan.md §1.5：体量小、稀疏、需要可手工查看。
// 音质字符串由 services 解释成 domain.Quality，store 不认识 domain。

// PreferencesFile 是偏好的数据集名。
const PreferencesFile = "preferences"

// 偏好缺省值。音量默认满格，音质默认标准档，播放模式默认顺序；
// 关闭主窗默认直接退出（首次关闭时由主窗询问用户选择并记住）。
const (
	defaultVolume      = 1.0
	defaultQuality     = "standard"
	defaultPlayMode    = "sequence"
	defaultCloseToTray = false

	// maxVolume 是音量上限（150%）：超过 100% 的部分由 player 用软件增益+软
	// 限幅实现（对齐上游 PlaybackVolumePanel.qml maximumVolume=150）。
	maxVolume = 1.5
)

// 播放模式取值，与 services.PlayMode* / ui.PlayMode* 逐字一致。
// store 只存字符串，不认识上层枚举（与 Quality 同一做法）。
const (
	PlayModeSequence = "sequence"
	PlayModeLoop     = "loop"
	PlayModeSingle   = "single"
	PlayModeShuffle  = "shuffle"
)

// Preferences 是用户可调设置。字段越少越稳定：新增字段时保持零值可解释。
//
// CloseToTray 的零值是 false，与缺省值一致；文件里缺这个键时也按 false。
type Preferences struct {
	Volume      float64 `json:"volume"`
	Quality     string  `json:"quality"`
	Theme       string  `json:"theme,omitempty"`
	PlayMode    string  `json:"play_mode"`
	CloseToTray bool    `json:"close_to_tray"`
	// CloseChoiceMade 记录用户是否已在首次关窗时选择过「关闭/托盘」。
	CloseChoiceMade bool `json:"close_choice_made,omitempty"`
	// UserAgreementAccepted 记录用户是否已同意首次启动的用户协议；false 时
	// 启动会弹协议对话框（对齐上游 Shell/UserAgreementDialog.qml）。
	UserAgreementAccepted bool `json:"user_agreement_accepted,omitempty"`
	// 布局自定义（对齐上游 PlayerLayoutBoard / SidebarLayoutPopup 的基础版）：
	// PlayerBarOrder 是播放栏右侧控件顺序（动作 id 列表）；PlayerBarHidden 是
	// 被隐藏的动作 id；SidebarGroupOrder 是侧栏分组顺序（nav/mine/saved）；
	// SidebarNavCollapsed 折叠侧栏「主导航」分组。
	PlayerBarOrder      []string `json:"player_bar_order,omitempty"`
	PlayerBarHidden     []string `json:"player_bar_hidden,omitempty"`
	SidebarGroupOrder   []string `json:"sidebar_group_order,omitempty"`
	SidebarNavCollapsed bool     `json:"sidebar_nav_collapsed,omitempty"`
	// ThemeAccent 是「外观」里用户选的强调色（#rrggbb；空串=用封面色或默认色）。
	// 老文件没有该键时留空，无需迁移。
	ThemeAccent string `json:"theme_accent,omitempty"`
	// ThemeBackground 是「主题中心」自定义背景图片的绝对路径；空串=无背景。
	// 只是本机文件引用，不复制图片本身。
	ThemeBackground string `json:"theme_background,omitempty"`
	// Language 是界面语言（zh/en）；空串按中文，未覆盖文案回退中文。
	Language string `json:"language,omitempty"`
	// SidebarWidth 是拖宽后的侧栏像素宽；0 表示默认宽度。
	SidebarWidth int `json:"sidebar_width,omitempty"`
	// NpScene 是 Now Playing 背景场景下标（0 烟雾 … 7 月夜，8 封面色静态）；
	// 0 为默认，省略不写。
	NpScene int `json:"np_scene,omitempty"`
	// NpStageStyle 是律动页风格（0 流光 1 云阶 2 倾诉），NpSparks 是火花开关。
	NpStageStyle int  `json:"np_stage_style,omitempty"`
	NpSparks     bool `json:"np_sparks,omitempty"`
	// NpSkin 是播放页皮肤（空串/classic=经典；cover=封面歌词；photoWall=照片墙；
	// ktv=KTV；miro=米偌；claddagh=回环；cadenza=心象；cappella=群唱；fume=浮名；pendolo=时计；diorama=镜台）。
	// 与歌词皮肤（配色）不同，它决定「歌词」页签的整体排版。
	NpSkin string `json:"np_skin,omitempty"`
	// GlassOff 关闭液态玻璃（面板改实色）；GlassOpacity 是玻璃透明度
	// 0..100（0=实色，越大越透）；MotionLevel 动效档位 0/1/2；
	// FontFamily 应用字体族（空串=跟随系统）。
	GlassOff     bool   `json:"glass_off,omitempty"`
	GlassOpacity int    `json:"glass_opacity,omitempty"`
	MotionLevel  int    `json:"motion_level,omitempty"`
	FontFamily   string `json:"font_family,omitempty"`
	// PlaylistSort 是歌单详情的排序模式（0 默认 / 1 收藏时间 / 2 歌名 / 3 歌手）。
	PlaylistSort int `json:"playlist_sort,omitempty"`
	// DesktopLyricSize 是桌面歌词主行字号（0=默认 30）。
	DesktopLyricSize int `json:"desktop_lyric_size,omitempty"`
	// 桌面歌词的显示方式：下一行预览、加粗、对齐（0 居中 / 1 左 / 2 右 / 3 交替）。
	DesktopLyricNextLine bool `json:"desktop_lyric_next_line"`
	// DesktopLyricNextAlways 是有翻译时仍显示下一行；默认按 Cloudy 规则只显示翻译。
	DesktopLyricNextAlways bool `json:"desktop_lyric_next_always,omitempty"`
	DesktopLyricBold       bool `json:"desktop_lyric_bold"`
	DesktopLyricAlign      int  `json:"desktop_lyric_align,omitempty"`
	// DesktopLyricLook 是桌面歌词背景样式（glass/light/outline/color/plain）。
	DesktopLyricLook   string `json:"desktop_lyric_look,omitempty"`
	DesktopLyricWidth  int    `json:"desktop_lyric_width,omitempty"`
	DesktopLyricHeight int    `json:"desktop_lyric_height,omitempty"`
	// DesktopLyricX/Y 是拖动后记住的窗口左上角；0/0 表示按默认底部居中落位。
	DesktopLyricX int `json:"desktop_lyric_x,omitempty"`
	DesktopLyricY int `json:"desktop_lyric_y,omitempty"`
	// DesktopLyricLocked 是浮窗锁定（鼠标穿透，只能从托盘/快捷键/设置解锁）。
	DesktopLyricLocked bool `json:"desktop_lyric_locked,omitempty"`
	// LyricSkin 是歌词皮肤（空串/cover=跟随封面；mono/gold/teal/rose）。
	LyricSkin string `json:"lyric_skin,omitempty"`
	// LyricConvert 是歌词简繁转换档位（空串=关；t2s/s2t/s2tw/s2hk 对应
	// 繁→简/简→繁/繁→台/繁→港）。store 只存字符串，不认识 opencc。
	LyricConvert string `json:"lyric_convert,omitempty"`
	// LyricSnap 让拖动进度条时吸附到最近一句歌词句首（默认开）。
	LyricSnap bool `json:"lyric_snap"`
	// 播放行为：启动恢复上次播放（默认开）、切歌淡入淡出（默认关）。
	PlaybackResume bool `json:"playback_resume"`
	PlaybackFade   bool `json:"playback_fade,omitempty"`
	// 淡变时长（毫秒）与曲线（"equalPower" 等功率 / "linear" 线性）。
	// PlaybackFadeDurationMS 用指针区分「未设置」（nil → UI 默认 2000ms）与
	// 用户显式选择的 0ms（关闭淡变效果但保留开关）。
	PlaybackFadeDurationMS *int   `json:"playback_fade_duration_ms,omitempty"`
	PlaybackFadeCurve      string `json:"playback_fade_curve,omitempty"`
	// 音量归一化（LUFS）：开关、基准响度、最大增益上限（dB）。
	NormalizeEnabled    bool    `json:"normalize_enabled,omitempty"`
	NormalizeTargetLUFS float64 `json:"normalize_target_lufs,omitempty"`
	NormalizeMaxGainDB  float64 `json:"normalize_max_gain_db,omitempty"`
	// 弹幕（W5）：默认关闭；两个开关分别控制播放页（歌曲）与 MV 页。
	// 外观参数共享：透明度 20..100、速度 0.5..2、字号 12..28、
	// 密度 1/2/3（稀疏/适中/密集）、显示区域 25/50/100（顶部/上半屏/全屏）。
	BarrageEnabled   bool    `json:"barrage_enabled,omitempty"`
	BarrageMVEnabled bool    `json:"barrage_mv_enabled,omitempty"`
	BarrageOpacity   int     `json:"barrage_opacity,omitempty"`
	BarrageSpeed     float64 `json:"barrage_speed,omitempty"`
	BarrageFontSize  int     `json:"barrage_font_size,omitempty"`
	BarrageDensity   int     `json:"barrage_density,omitempty"`
	BarrageArea      int     `json:"barrage_area,omitempty"`
	// AudioOutputDevice 是用户选择的输出设备标识（pactl sink name /
	// wpctl node id）；空串表示跟随系统默认。实际切换由 audiooutput 包
	// 在设置页操作，store 只负责记住选择。
	AudioOutputDevice string `json:"audio_output_device,omitempty"`
	// 均衡器（EQ）：开关、临时旁路、前级 dB、10 段增益 dB 与当前预设名。
	// EQGains 为空表示尚未设置过（UI 按平直处理）；老偏好文件缺键即走默认。
	EQEnabled bool      `json:"eq_enabled,omitempty"`
	EQBypass  bool      `json:"eq_bypass,omitempty"`
	EQPreamp  float64   `json:"eq_preamp,omitempty"`
	EQGains   []float64 `json:"eq_gains,omitempty"`
	EQPreset  string    `json:"eq_preset,omitempty"`
	// ShortcutOverrides 是窗口快捷键自定义：动作名 → 编码后的按键。
	ShortcutOverrides map[string]string `json:"shortcut_overrides,omitempty"`
	// GlobalShortcutsEnabled 控制全局快捷键是否注册（默认开启）；
	// GlobalShortcutOverrides 是动作名 → MyGo 加速器。
	GlobalShortcutsEnabled  bool              `json:"global_shortcuts_enabled"`
	GlobalShortcutOverrides map[string]string `json:"global_shortcut_overrides,omitempty"`
}

// DefaultPreferences 返回缺省偏好。
func DefaultPreferences() Preferences {
	return Preferences{
		Volume:                 defaultVolume,
		Quality:                defaultQuality,
		PlayMode:               defaultPlayMode,
		CloseToTray:            defaultCloseToTray,
		PlaybackResume:         true,
		GlassOpacity:           60,
		DesktopLyricNextLine:   true,
		DesktopLyricBold:       true,
		LyricSnap:              true,
		GlobalShortcutsEnabled: true,
		// 弹幕默认关闭（避免干扰），外观参数取上游 BarragePanel 默认档。
		BarrageOpacity:  100,
		BarrageSpeed:    1,
		BarrageFontSize: 16,
		BarrageDensity:  2,
		BarrageArea:     50,
	}
}

// preferencesWire 用指针区分「文件里没有这个字段」与「显式写成 0/空串/false」：
// 前者套缺省值，后者尊重用户选择（例如静音 volume=0、关掉关闭到托盘）。
type preferencesWire struct {
	Volume                  *float64           `json:"volume"`
	Quality                 *string            `json:"quality"`
	Theme                   *string            `json:"theme,omitempty"`
	LastPage                *string            `json:"last_page,omitempty"`
	PlayMode                *string            `json:"play_mode,omitempty"`
	CloseToTray             *bool              `json:"close_to_tray,omitempty"`
	CloseChoiceMade         *bool              `json:"close_choice_made,omitempty"`
	UserAgreementAccepted   *bool              `json:"user_agreement_accepted,omitempty"`
	PlayerBarOrder          *[]string          `json:"player_bar_order,omitempty"`
	PlayerBarHidden         *[]string          `json:"player_bar_hidden,omitempty"`
	SidebarGroupOrder       *[]string          `json:"sidebar_group_order,omitempty"`
	SidebarNavCollapsed     *bool              `json:"sidebar_nav_collapsed,omitempty"`
	ThemeAccent             *string            `json:"theme_accent,omitempty"`
	ThemeBackground         *string            `json:"theme_background,omitempty"`
	Language                *string            `json:"language,omitempty"`
	SidebarWidth            *int               `json:"sidebar_width,omitempty"`
	NpScene                 *int               `json:"np_scene,omitempty"`
	NpStageStyle            *int               `json:"np_stage_style,omitempty"`
	NpSparks                *bool              `json:"np_sparks,omitempty"`
	NpSkin                  *string            `json:"np_skin,omitempty"`
	GlassOff                *bool              `json:"glass_off,omitempty"`
	GlassOpacity            *int               `json:"glass_opacity,omitempty"`
	MotionLevel             *int               `json:"motion_level,omitempty"`
	FontFamily              *string            `json:"font_family,omitempty"`
	PlaylistSort            *int               `json:"playlist_sort,omitempty"`
	DesktopLyricSize        *int               `json:"desktop_lyric_size,omitempty"`
	DesktopLyricNextLine    *bool              `json:"desktop_lyric_next_line,omitempty"`
	DesktopLyricNextAlways  *bool              `json:"desktop_lyric_next_always,omitempty"`
	DesktopLyricBold        *bool              `json:"desktop_lyric_bold,omitempty"`
	DesktopLyricAlign       *int               `json:"desktop_lyric_align,omitempty"`
	DesktopLyricLook        *string            `json:"desktop_lyric_look,omitempty"`
	DesktopLyricWidth       *int               `json:"desktop_lyric_width,omitempty"`
	DesktopLyricHeight      *int               `json:"desktop_lyric_height,omitempty"`
	DesktopLyricX           *int               `json:"desktop_lyric_x,omitempty"`
	DesktopLyricY           *int               `json:"desktop_lyric_y,omitempty"`
	DesktopLyricLocked      *bool              `json:"desktop_lyric_locked,omitempty"`
	LyricSkin               *string            `json:"lyric_skin,omitempty"`
	LyricConvert            *string            `json:"lyric_convert,omitempty"`
	LyricSnap               *bool              `json:"lyric_snap,omitempty"`
	PlaybackResume          *bool              `json:"playback_resume,omitempty"`
	PlaybackFade            *bool              `json:"playback_fade,omitempty"`
	PlaybackFadeDurationMS  *int               `json:"playback_fade_duration_ms,omitempty"`
	PlaybackFadeCurve       *string            `json:"playback_fade_curve,omitempty"`
	AudioOutputDevice       *string            `json:"audio_output_device,omitempty"`
	EQEnabled               *bool              `json:"eq_enabled,omitempty"`
	EQBypass                *bool              `json:"eq_bypass,omitempty"`
	EQPreamp                *float64           `json:"eq_preamp,omitempty"`
	EQGains                 *[]float64         `json:"eq_gains,omitempty"`
	EQPreset                *string            `json:"eq_preset,omitempty"`
	BarrageEnabled          *bool              `json:"barrage_enabled,omitempty"`
	BarrageMVEnabled        *bool              `json:"barrage_mv_enabled,omitempty"`
	BarrageOpacity          *int               `json:"barrage_opacity,omitempty"`
	BarrageSpeed            *float64           `json:"barrage_speed,omitempty"`
	BarrageFontSize         *int               `json:"barrage_font_size,omitempty"`
	BarrageDensity          *int               `json:"barrage_density,omitempty"`
	BarrageArea             *int               `json:"barrage_area,omitempty"`
	ShortcutOverrides       *map[string]string `json:"shortcut_overrides,omitempty"`
	GlobalShortcutsEnabled  *bool              `json:"global_shortcuts_enabled,omitempty"`
	GlobalShortcutOverrides *map[string]string `json:"global_shortcut_overrides,omitempty"`
}

// NormalizePlayMode 收敛到四种取值；空串与未知值回落顺序播放。
// store 层自己判一次，避免坏偏好把非法模式漏给上层。
func NormalizePlayMode(mode string) string {
	switch strings.ToLower(strings.TrimSpace(mode)) {
	case PlayModeLoop:
		return PlayModeLoop
	case PlayModeSingle:
		return PlayModeSingle
	case PlayModeShuffle:
		return PlayModeShuffle
	default:
		return PlayModeSequence
	}
}

// LoadPreferences 读取偏好；文件不存在时返回缺省值。内容损坏时报错，
// 不静默覆盖用户数据。
func LoadPreferences(st *Store) (Preferences, error) {
	return loadPreferences(st)
}

func loadPreferences(st *Store) (Preferences, error) {
	if st == nil {
		return Preferences{}, errNilStore
	}
	var wire preferencesWire
	found, err := st.Read(PreferencesFile, &wire)
	if err != nil {
		return Preferences{}, err
	}
	if !found {
		return DefaultPreferences(), nil
	}
	prefs := DefaultPreferences()
	if wire.Volume != nil {
		prefs.Volume = clampVolume(*wire.Volume)
	}
	if wire.Quality != nil {
		prefs.Quality = *wire.Quality
	}
	if prefs.Quality == "" {
		prefs.Quality = defaultQuality
	}
	if wire.Theme != nil {
		prefs.Theme = *wire.Theme
	}
	// last_page 是旧版本页面记忆键：读入后忽略（不再迁移到 Preferences），
	// 只是让已有偏好文件继续可读、不因未知旧字段报错。
	_ = wire.LastPage
	if wire.PlayMode != nil {
		prefs.PlayMode = NormalizePlayMode(*wire.PlayMode)
	}
	if wire.CloseToTray != nil {
		prefs.CloseToTray = *wire.CloseToTray
	}
	if wire.CloseChoiceMade != nil {
		prefs.CloseChoiceMade = *wire.CloseChoiceMade
	}
	if wire.UserAgreementAccepted != nil {
		prefs.UserAgreementAccepted = *wire.UserAgreementAccepted
	}
	if wire.PlayerBarOrder != nil {
		prefs.PlayerBarOrder = append([]string(nil), (*wire.PlayerBarOrder)...)
	}
	if wire.PlayerBarHidden != nil {
		prefs.PlayerBarHidden = append([]string(nil), (*wire.PlayerBarHidden)...)
	}
	if wire.SidebarGroupOrder != nil {
		prefs.SidebarGroupOrder = append([]string(nil), (*wire.SidebarGroupOrder)...)
	}
	if wire.SidebarNavCollapsed != nil {
		prefs.SidebarNavCollapsed = *wire.SidebarNavCollapsed
	}
	if wire.ThemeAccent != nil {
		prefs.ThemeAccent = *wire.ThemeAccent
	}
	if wire.ThemeBackground != nil {
		prefs.ThemeBackground = *wire.ThemeBackground
	}
	if wire.Language != nil {
		prefs.Language = *wire.Language
	}
	if wire.SidebarWidth != nil {
		prefs.SidebarWidth = *wire.SidebarWidth
	}
	if wire.NpScene != nil {
		prefs.NpScene = *wire.NpScene
	}
	if wire.NpStageStyle != nil {
		prefs.NpStageStyle = *wire.NpStageStyle
	}
	if wire.NpSparks != nil {
		prefs.NpSparks = *wire.NpSparks
	}
	if wire.NpSkin != nil {
		prefs.NpSkin = *wire.NpSkin
	}
	if wire.GlassOff != nil {
		prefs.GlassOff = *wire.GlassOff
	}
	if wire.GlassOpacity != nil {
		prefs.GlassOpacity = clampGlassOpacity(*wire.GlassOpacity)
	} else if prefs.GlassOff {
		// 旧偏好只有 glass_off=true：迁移成透明度 0（实色）。
		prefs.GlassOpacity = 0
	}
	if wire.MotionLevel != nil {
		prefs.MotionLevel = *wire.MotionLevel
	}
	if wire.FontFamily != nil {
		prefs.FontFamily = *wire.FontFamily
	}
	if wire.PlaylistSort != nil {
		prefs.PlaylistSort = *wire.PlaylistSort
	}
	if wire.DesktopLyricSize != nil {
		prefs.DesktopLyricSize = *wire.DesktopLyricSize
	}
	if wire.DesktopLyricNextLine != nil {
		prefs.DesktopLyricNextLine = *wire.DesktopLyricNextLine
	}
	if wire.DesktopLyricNextAlways != nil {
		prefs.DesktopLyricNextAlways = *wire.DesktopLyricNextAlways
	}
	if wire.DesktopLyricBold != nil {
		prefs.DesktopLyricBold = *wire.DesktopLyricBold
	}
	if wire.DesktopLyricAlign != nil {
		align := *wire.DesktopLyricAlign
		if align < 0 || align > 3 {
			align = 0
		}
		prefs.DesktopLyricAlign = align
	}
	if wire.DesktopLyricLook != nil {
		look := *wire.DesktopLyricLook
		switch look {
		case "glass", "light", "outline", "color", "plain":
			prefs.DesktopLyricLook = look
		default:
			prefs.DesktopLyricLook = "glass"
		}
	}
	if wire.DesktopLyricWidth != nil {
		prefs.DesktopLyricWidth = clampLyricDim(*wire.DesktopLyricWidth, 360, 1600)
	}
	if wire.DesktopLyricHeight != nil {
		prefs.DesktopLyricHeight = clampLyricDim(*wire.DesktopLyricHeight, 96, 600)
	}
	if wire.DesktopLyricX != nil {
		prefs.DesktopLyricX = *wire.DesktopLyricX
	}
	if wire.DesktopLyricY != nil {
		prefs.DesktopLyricY = *wire.DesktopLyricY
	}
	if wire.DesktopLyricLocked != nil {
		prefs.DesktopLyricLocked = *wire.DesktopLyricLocked
	}
	if wire.LyricSkin != nil {
		prefs.LyricSkin = *wire.LyricSkin
	}
	if wire.LyricConvert != nil {
		prefs.LyricConvert = *wire.LyricConvert
	}
	if wire.LyricSnap != nil {
		prefs.LyricSnap = *wire.LyricSnap
	}
	if wire.PlaybackResume != nil {
		prefs.PlaybackResume = *wire.PlaybackResume
	}
	if wire.PlaybackFade != nil {
		prefs.PlaybackFade = *wire.PlaybackFade
	}
	if wire.PlaybackFadeDurationMS != nil {
		ms := *wire.PlaybackFadeDurationMS
		prefs.PlaybackFadeDurationMS = &ms
	}
	if wire.PlaybackFadeCurve != nil {
		prefs.PlaybackFadeCurve = *wire.PlaybackFadeCurve
	}
	if wire.AudioOutputDevice != nil {
		prefs.AudioOutputDevice = strings.TrimSpace(*wire.AudioOutputDevice)
	}
	if wire.EQEnabled != nil {
		prefs.EQEnabled = *wire.EQEnabled
	}
	if wire.EQBypass != nil {
		prefs.EQBypass = *wire.EQBypass
	}
	if wire.EQPreamp != nil {
		prefs.EQPreamp = clampEQDB(*wire.EQPreamp, -24, 12)
	}
	if wire.EQGains != nil {
		gains := make([]float64, len(*wire.EQGains))
		for i, g := range *wire.EQGains {
			gains[i] = clampEQDB(g, -12, 12)
		}
		prefs.EQGains = gains
	}
	if wire.EQPreset != nil {
		prefs.EQPreset = *wire.EQPreset
	}
	if wire.BarrageEnabled != nil {
		prefs.BarrageEnabled = *wire.BarrageEnabled
	}
	if wire.BarrageMVEnabled != nil {
		prefs.BarrageMVEnabled = *wire.BarrageMVEnabled
	}
	if wire.BarrageOpacity != nil {
		prefs.BarrageOpacity = clampRangeInt(*wire.BarrageOpacity, 20, 100, 100)
	}
	if wire.BarrageSpeed != nil {
		prefs.BarrageSpeed = clampRangeFloat(*wire.BarrageSpeed, 0.5, 2, 1)
	}
	if wire.BarrageFontSize != nil {
		prefs.BarrageFontSize = clampRangeInt(*wire.BarrageFontSize, 12, 28, 16)
	}
	if wire.BarrageDensity != nil {
		prefs.BarrageDensity = clampRangeInt(*wire.BarrageDensity, 1, 3, 2)
	}
	if wire.BarrageArea != nil {
		switch *wire.BarrageArea {
		case 25, 50, 100:
			prefs.BarrageArea = *wire.BarrageArea
		default:
			prefs.BarrageArea = 50
		}
	}
	if wire.ShortcutOverrides != nil {
		prefs.ShortcutOverrides = *wire.ShortcutOverrides
	}
	if wire.GlobalShortcutsEnabled != nil {
		prefs.GlobalShortcutsEnabled = *wire.GlobalShortcutsEnabled
	}
	if wire.GlobalShortcutOverrides != nil {
		prefs.GlobalShortcutOverrides = *wire.GlobalShortcutOverrides
	}
	return prefs, nil
}

// SavePreferences 原子写入偏好，权限 0644。非法音量收敛到 [0,1]。
// 这是「整份覆盖」入口，只该用于真正重置/替换整份偏好；字段级修改请用
// UpdatePreferences，否则并发调用会把别人刚改的字段覆盖回旧值。
func SavePreferences(st *Store, prefs Preferences) error {
	if st == nil {
		return errNilStore
	}
	st.prefsMu.Lock()
	defer st.prefsMu.Unlock()
	return savePreferences(st, prefs)
}

// savePreferences 是 SavePreferences 的无锁实现，调用方须已持 prefsMu。
func savePreferences(st *Store, prefs Preferences) error {
	if prefs.Quality == "" {
		prefs.Quality = defaultQuality
	}
	prefs.PlayMode = NormalizePlayMode(prefs.PlayMode)
	prefs.Volume = clampVolume(prefs.Volume)
	return st.Write(PreferencesFile, prefs, false)
}

// UpdatePreferences 在 store 实例锁内读取当前偏好、交给 mutate 只改需要的字段、
// 内容真的变了才原子写回。并发调用因此串行化：后一个调用读到前一个的结果，
// 不会各读旧快照再整份覆盖而丢字段。
//
// mutate 返回错误即放弃本次修改（不落盘）；读取失败也不写，绝不把损坏的偏好
// 静默重置成缺省值。内容未变（mutate 无实际改动）时跳过写，保持 00ba181 的
// 「未变不写」优化。
func (st *Store) UpdatePreferences(mutate func(prefs *Preferences) error) error {
	if st == nil {
		return errNilStore
	}
	if mutate == nil {
		return errors.New("store: UpdatePreferences 缺少变更函数")
	}
	st.prefsMu.Lock()
	defer st.prefsMu.Unlock()
	prefs, err := loadPreferences(st)
	if err != nil {
		return err
	}
	before := prefs
	if err := mutate(&prefs); err != nil {
		return err
	}
	if reflect.DeepEqual(before, prefs) {
		return nil
	}
	return savePreferences(st, prefs)
}

// clampLyricDim 收敛桌面歌词窗口尺寸；非法/0 表示用默认。
func clampLyricDim(v, lo, hi int) int {
	if v <= 0 {
		return 0
	}
	if v < lo {
		return lo
	}
	if v > hi {
		return hi
	}
	return v
}

// clampGlassOpacity 把液态玻璃透明度收敛到 0..100。
func clampGlassOpacity(v int) int {
	if v < 0 {
		return 0
	}
	if v > 100 {
		return 100
	}
	return v
}

// clampEQDB 把 EQ 增益/前级收敛到 [lo, hi]；NaN 归 0。
func clampEQDB(v, lo, hi float64) float64 {
	switch {
	case v != v: // NaN
		return 0
	case v < lo:
		return lo
	case v > hi:
		return hi
	default:
		return v
	}
}

// clampRangeInt 把整型偏好收敛到 [lo, hi]；越界用 fallback（不是端点值），
// 避免坏配置把弹幕字体等直接拉到极端。
func clampRangeInt(v, lo, hi, fallback int) int {
	if v < lo || v > hi {
		return fallback
	}
	return v
}

// clampRangeFloat 把浮点偏好收敛到 [lo, hi]；NaN 或越界用 fallback。
func clampRangeFloat(v, lo, hi, fallback float64) float64 {
	if v != v || v < lo || v > hi {
		return fallback
	}
	return v
}

// clampVolume 把音量收敛到 [0,1.5]（150% 软件增益上限）；越界值不报错，
// 避免坏配置让播放不可用。上限与 player.maxVolumeBoost / UI 滑杆一致。
func clampVolume(v float64) float64 {
	switch {
	case v < 0:
		return 0
	case v > maxVolume:
		return maxVolume
	case v != v: // NaN
		return defaultVolume
	default:
		return v
	}
}
