package ui

// 全屏播放页（S17 试点，Folia 方向的 Now Playing 舞台）。
//
// 外壳保持不动：从播放栏左侧的曲目信息点开，盖住侧栏/内容/播放栏，
// 只留一条可拖动、带窗口按钮的顶栏。视觉上走「封面氛围 + 大字歌词 +
// 浮动播放胶囊」；歌词时间沿用 lyrics.go 的 KRC 逐词片段，不新增协议依赖。
//
// 这是方向试点，不追求一次做满：逐字动画、shader 背景、主题预设都留给
// 后续阶段；本文件先把「Folia 的构图」落到 MyGo 原生 UI 上。

import (
	"math"
	"runtime"
	"strings"
	"time"

	"github.com/egoist/mygo/ui"
)

const (
	stageMaxLineSize = 54
	stageMinLineSize = 28
)

// openStage 打开全屏播放页；没有在播曲目时只给提示，不进入空舞台。
func (s *Shell) openStage() {
	if !s.hasPlaying {
		s.notice = "先播放一首歌，再打开播放页"
		s.refresh()
		return
	}
	if s.stageOpen {
		return
	}
	s.stageOpen = true
	s.stageOpenedAt = time.Now()
	// 舞台是全屏的：队列/歌词抽屉留着只会挡住回来后的外壳。
	s.queueOpen = false
	s.lyricsOpen = false
	s.ensureLyrics()
	s.refresh()
}

// closeStage 回到外壳。播放状态不动，歌词继续缓存。
func (s *Shell) closeStage() {
	if !s.stageOpen {
		return
	}
	s.stageOpen = false
	s.seeking = false
	s.refresh()
}

// stageView 画整窗舞台。每帧从 s 的现有状态重建，不引入新的播放器接口。
func (s *Shell) stageView(c *ui.Context) {
	w, h := c.Size()
	var pos, dur time.Duration
	playing := false
	if s.player != nil {
		pos = s.player.Position()
		dur = s.player.Duration()
		playing = s.player.Playing()
	}

	accent := s.stageAccent()
	c.SetTheme(stageTheme(accent))
	ink := ui.RGBA(255, 255, 255, 1)
	muted := ui.RGBA(255, 255, 255, 0.55)
	faint := ui.RGBA(255, 255, 255, 0.27)
	lines := s.stageDocLines()
	idx := lyricLineIndexAt(lines, pos)

	ui.Box(c).Fill().Background(ui.Hex("#0a0a0c")).Children(func() {
		// 封面放大成背景。缩略图只有 256px，放大后本来就柔，不再加模糊，
		// 少一次离屏渲染。没解密到封面时先请求，下一帧自然出现。
		if bm := s.covers.get(s.nowPlaying.CoverURL); bm != nil {
			ui.Image(c, bm).Absolute().Left(-w * 0.12).Top(-h * 0.12).
				Width(w * 1.24).Height(h * 1.24).Fit(ui.Cover).Opacity(0.20).Blur(6).PassThrough()
		} else if s.nowPlaying.CoverURL != "" {
			s.covers.request(s.nowPlaying.CoverURL)
		}

		// 上下压暗：顶部让窗口按钮读得清，底部让播放胶囊浮起来。
		ui.Box(c).Absolute().Left(0).Top(0).Right(0).Bottom(0).
			LinearGradient(ui.LinearGradient{Angle: 180, Stops: []ui.GradientStop{
				{Color: ui.RGBA(10, 10, 12, 0.55), At: 0},
				{Color: ui.RGBA(10, 10, 12, 0.12), At: 0.45},
				{Color: ui.RGBA(10, 10, 12, 0.78), At: 1},
			}}).PassThrough()

		// 两团跟着播放进度缓慢漂移的封面色光晕（暂停即停，不空转）。
		drift := float64(pos.Seconds())
		ui.Box(c).Absolute().
			Left(float32(w*0.62 + float32(math.Sin(drift*0.07))*60)).
			Top(float32(h*0.04 + float32(math.Cos(drift*0.05))*40)).
			Width(360).Height(360).Radius(180).
			Background(accent.Alpha(0.10)).Blur(80).PassThrough()
		ui.Box(c).Absolute().
			Left(float32(w*0.06 + float32(math.Cos(drift*0.04))*40)).
			Top(float32(h*0.60 + float32(math.Sin(drift*0.06))*30)).
			Width(300).Height(300).Radius(150).
			Background(accent.Alpha(0.07)).Blur(70).PassThrough()

		// 内容层放在所有绝对定位的背景层之后，保证压在它们上面。
		ui.Column(c).Absolute().Left(0).Top(0).Right(0).Bottom(0).Children(func() {
			s.stageTopBar(c)
			ui.Column(c).Fill().Grow(1).Padding(24, 40, 24, 40).Children(func() {
				s.stageMeta(c, ink, muted)
				ui.Column(c).FillWidth().Grow(1).Justify(ui.Center).AlignItems(ui.Center).Gap(10).Children(func() {
					s.stageLyrics(c, lines, idx, pos, accent, ink, muted, faint)
				})
				ui.Row(c).FillWidth().Justify(ui.Center).Children(func() {
					s.stageControls(c, pos, dur, accent, ink, muted)
				})
			})
		})
	})

	// 只在逐词/入场动画需要时跑满帧；其余时候 10fps 更新光晕与进度，
	// 避免整窗 60fps 常驻烧一个核（Cloudy 的 stageNextFrame 同样取舍）。
	s.stageNextFrame(c, lines, idx, pos, playing)
}

