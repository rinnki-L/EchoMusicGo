package ui

// KTV 播放页皮肤：整页 KTV 背景（动态静音视频，缺失时回退静态封面渐层）+
// 居中的卡拉 OK 描边歌词（已唱 KTV 蓝、未唱白）。按 Cloudy 平面风格实现，
// 不做上游 QML 的逐字 word-fade 与字体描边（用配色 + 字号区分）。

import (
	"time"

	"github.com/egoist/mygo/ui"
)

// ktvSung 是 KTV 皮肤已唱字色（对齐上游 LyricColors.qml ktvPlayed 的 #345bff，
// 略提亮以便在深色视频上可读）。
var ktvSung = ui.Hex("#4a72ff")

// npKtvPane 画 KTV 皮肤。
func (s *Shell) npKtvPane(c *ui.Context, pos time.Duration, accent ui.Color, w, h float32, white ui.Color) {
	s.ensureLyrics()
	s.npKtvBackgroundVideo()
	ui.Box(c).Fill().Clip().Children(func() {
		// 背景：视频优先，否则静态渐层（资源回退）。
		if p := s.npVideoPlayer(&s.npKtvVideo); p != nil {
			npVideoClip(c, p, 0)
			ui.Box(c).Fill().PassThrough().Draw(func(pt *ui.Painter, r ui.Rect) {
				pt.FillGradient(r, ui.LinearGradient{Angle: 180, Stops: []ui.GradientStop{
					{Color: ui.RGBA(0, 0, 0, 0.28), At: 0},
					{Color: ui.RGBA(0, 0, 0, 0.58), At: 1},
				}}, 0)
			})
		} else {
			top, foot := npFallbackGradient(accent)
			ui.Box(c).Fill().PassThrough().Draw(func(pt *ui.Painter, r ui.Rect) {
				pt.FillGradient(r, ui.LinearGradient{Angle: 160, Stops: []ui.GradientStop{
					{Color: top, At: 0}, {Color: foot, At: 1},
				}}, 0)
			})
		}
		// 顶部歌名。
		song := s.nowPlaying
		ui.Column(c).Absolute().Left(0).Right(0).Top(28).Gap(2).Center().PassThrough().Children(func() {
			ui.Text(c, songTitle(song)).FontSize(15).FontWeight(700).TextColor(white.Alpha(0.85)).SingleLine()
			if artists := joinArtists(song.Artists); artists != "" {
				ui.Text(c, artists).FontSize(12).TextColor(white.Alpha(0.55)).SingleLine()
			}
		})
		// 歌词主体（留出顶部歌名与底部控件）。
		ui.Box(c).Absolute().Left(0).Right(0).Top(72).Bottom(120).Children(func() {
			s.ktvLyrics(c, pos, white)
		})
		// 底部进度 + 控件。
		ui.Column(c).Absolute().Left(0).Right(0).Bottom(0).Padding(0, 96, 16, 96).Gap(6).
			PassThrough().Children(func() {
			s.npScrub(c, pos, accent, white)
			s.npTransport(c, white)
		})
	})
}

// ktvLyrics 画居中的 KTV 歌词：当前行大号、已唱 KTV 蓝、未唱白；上下文行变淡。
func (s *Shell) ktvLyrics(c *ui.Context, pos time.Duration, white ui.Color) {
	if s.lyricDoc == nil || len(s.lyricDoc.Lines) == 0 {
		ui.Column(c).Fill().Center().Children(func() {
			ui.Text(c, "暂无歌词").FontSize(BodySize).TextColor(white.Alpha(0.45))
		})
		return
	}
	lines := s.lyricDoc.Lines
	cur := s.lyricIndexAt(pos)
	from := max(0, cur-1)
	if cur < 0 {
		from = 0
	}
	to := min(len(lines), from+5)
	if cur >= 0 {
		to = min(len(lines), cur+4)
	}
	ui.Column(c).Fill().Justify(ui.Center).AlignItems(ui.Center).Gap(16).Padding(0, 80).Children(func() {
		for i := from; i < to; i++ {
			i := i
			line := lines[i]
			on := i == cur
			size := float32(22)
			weight := 600
			if on {
				size, weight = 34, 800
			}
			b := ui.ButtonBase(c).Padding(6, 10).Radius(10).Label(line.Text)
			if b.Hovered() && !on {
				b = b.Background(white.Alpha(0.06))
			}
			b.Children(func() {
				if on {
					sung, _ := lyricLineSpans(line, pos)
					sungCount := len([]rune(sung))
					runes := []rune(line.Text)
					spans := make([]ui.Span, 0, len(runes))
					for j, r := range runes {
						col := white
						if j < sungCount {
							col = ktvSung
						}
						spans = append(spans, ui.Span{Text: string(r), Color: col, Weight: 800})
					}
					ui.RichText(c, spans...).FontSize(size).FontWeight(weight).Wrap()
					return
				}
				ui.Text(c, line.Text).FontSize(size).FontWeight(weight).TextColor(white.Alpha(0.42)).Wrap()
			})
			if b.Clicked() && s.player != nil {
				s.player.Seek(line.At)
			}
		}
	})
	// 下一句到来时重建（跟随高亮）。
	if s.npPlaying() && cur >= 0 && cur+1 < len(lines) {
		if wait := lines[cur+1].At - pos; wait > 0 {
			c.After(min(wait+20*time.Millisecond, 250*time.Millisecond))
		}
	}
}
