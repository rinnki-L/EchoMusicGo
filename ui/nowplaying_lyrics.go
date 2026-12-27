package ui

import (
	"strconv"
	"time"

	"github.com/egoist/mygo/ui"
)

// npLyricFollowHold 是用户手动滚动歌词后，自动跟随暂停的时长。
const npLyricFollowHold = 5 * time.Second

// npLyricsPane：左列大封面/标题/计数/更多/进度/控件/音量，右列逐字歌词。
func (s *Shell) npLyricsPane(c *ui.Context, pos time.Duration, accent ui.Color, w, h float32, white ui.Color) {
	if s.npSkinPane(c, pos, accent, w, h, white) {
		return
	}
	s.ensureLyrics()
	song := s.nowPlaying
	side := min(npSideMax(w), w*0.32)
	if side < 240 {
		side = min(240, w*0.4)
	}
	padX := max(float32(40), w*0.05)
	ui.Row(c).FillWidth().FillHeight().Padding(0, padX, 24, padX).Gap(max(float32(40), w*0.04)).
		AlignItems(ui.Stretch).Children(func() {
		// 左列。
		ui.Column(c).Width(side).Justify(ui.Center).Gap(14).Children(func() {
			cover := min(side, h*0.42)
			s.coverElem(c, song.CoverURL, cover, cover, CoverCard)
			ui.Text(c, songTitle(song)).FontSize(22).FontWeight(700).SingleLine().MaxLines(2).Wrap()
			ui.Text(c, joinArtists(song.Artists)).FontSize(14).TextColor(white.Alpha(0.62)).SingleLine()
			// 计数与操作：收藏数并进红心按钮，同一条文字同一字重。
			ui.Row(c).Gap(14).AlignItems(ui.Center).Children(func() {
				favCount := ""
				if s.npFavKnown {
					favCount = countLabel(s.npFavCount)
				}
				// 红心的矢量路径左侧留白，视觉上比正文缩进一点；往左挪 3DIP 对齐。
				s.npHeart(c, white, favCount).MarginLeft(-3)
				if ui.ButtonBase(c).Padding(0).Label("评论").Children(func() {
					ui.Text(c, "评论 "+countLabel(s.npCommentCnt)).FontSize(12).
						FontWeight(500).TextColor(white.Alpha(0.72))
				}).Clicked() {
					s.openNpComments()
				}
				if s.accompanimentAvailable() {
					s.accompanimentToggle(c, white, true)
				}
				if iconButtonColor(c, iconMore, "更多", "更多", white.Alpha(0.7)).Clicked() {
					s.openSongInfo(song)
				}
			})
			if !s.npCalm {
				s.npScrub(c, pos, accent, white)
				s.npTransport(c, white)
				s.npVolume(c, white)
			}
		})
		// 右列逐字歌词。
		ui.Column(c).Grow(1).Basis(0).Children(func() {
			s.npLyricColumn(c, pos, accent, h, white)
		})
	})
}

// npHeart 画红心按钮；count 非空时把收藏数并进同一条标签，避免旁边再放
// 一份「收藏 N」——同一条文字保持同字号、同字重，也避免 ♡/♥ 字形掉字体。
func (s *Shell) npHeart(c *ui.Context, white ui.Color, count string) ui.Element {
	label := "收藏"
	icon := iconHeart
	col := white.Alpha(0.72)
	if s.npLiked {
		label = "已收藏"
		icon = iconHeartFilled
		col = ui.Hex("#ff5b6e")
	}
	if s.npFavBusy {
		label = "收藏中…"
	}
	if count != "" {
		label += " " + count
	}
	b := ui.ButtonBase(c).Padding(0, 4).Radius(8).Label("收藏").Children(func() {
		ui.Icon(c, icon).Size(14, 14).TextColor(col)
		s.rollCount(c, label, 12, 500, col)
	})
	if b.Hovered() {
		b = b.Background(white.Alpha(0.08))
	}
	if b.Clicked() {
		s.npToggleFavorite()
	}
	return b
}

// npScrub 画进度条（拖动只跟手，松手才 seek）。
func (s *Shell) npScrub(c *ui.Context, pos time.Duration, accent, white ui.Color) {
	dur := s.playerDuration()
	ui.Row(c).FillWidth().Gap(8).AlignItems(ui.Center).Children(func() {
		ui.Text(c, formatClock(s.scrubShown(pos))).FontSize(11).TextColor(white.Alpha(0.6))
		s.scrubBar(c, pos, dur).Grow(1)
		ui.Text(c, formatClock(dur)).FontSize(11).TextColor(white.Alpha(0.6))
	})
}