// stageNextFrame 决定下一帧什么时候来：正在唱的词、行入场、下一行快到了
// 就立刻；否则按 100ms 的慢拍走。
func (s *Shell) stageNextFrame(c *ui.Context, lines []LyricLine, idx int, pos time.Duration, playing bool) {
	if !playing {
		c.After(200 * time.Millisecond)
		return
	}
	if idx < 0 || idx >= len(lines) {
		c.After(100 * time.Millisecond)
		return
	}
	line := lines[idx]
	if since := pos - line.At; since >= 0 && since < 350*time.Millisecond {
		c.After(16 * time.Millisecond)
		return
	}
	for _, word := range line.Words {
		start := word.At - 80*time.Millisecond
		end := word.At + max(word.Duration, 120*time.Millisecond) + 150*time.Millisecond
		if pos >= start && pos < end {
			// 30fps 足够让逐词的色阶看起来连续，比满帧省一半 CPU。
			c.After(33 * time.Millisecond)
			return
		}
	}
	if idx+1 < len(lines) {
		if wait := lines[idx+1].At - pos; wait > 0 && wait <= 200*time.Millisecond {
			c.After(wait)
			return
		}
	}
	c.After(100 * time.Millisecond)
}

// stageTopBar 是舞台自己的标题栏：左边收起，中间极简状态，右边窗口按钮。
// 整条 Row 是拖动区，按钮按命中链优先接管。
func (s *Shell) stageTopBar(c *ui.Context) {
	const ink = float32(0.60)
	ui.Row(c).FillWidth().Height(titleBarHeight).Padding(0, 12).Gap(2).DragWindow().Children(func() {
		if stageIconButton(c, iconChevronDown, "收起播放页", "收起播放页（Esc）", 32).Clicked() {
			s.closeStage()
		}
		ui.Text(c, "正在播放").FontSize(10).LetterSpacing(2).
			TextColor(ui.RGBA(255, 255, 255, ink)).DragWindow()
		ui.Spacer(c).Grow(1)

		if stageIconButton(c, iconMinimize, "最小化", "最小化到任务栏", 32).Clicked() {
			s.minimizeWindow()
		}
		maxIcon, maxLabel := iconMaximize, "最大化"
		if s.winMaximized {
			maxIcon, maxLabel = iconRestore, "还原"
		}
		maxBtn := stageIconButton(c, maxIcon, maxLabel, maxLabel+"窗口", 32).MaximizeButton()
		if maxBtn.Clicked() {
			s.toggleMaximizeWindow()
		}
		if stageIconButton(c, iconClose, "关闭窗口", "关闭窗口（可在设置里改为关闭到托盘）", 32).Clicked() {
			s.closeWindow()
		}
	})
}

// stageMeta 是左上角的曲目身份：小封面 + 曲名/歌手，与 Folia 的极小信息条对应。
func (s *Shell) stageMeta(c *ui.Context, ink, muted ui.Color) {
	ui.Row(c).FillWidth().Gap(12).AlignItems(ui.Center).Children(func() {
		s.coverElem(c, s.nowPlaying.CoverURL, 48, 48, CoverMedia)
		ui.Column(c).Grow(1).Gap(2).Children(func() {
			title := "未在播放"
			artist := ""
			if s.hasPlaying {
				title = songTitle(s.nowPlaying)
				artist = artistsOf(s.nowPlaying)
			}
			if s.playErr != "" {
				artist = s.playErr
			}
			ui.Text(c, title).FontSize(15).Bold().MaxLines(1).TextColor(ink)
			if artist != "" {
				ui.Text(c, artist).FontSize(12).MaxLines(1).TextColor(muted)
			}
		})
	})
}

