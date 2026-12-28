package ui

// 轻量界面 i18n：中文原文即资源键，英文表只覆盖高频文案（设置 / 侧栏 /
// 菜单 / 主要按钮）。查不到时原样返回中文，保证新增文案不会出现空字符串。
//
// 不引入 x/text 或第三方 i18n 库：本仓库只有中英两档，且 Cloudy 的文案
// 仍以中文为源；按 key 查表比维护 message ID 更不容易漏。

import (
	"strings"

	"github.com/egoist/mygo/ui"
)

// 界面语言取值；空串与未知值都按中文。
const (
	langChinese = "zh"
	langEnglish = "en"
)

// normalizeLanguage 收敛语言偏好：en/english/en-* → en，其余 → zh。
func normalizeLanguage(v string) string {
	v = strings.ToLower(strings.TrimSpace(v))
	if v == "en" || v == "english" || strings.HasPrefix(v, "en-") {
		return langEnglish
	}
	return langChinese
}

// languageIndex 返回设置页分段控件的下标（0=中文，1=English）。
func languageIndex(lang string) int {
	if normalizeLanguage(lang) == langEnglish {
		return 1
	}
	return 0
}

// languageValue 把设置页下标转成偏好字符串。
func languageValue(idx int) string {
	if idx == 1 {
		return langEnglish
	}
	return langChinese
}

// translate 按语言查英文表；英文缺失或语言为中文时返回原文。
func translate(lang, zh string) string {
	if normalizeLanguage(lang) != langEnglish {
		return zh
	}
	if en, ok := enText[zh]; ok && en != "" {
		return en
	}
	return zh
}

// tr 是 Shell 的翻译入口。
func (s *Shell) tr(zh string) string { return translate(s.language, zh) }

// lang 返回当前界面语言。
func (s *Shell) lang() string { return normalizeLanguage(s.language) }

// setLanguage 应用并保存语言偏好；保存失败只提示，不影响本次界面。
func (s *Shell) setLanguage(idx int) {
	lang := languageValue(idx)
	if lang == s.language {
		return
	}
	s.language = lang
	s.languagePick = languageIndex(lang)
	if save := s.deps.SaveLanguage; save != nil {
		if err := save(lang); err != nil {
			s.notice = "保存语言设置失败：" + s.briefReason(err)
		}
	}
	s.refresh()
}

// languageSection 是设置页末尾的「语言」分组。
func (s *Shell) languageSection(c *ui.Context, k *settingsKit) {
	k.group(c, "语言", func() {
		k.row(c, "语言", "界面语言；未覆盖的文案回退中文", func() {
			if k.pick(c, "语言", &s.languagePick, "中文", "English") {
				s.setLanguage(s.languagePick)
			}
		})
	})
}