// npTransport 画播放控件。
func (s *Shell) npTransport(c *ui.Context, white ui.Color) {
	ui.Row(c).FillWidth().Justify(ui.Center).AlignItems(ui.Center).Gap(18).Children(func() {
		if iconButtonColor(c, playModeIcon(s.currentPlayMode()), playModeLabel(s.currentPlayMode()), "切换播放模式", white).Clicked() {
			s.cyclePlayMode()
		}
		if iconButtonColor(c, iconPrev, "上一首", "上一首", white).Clicked() {
			s.prevSong()
		}
		if accentPlayButton(c, s.npPlaying(), 52, s.lang()).Clicked() {
			s.togglePlay()
		}
		if iconButtonColor(c, iconNext, "下一首", "下一首", white).Clicked() {
			s.nextSong()
		}
		if s.deps.PersonalFMGarbage != nil && s.page == pagePersonalFM {
			if iconButtonColor(c, iconClose, "不喜欢", "不喜欢（私人 FM）", white.Alpha(0.7)).Clicked() {
				s.npDislike()
			}
		}
	})
}

// npVolume 画音量。
func (s *Shell) npVolume(c *ui.Context, white ui.Color) {
	ui.Row(c).FillWidth().Justify(ui.Center).Gap(8).AlignItems(ui.Center).Children(func() {
		ui.Icon(c, iconVolume).Size(14, 14).TextColor(white.Alpha(0.7))
		vol := ui.Slider(c, &s.volume, 0, volumeMax).MaxWidth(140)
		if vol.Changed() {
			s.volume = clampUnit(s.volume)
			if s.player != nil {
				s.player.SetVolume(s.volume)
			}
			s.volumeDirty = true
		}
		if s.volumeDirty && !vol.Dragging() {
			s.saveVolume()
		}
	})
}

// npLyricColumn 是右列滚动逐字歌词。
func (s *Shell) npLyricColumn(c *ui.Context, pos time.Duration, accent ui.Color, h float32, white ui.Color) {
	if s.lyricDoc == nil || len(s.lyricDoc.Lines) == 0 {
		ui.Column(c).Grow(1).Center().Children(func() {
			ui.Text(c, "暂无歌词").FontSize(BodySize).TextColor(white.Alpha(0.45))
		})
		return
	}
	cur := s.lyricIndexAt(pos)
	now := c.Now()
	focus := lyricFocusStates[s]
	focusChanged := false
	if focus == nil || focus.index != cur || focus.song != s.nowPlaying.ID {
		focus = &lyricFocusState{song: s.nowPlaying.ID, index: cur, start: now}
		lyricFocusStates[s] = focus
		focusChanged = true
	}
	if cur != s.npLyricAt {
		s.npLyricAt = cur
	}
	focusElapsed := now.Sub(focus.start)
	if focusElapsed < 0 {
		focusElapsed = 0
	}
	// 用户自己动了滚动（滚轮、拖动滚动条、键盘）：Y 与上一帧我们放的位置不同，
	// 就先别抢——这正是旧实现「强制拖回当前行」的原因。
	if npAbs32(s.npLyricScroll.Y-s.npLyricSeen) > 0.5 {
		s.npLyricHold = now.Add(npLyricFollowHold)
	}
	scroll := ui.Scroll(c).Grow(1).TrackScroll(&s.npLyricScroll).Padding(h*0.3, 8, h*0.3, 8)
	var active ui.Element
	haveActive := false
	scroll.Children(func() {
		ui.Column(c).Gap(10).Children(func() {
			for i := range s.lyricDoc.Lines {
				i := i
				line := s.lyricDoc.Lines[i]
				on := i == cur
				size := float32(24)
				weight := 700
				if on {
					size, weight = 30, 800
				}
				b := ui.ButtonBase(c.Key("lyric-line-"+strconv.Itoa(i))).
					Padding(8, 12).Radius(12).AlignItems(ui.Start).Label(line.Text)
				// 当前行从 0.94 弹到 1；非当前行按距离变淡、加模糊（300ms）。
				focusTo := float32(0)
				if on {
					focusTo = 1
				}
				fk := b.AnimateTo("focus", focusTo, ui.Animation{Spring: ui.SpringOptions{
					Duration: 600 * time.Millisecond, Bounce: 0.1,
				}})
				if on && focusChanged {
					b.Jump("focus", 0)
					fk = b.AnimateTo("focus", 1, ui.Animation{Spring: ui.SpringOptions{
						Duration: 600 * time.Millisecond, Bounce: 0.1,
					}})
				}
				if on && fk < 1 {
					scale := 0.94 + 0.06*min(fk, 1)
					b = b.Scale(scale, scale)
				}
				dimTo, blurTo := float32(0.28), float32(0)
				if on {
					dimTo = 1
				} else if cur >= 0 {
					d := i - cur
					if d < 0 {
						d = -d
					}
					dimTo = lyricDimAt(d)
					blurTo = min(float32(d)*0.5, 1.8)
				}
				dim := b.AnimateTo("dim", dimTo, ui.Animation{Duration: 300 * time.Millisecond, Ease: ui.EaseOut})
				blur := b.AnimateTo("blur", blurTo, ui.Animation{Duration: 300 * time.Millisecond, Ease: ui.EaseOut})
				b = b.Opacity(dim)
				if blur > 0.02 {
					b = b.Blur(blur)
				}
				var spans []ui.Span
				if on {
					spans = lyricFocusSpans(line, pos, white, accent, focusElapsed, s.lyricSkin)
					if n := len([]rune(line.Text)); n > 0 &&
						focusElapsed < time.Duration(n)*lyricFocusStep {
						c.After(lyricFocusStep)
					}
				}
				if b.Hovered() && !on {
					b = b.Background(white.Alpha(0.06))
				}
				b.Children(func() {
					if len(spans) > 0 {
						ui.RichText(c, spans...).FontSize(size).FontWeight(weight).Wrap()
					} else {
						ui.Text(c, line.Text).FontSize(size).FontWeight(weight).
							TextColor(white).Wrap()
					}
					// 当前行有译文/音译时，在当前行下方以次要色补一行。
					if on {
						if line.Translation != "" {
							ui.Text(c, line.Translation).FontSize(max(14, size*0.5)).
								FontWeight(500).TextColor(white.Alpha(0.62)).Wrap()
						}
						if line.Romanization != "" {
							ui.Text(c, line.Romanization).FontSize(max(14, size*0.5)).
								FontWeight(500).TextColor(white.Alpha(0.55)).Wrap()
						}
					}
				})
				if b.Clicked() && s.player != nil {
					s.player.Seek(line.At)
					// 点了某句就意味着接受跟随，回到这句。
					s.npLyricHold = time.Time{}
				}
				if on {
					active = b
					haveActive = true
				}
			}
		})
	})
	// 跟随播放：把当前行缓动到视口约三分之一处（云母歌词的自动下滑）。
	// 用户刚自己滚动过就跳过，等他停手一段时间再接管。
	if haveActive && !now.Before(s.npLyricHold) {
		box := scroll.LayoutBounds()
		lb := active.LayoutBounds()
		if box.H > 0 && lb.H > 0 {
			target := lb.Y - box.Y + s.npLyricScroll.Y - box.H*0.32
			target = max(0, target)
			if s.npLyricScroll.MaxY > 0 {
				target = min(target, s.npLyricScroll.MaxY)
			}
			if diff := target - s.npLyricScroll.Y; npAbs32(diff) > 0.5 {
				s.npLyricScroll.Y += diff * 0.28
				c.After(16 * time.Millisecond)
			} else {
				s.npLyricScroll.Y = target
			}
		}
	}
	// 下一行到来时重建（高亮/滚动）。
	if s.npPlaying() && cur >= 0 && cur+1 < len(s.lyricDoc.Lines) {
		if wait := s.lyricDoc.Lines[cur+1].At - pos; wait > 0 {
			c.After(min(wait+20*time.Millisecond, 250*time.Millisecond))
		}
	}
	// 记下这一帧我们把滚动放到的位置，供下一帧判断 Y 的变化是不是用户动的手。
	s.npLyricSeen = s.npLyricScroll.Y
}