// stageLyrics 是舞台中心：上行/当前行/下一行。当前行按 KRC 逐词点亮；
// 没有逐词数据时退化为整行高亮（与歌词面板/桌面歌词一致）。
func (s *Shell) stageLyrics(c *ui.Context, lines []LyricLine, idx int, pos time.Duration, accent, ink, muted, faint ui.Color) {
	w, _ := c.Size()
	if !s.hasPlaying {
		stageCenter(c, "未在播放", "在搜索或歌单里点一首歌", ink, muted)
		return
	}
	switch s.lyricsState {
	case stateLoading:
		stageCenter(c, "歌词加载中…", "", ink, muted)
		return
	case stateError, stateUnavailable:
		stageCenter(c, songTitle(s.nowPlaying), s.lyricsErr, ink, muted)
		return
	case stateEmpty:
		stageCenter(c, songTitle(s.nowPlaying), "这首歌没有歌词，跟着音乐就好", ink, muted)
		return
	}
	if len(lines) == 0 {
		stageCenter(c, songTitle(s.nowPlaying), "没有可显示的歌词", ink, muted)
		return
	}
	if idx < 0 {
		return
	}
	bw := float32(clampF(float64(w)*0.78, 420, 900))

	if idx > 0 {
		ui.Text(c, s.convertText(lines[idx-1].Text)).Width(bw).
			Font(stageFontFamily()).FontSize(18).TextAlign(ui.Center).
			MaxLines(1).TextColor(faint)
	}

	op, dy := stageLineAppear(pos, lines[idx].At)
	ui.RichText(c, s.stageSpans(lines[idx], pos, accent)...).
		Width(bw).Font(stageFontFamily()).FontSize(stageLineSize(w)).FontWeight(500).
		TextAlign(ui.Center).MaxLines(2).TextColor(ink).
		TextShadow(0, 0, 20, accent.Alpha(0.25)).
		Opacity(op).Translate(0, dy)

	if idx+1 < len(lines) {
		ui.Text(c, s.convertText(lines[idx+1].Text)).Width(bw).
			Font(stageFontFamily()).FontSize(22).TextAlign(ui.Center).
			MaxLines(1).TextColor(ui.RGBA(255, 255, 255, 0.38))
	}
}

// stageDocLines 去掉 KRC 开头常见的制作信息行（曲名 - 歌手、词/曲/编曲…），
// 舞台只显示真正的歌词。其它歌词视图仍用原始文档，不受影响。
func (s *Shell) stageDocLines() []LyricLine {
	if s.lyricDoc == nil {
		return nil
	}
	lines := s.lyricDoc.Lines
	drop := 0
	for drop < len(lines) && drop < 20 && stageMetaLine(lines[drop].Text, songTitle(s.nowPlaying), artistsOf(s.nowPlaying)) {
		drop++
	}
	if drop >= len(lines) {
		return nil
	}
	return lines[drop:]
}

// stageMetaLine 是「这一行像不像制作信息」的保守判断：只认开头的中文
// 制作前缀、以及「曲名 - 歌手」这一种格式，避免误伤正文。
func stageMetaLine(text, title, artist string) bool {
	t := strings.TrimSpace(text)
	if t == "" {
		return true
	}
	prefixes := []string{
		"作词", "作曲", "编曲", "制作人", "监制", "出品", "发行",
		"录音", "混音", "母带", "吉他", "贝斯", "鼓", "和声", "弦乐",
		"统筹", "策划", "封面", "设计", "词：", "词:", "曲：", "曲:",
		"OP：", "OP:", "SP：", "SP:", "未经许可", "版权",
	}
	for _, p := range prefixes {
		if strings.HasPrefix(t, p) {
			return true
		}
	}
	norm := func(v string) string {
		return strings.ToLower(strings.ReplaceAll(strings.TrimSpace(v), " ", ""))
	}
	nt, na := norm(title), norm(artist)
	line := norm(t)
	if nt != "" && line == nt {
		return true
	}
	if strings.Contains(line, "-") && nt != "" && strings.Contains(line, nt) &&
		(na == "" || strings.Contains(line, na)) {
		return true
	}
	return false
}

// stageCenter 是空态/加载态的大字中心：标题一行、说明一行。
func stageCenter(c *ui.Context, title, sub string, ink, muted ui.Color) {
	ui.Column(c).Gap(8).AlignItems(ui.Center).Children(func() {
		ui.Text(c, title).Font(stageFontFamily()).FontSize(38).MaxLines(2).
			TextAlign(ui.Center).TextColor(ink)
		if sub != "" {
			ui.Text(c, sub).FontSize(13).MaxLines(2).
				TextAlign(ui.Center).TextColor(muted)
		}
	})
}