// enText 是英文资源表。键是源码里的中文原文，值是英文；缺失回退中文。
// 只收录界面骨架与设置页高频项，新增文案可以先不翻译。
var enText = map[string]string{
	// ---- 设置页骨架 ----
	"设置":          "Settings",
	"音质、音量、歌词与外观": "Sound quality, volume, lyrics, and appearance",
	"外观":          "Appearance",
	"主题":          "Theme",
	"主题中心":        "Theme Center",
	"强调色":         "Accent color",
	"液态玻璃透明度":     "Liquid glass opacity",
	"动效":          "Motion",
	"字体":          "Font",
	"语言":          "Language",
	"自定义背景":       "Custom background",
	"选择图片":        "Choose Image",
	"清除":          "Clear",
	"背景预览":        "Background preview",
	"未设置":         "Not set",
	"播放":          "Playback",
	"歌词":          "Lyrics",
	"窗口行为":        "Window Behavior",
	"关于":          "About",
	"隐私与数据":       "Privacy & Data",
	"快捷键":         "Shortcuts",
	"均衡器":         "Equalizer",
	"听歌偏好":        "Listening Preferences",
	"数据备份":        "Backup",
	"插件":          "Plugins",
	"插件管理":        "Manage Plugins",
	"布局":          "Layout",
	"系统":          "System",
	"网络":          "Network",
	"音量归一化":       "Loudness Normalization",
	"音频输出":        "Audio Output",
	"播放栏控件":       "Player Bar Controls",
	"侧栏分组":        "Sidebar Groups",
	"日志":          "Logs",

	// ---- 设置页高频行文案 ----
	"默认音质":   "Default quality",
	"音量":     "Volume",
	"播放页皮肤":  "Now Playing skin",
	"歌词皮肤":   "Lyric skin",
	"时计":     "Pendolo",
	"钟表机械":   "Clockwork",
	"高负载":    "High load",
	"暂无歌词":   "No lyrics",
	"歌词加载中…": "Loading lyrics…",
	"歌词加载失败": "Couldn't load lyrics",
	"决定播放页歌词页签的整体排版；时计、镜台为高负载样式，小窗或减弱动效时自动降级": "Overall layout of the Now Playing lyrics tab; Pendolo and Diorama are high-load skins and degrade in small windows or with reduced motion",
	"进度条歌词吸附":      "Progress bar lyric snap",
	"桌面歌词":         "Desktop lyrics",
	"桌面歌词窗口":       "Desktop lyrics window",
	"桌面歌词字号":       "Desktop lyrics font size",
	"锁定桌面歌词":       "Lock desktop lyrics",
	"最小化到托盘":       "Minimize to tray",
	"关闭主窗口时最小化到托盘": "Minimize to tray on close",
	"导出日志":         "Export logs",
	"检查更新":         "Check for updates",
	"保存":           "Save",
	"清空":           "Clear",
	"导出":           "Export",
	"导入":           "Import",
	"备份口令":         "Backup passphrase",
	"导出备份":         "Export backup",
	"导入备份":         "Import backup",
	"启用均衡器":        "Enable equalizer",
	"前级增益":         "Preamp",
	"旁路":           "Bypass",
	"预设":           "Preset",
	"恢复默认":         "Restore defaults",
	"启用音量归一化":      "Enable loudness normalization",
	"基准响度":         "Target loudness",
	"最大增益":         "Maximum gain",
	"开机自启":         "Start at login",
	"使用系统代理":       "Use system proxy",
	"DoH 解析":       "DoH resolver",
	"输出设备":         "Output device",
	"搜索历史":         "Search history",
	"播放历史":         "Play history",
	"启用全局快捷键":      "Enable global shortcuts",
	"恢复默认快捷键":      "Restore default shortcuts",
	"折叠主导航":        "Collapse main navigation",
	"切歌淡入淡出":       "Crossfade on track change",
	"启动恢复上次播放":     "Resume last playback on launch",
	"淡变时长":         "Fade duration",
	"淡变曲线":         "Fade curve",
	"推荐模式":         "Recommendation mode",
	"推荐权重":         "Recommendation weight",
	"风格权重":         "Style weight",
	"语言权重":         "Language weight",
	"年龄":           "Age",
	"性别":           "Gender",
	"加载中":          "Loading",
	"版本":           "Version",
	"构建信息":         "Build info",
	"许可证":          "License",
	"版权":           "Copyright",
	"暂无崩溃记录":       "No crash records",
	"崩溃记录":         "Crash records",
	"账号":           "Account",

	// 设置选项值
	"跟随系统":    "Follow system",
	"亮色":      "Light",
	"暗色":      "Dark",
	"完整":      "Full",
	"简洁":      "Subtle",
	"关闭":      "Off",
	"标准":      "Standard",
	"高品":      "High",
	"无损":      "Lossless",
	"蝰蛇母带":    "Viper Master",
	"蝰蛇全景声":   "Viper Atmos",
	"中文":      "中文",
	"English": "English",

	// 播放页皮肤名
	"经典":   "Classic",
	"封面歌词": "Cover Lyrics",
	"照片墙":  "Photo Wall",
	"KTV":  "KTV",
	"米偌":   "Miro",
	"回环":   "Claddagh",
	"心象":   "Cadenza",
	"群唱":   "Cappella",
	"浮名":   "Fume",
	"镜台":   "Diorama",

	// ---- 侧栏 ----
	"为你推荐":  "For You",
	"每日推荐":  "Daily Recommendations",
	"私人 FM": "Personal FM",
	"排行榜":   "Charts",
	"免费听":   "Free Listening",
	"听歌排行":  "Listening Rank",
	"一起听":   "Listen Together",
	"听歌识曲":  "Song Recognition",
	"搜索结果":  "Search Results",
	"我的歌单":  "My Playlists",
	"收藏的歌单": "Saved Playlists",
	"我的主页":  "Profile",
	"任务中心":  "Tasks",
	"退出登录":  "Sign Out",
	"扫码登录":  "Scan to Sign In",
	"已登录":   "Signed in",
	"账号菜单":  "Account menu",
	"未登录：可浏览首页与排行榜，歌单与每日推荐需登录": "Not signed in: you can browse home and charts; playlists and daily picks need sign-in",

	// ---- 菜单 ----
	"播放设置":               "Playback Settings",
	"播放速度":               "Playback Speed",
	"A-B 循环":             "A-B Loop",
	"定时关闭":               "Sleep Timer",
	"设 A（当前）":            "Set A (now)",
	"设 B（当前）":            "Set B (now)",
	"清除 A-B":             "Clear A-B",
	"倍速 / A-B 循环 / 定时关闭": "Speed / A-B loop / sleep timer",
	"立即播放":               "Play Now",
	"下一首播放":              "Play Next",
	"排队候播":               "Add to Queue",
	"加入歌单":               "Add to Playlist",
	"歌曲详情":               "Song Details",
	"查看歌手":               "View Artist",
	"查看专辑":               "View Album",
	"从歌单删除":              "Remove from Playlist",
	"分享":                 "Share",
	"复制信息":               "Copy Info",
	"播放 / 暂停":            "Play / Pause",
	"下一首":                "Next",
	"上一首":                "Previous",
	"歌词面板":               "Lyrics Panel",
	"切换播放模式":             "Change Play Mode",
	"搜索命令":               "Search commands",
	"输入命令名…":             "Type a command…",
	"保存图片":               "Save Image",
	"复制图片":               "Copy Image",
	"复制文本":               "Copy Text",
	"分享统计":               "Share Stats",

	// ---- 播放栏 / 主要按钮 ----
	"暂停":             "Pause",
	"更多":             "More",
	"队列":             "Queue",
	"播放页":            "Now Playing",
	"迷你播放器":          "Mini Player",
	"打开 Now Playing": "Open Now Playing",
	"显示歌词":           "Show lyrics",
	"打开桌面歌词":         "Open desktop lyrics",
	"打开或收起歌词":        "Open or hide lyrics",
	"收藏":             "Favorite",
	"已收藏":            "Favorited",
	"播放全部":           "Play All",
	"下载":             "Download",
	"登录":             "Sign In",
	"刷新":             "Refresh",
	"搜索":             "Search",
	"全局搜索":           "Global search",
	"搜索歌曲":           "Search songs",
	"后退":             "Back",
	"返回上一页":          "Go back",
	"刷新当前页":          "Refresh page",
	"重新加载当前页":        "Reload the current page",
	"关闭窗口":           "Close window",

	// ---- 主题中心 / 词云 / 统计分享 ----
	"主题预设": "Theme presets",
	"纯客户端预设，只改亮暗与强调色":                   "Pure client presets that only change lightness and accent color",
	"图片按 cover 铺满窗口，暗/亮主题自动加遮罩；未做裁剪编辑器": "Image fills the window with cover; dark/light themes add a scrim; no crop editor",
	"界面语言；未覆盖的文案回退中文":                   "UI language; untranslated text falls back to Chinese",
	"加载中…":            "Loading…",
	"重试":              "Retry",
	"背景不可用：":          "Background unavailable: ",
	"经典红":             "Classic Red",
	"午夜蓝":             "Midnight Blue",
	"晨光陶土":            "Dawn Clay",
	"森林绿":             "Forest Green",
	"紫罗兰夜":            "Violet Night",
	"玫瑰日":             "Rose Day",
	"跟随系统 · Cloudy 红": "Follow system · Cloudy red",
	"深色 · 海蓝":         "Dark · Ocean blue",
	"浅色 · 陶土":         "Light · Clay",
	"跟随系统 · 青草":       "Follow system · Grass",
	"深色 · 紫罗兰":        "Dark · Violet",
	"浅色 · 玫瑰":         "Light · Rose",
	"热词词云":            "Hotword Cloud",
	"词越大代表出现频次越高；点词条按词找歌": "Bigger words appear more often; click a word to find songs",
	"本机播放次数与时长（智能分类暂未开放）": "Local play counts and listening time (smart categories not yet available)",
	"刷新听歌统计":             "Refresh listening stats",
	"本周":                 "This week",
	"全部":                 "All",
	"全部时间":               "All time",
	"自 %s 起":             "Since %s",
	"播放次数":               "Play count",
	"听歌时长":               "Listening time",
	"时间范围":               "Date range",
	"次":                  "plays",
	"首":                  "tracks",
	"位":                  "artists",
	"张":                  "albums",
	"暂无记录":               "No records",
	"最常听歌曲":              "Top Songs",
	"最常听歌手":              "Top Artists",
	"最常听专辑":              "Top Albums",
	"EchoMusicGo · 本机统计": "EchoMusicGo · local stats",

	// ---- 命令面板 ----
	"我喜爱的音乐":             "Liked Music",
	"已购音乐":               "Purchased Music",
	"听歌统计":               "Listening Stats",
	"歌手分类":               "Artist Categories",
	"歌单分类":               "Playlist Categories",
	"导入歌单":               "Import Playlist",
	"打开剪贴板分享":            "Open Share from Clipboard",
	"最近播放":               "Recently Played",
	"云盘":                 "Cloud Drive",
	"音效广场":               "Sound Effects",
	"首页：每日推荐与榜单":         "Home: daily picks and charts",
	"根据口味每日更新":           "Updated daily to your taste",
	"官方榜单与全部榜单":          "Official charts and all charts",
	"账号资料与我的歌单":          "Account profile and my playlists",
	"默认收藏歌单":             "Default favorite playlist",
	"已购买的单曲与专辑":          "Purchased tracks and albums",
	"本周与全部的播放次数、榜单":      "Weekly/all play counts and rankings",
	"本周/全部排行与云历史":        "Weekly/all rankings and cloud history",
	"创建或加入房间，同步听歌与聊天":    "Create or join rooms, listen and chat together",
	"录入一段声音识别歌曲":         "Identify a song from a short recording",
	"搜索歌曲、歌手与专辑":         "Search songs, artists, and albums",
	"按性别与曲风浏览":           "Browse by gender and style",
	"连续推荐":               "Continuous recommendations",
	"自建与收藏":              "Created and saved",
	"按标签浏览":              "Browse by tag",
	"从分享链接导入":            "Import from a share link",
	"从剪贴板里的分享链接打开专辑/歌手":  "Open an album/artist from a share link in the clipboard",
	"本机与云端历史":            "Local and cloud history",
	"音乐云盘":               "Music cloud drive",
	"后台任务进度、重试与取消":       "Background task progress, retry, and cancel",
	"安装、启停与授权插件":         "Install, enable, and authorize plugins",
	"歌手音效 / 耳机专属 / 音效市场": "Artist effects / headphone presets / effects market",
	"外观、播放与账号":           "Appearance, playback, and account",
	"控制当前播放":             "Control current playback",
	"队列切歌":               "Switch tracks in the queue",
	"顺序 / 循环 / 单曲 / 随机":  "Sequence / loop / single / shuffle",
}