// lyricFocusStep 是当前行逐字点亮的步进。
const lyricFocusStep = 40 * time.Millisecond

// lyricFocusState 记住当前行为哪一句、从何时开始点亮。
type lyricFocusState struct {
	song  string
	index int
	start time.Time
}

var lyricFocusStates = map[*Shell]*lyricFocusState{}

// lyricDimAt 返回距当前行 d 行时的目标透明度。
func lyricDimAt(d int) float32 {
	switch {
	case d <= 1:
		return 0.28
	case d == 2:
		return 0.20
	case d == 3:
		return 0.13
	default:
		return 0.08
	}
}

// lyricFocusSpans 把当前行按字符拆成 spans：第 j 个字符在 j*40ms 后点亮，
// 点亮后按逐字歌词的已唱/未唱取色。
func lyricFocusSpans(line LyricLine, pos time.Duration, white, accent ui.Color,
	elapsed time.Duration, skin string) []ui.Span {
	sung, _ := lyricLineSpans(line, pos)
	hasWords := len(line.Words) > 0
	sungColor := accent.Mix(white, 0.4)
	if col, ok := lyricSkinSungColor(skin, white); ok {
		sungColor = col
	}
	sungCount := len([]rune(sung))
	runes := []rune(line.Text)
	spans := make([]ui.Span, 0, len(runes))
	for j, r := range runes {
		col := white
		if hasWords && j < sungCount {
			col = sungColor
		}
		if elapsed < time.Duration(j)*lyricFocusStep {
			col = white.Alpha(0.24)
		}
		spans = append(spans, ui.Span{Text: string(r), Color: col, Weight: 800})
	}
	return spans
}