// stageSpans 把当前行拆成逐词 Span：未唱的是半透明白，唱到的由封面色
// 过渡到实白。纯 LRC 没有片段时整行一次性点亮。
func (s *Shell) stageSpans(line LyricLine, pos time.Duration, accent ui.Color) []ui.Span {
	unsung := ui.RGBA(255, 255, 255, 0.55)
	sung := ui.RGBA(255, 255, 255, 0.98).Mix(accent, 0.10)

	if len(line.Words) == 0 {
		col := unsung
		if pos >= line.At {
			col = sung
		}
		return []ui.Span{{Text: s.convertText(line.Text), Color: col}}
	}

	spans := make([]ui.Span, 0, len(line.Words))
	for _, word := range line.Words {
		if word.Text == "" {
			continue
		}
		light := stageWordLight(word.At, word.Duration, pos)
		col := unsung.Mix(sung, light)
		if light > 0 && light < 1 {
			// 正在唱的那个词先染封面色，唱完再落到实白，像 Folia 的光。
			col = col.Mix(accent, 0.55)
		}
		spans = append(spans, ui.Span{Text: s.convertText(word.Text), Color: col})
	}
	if len(spans) == 0 {
		return []ui.Span{{Text: s.convertText(line.Text), Color: sung}}
	}
	return spans
}

// stageControls 是底部浮动胶囊：上一首 / 播放暂停 / 下一首 + 曲名与进度。
func (s *Shell) stageControls(c *ui.Context, pos, dur time.Duration, accent, ink, muted ui.Color) {
	w, _ := c.Size()
	pillW := float32(clampF(float64(w)*0.64, 460, 660))
	playing := s.player != nil && s.player.Playing()

	ui.Row(c).Width(pillW).Height(64).Padding(8, 16).Gap(10).Radius(32).
		Background(ui.RGBA(0, 0, 0, 0.34)).
		Border(1, ui.RGBA(255, 255, 255, 0.08)).
		Shadow(0, 16, 40, -8, ui.RGBA(0, 0, 0, 0.55)).Children(func() {
		if stageIconButton(c, iconPrev, "上一首", "上一首", 34).Clicked() {
			s.prevSong()
		}

		playIcon, playLabel := iconPlay, "播放"
		if playing {
			playIcon, playLabel = iconPause, "暂停"
		}
		play := ui.ButtonBase(c).Width(44).Height(44).Radius(22).Padding(0).
			Background(accent).Label(playLabel).Tooltip(playLabel)
		if play.Hovered() {
			play = play.Background(accent.Mix(ui.RGBA(255, 255, 255, 1), 0.14))
		}
		play = play.Children(func() {
			ui.Icon(c, playIcon).Size(20, 20).TextColor(ui.RGBA(10, 10, 12, 0.92))
		})
		if play.Clicked() {
			s.togglePlay()
		}

		if stageIconButton(c, iconNext, "下一首", "下一首", 34).Clicked() {
			s.nextSong()
		}

		ui.Column(c).Grow(1).Gap(3).Justify(ui.Center).Children(func() {
			title := "未在播放"
			if s.hasPlaying {
				title = songTitle(s.nowPlaying)
			}
			ui.Text(c, title).FontSize(12).MaxLines(1).TextColor(ink)

			ui.Row(c).FillWidth().AlignItems(ui.Center).Gap(8).Children(func() {
				hi := dur.Seconds()
				if hi <= 0 {
					hi = 1
				}
				if !s.seeking {
					s.seekValue = clampF(float64(pos.Seconds()), 0, hi)
				}
				shown := pos
				if s.seeking {
					shown = time.Duration(s.seekValue * float64(time.Second))
				}
				ui.Text(c, formatClock(shown)).Width(38).FontSize(10).TextColor(muted)
				// 自绘细线进度：MyGo 的 Slider 在 Linux 上走系统蓝，和
				// 封面主色不搭；这里用 SliderBase（无外观）叠自己的轨道/圆点。
				frac := float32(clampF(s.seekValue/hi, 0, 1))
				ui.Box(c).Grow(1).MaxWidth(300).Height(20).Children(func() {
					ui.Box(c).Absolute().Left(0).Right(0).Top(9).Height(2).Radius(1).
						Background(ui.RGBA(255, 255, 255, 0.18)).PassThrough()
					ui.Box(c).Absolute().Left(0).Top(9).Height(2).Radius(1).
						WidthPercent(frac * 100).Background(accent).PassThrough()
					ui.Box(c).Absolute().Top(5).StartPercent(frac * 100).MarginStart(-5).
						Width(10).Height(10).Radius(5).
						Background(ui.RGBA(255, 255, 255, 0.96)).PassThrough()
					seek := ui.SliderBase(c, &s.seekValue, 0, hi).Fill().Label("播放进度")
					if seek.Dragging() || seek.Changed() {
						s.seeking = true
					}
					if s.seeking && !seek.Dragging() {
						if s.player != nil && dur > 0 {
							s.player.Seek(time.Duration(s.seekValue * float64(time.Second)))
						}
						s.seeking = false
					}
				})
				ui.Text(c, formatClock(dur)).Width(38).FontSize(10).TextColor(muted)
			})
		})
	})
}

// stageIconButton 是舞台上的无底色图标按钮：hover 才浮出淡白圆角。
func stageIconButton(c *ui.Context, icon *ui.SVG, label, tip string, size float32) ui.Element {
	b := ui.ButtonBase(c).Width(size).Height(size).Padding(0).Radius(size / 2).Label(label)
	if tip != "" {
		b = b.Tooltip(tip)
	}
	if b.Hovered() {
		b = b.Background(ui.RGBA(255, 255, 255, 0.14))
	}
	col := ui.RGBA(255, 255, 255, 0.62)
	if b.Hovered() {
		col = ui.RGBA(255, 255, 255, 0.96)
	}
	return b.Children(func() {
		ui.Icon(c, icon).Size(size*0.52, size*0.52).TextColor(col)
	})
}

// stageTheme 是舞台专用主题：把 accent 换成当前封面的主色，让播放键、
// 进度条和焦点环跟着封面走。只在本帧的舞台视图里挂上。
func stageTheme(accent ui.Color) *ui.Theme {
	th := *appTheme()
	th.Accent = accent
	th.AccentHover = accent.Mix(ui.RGBA(255, 255, 255, 1), 0.16)
	th.AccentPressed = accent.Mix(ui.RGBA(0, 0, 0, 1), 0.16)
	th.AccentText = ui.RGBA(10, 10, 12, 1)
	th.Selection = accent.Alpha(0.35)
	th.Focus = accent.Alpha(0.6)
	return &th
}

// stageAccent 返回舞台主色：优先当前封面主色；太暗就提亮到按钮可读；
// 没有可用主色时用 Folia 预览里的暖金做固定的舞台色。
func (s *Shell) stageAccent() ui.Color {
	if s.covers != nil {
		if c, ok := s.covers.accent(s.nowPlaying.CoverURL); ok {
			if stageLuminance(c) < 0.42 {
				c = c.Mix(ui.RGBA(255, 255, 255, 1), 0.45)
			}
			return c
		}
	}
	if s.atmoOn {
		return s.atmoColor.Mix(ui.RGBA(255, 255, 255, 1), 0.30)
	}
	return ui.Hex("#d9b977")
}

func stageLuminance(c ui.Color) float32 {
	return (0.2126*float32(c.R) + 0.7152*float32(c.G) + 0.0722*float32(c.B)) / 255
}

// stageFontFamily 是舞台大字的首选字体。CJK 衬线是 Folia 观感的关键；
// 缺失时 MyGo 会回落到系统字体，先保证跨平台能显示。
func stageFontFamily() string {
	switch runtime.GOOS {
	case "windows":
		return "SimSun"
	case "darwin":
		return "Songti SC"
	default:
		return "Noto Serif CJK SC"
	}
}

// stageLineSize 是当前行字号：随窗口宽度增长，窄窗也不会压到控制区。
func stageLineSize(w float32) float32 {
	return float32(clampF(float64(w)*0.047, stageMinLineSize, stageMaxLineSize))
}

// stageWordLight 返回一个逐词片段在 pos 时的点亮程度（0 未唱 → 1 唱完）。
func stageWordLight(at, dur, pos time.Duration) float32 {
	if pos < at {
		return 0
	}
	if dur <= 0 || pos >= at+dur {
		return 1
	}
	return float32(pos-at) / float32(dur)
}

// stageLineAppear 返回当前行入场时的不透明度与上移距离：行首 300ms 内
// 从半透明、下移 12px 落到实心原位。
func stageLineAppear(pos, at time.Duration) (opacity, translate float32) {
	since := pos - at
	if since < 0 {
		since = 0
	}
	p := float32(clampF(float64(since)/float64(300*time.Millisecond), 0, 1))
	return 0.75 + 0.25*p, (1 - p) * 8
}
