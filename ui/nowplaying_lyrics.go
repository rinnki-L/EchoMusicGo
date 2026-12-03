package ui

import (
	"time"

	"github.com/egoist/mygo/ui"
)

// npLyricsPane：左列大封面/标题/计数/更多/进度/控件/音量，右列逐字歌词。
func (s *Shell) npLyricsPane(c *ui.Context, pos time.Duration, accent ui.Color, w, h float32, white ui.Color) {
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
			// 计数与操作。
			ui.Row(c).Gap(14).AlignItems(ui.Center).Children(func() {
				s.npHeart(c, white)
				ui.Text(c, "收藏 "+countLabel(s.npFavCount)).FontSize(12).TextColor(white.Alpha(0.66))
				if ui.ButtonBase(c).Padding(0).Label("评论").Children(func() {
					ui.Text(c, "评论 "+countLabel(s.npCommentCnt)).FontSize(12).TextColor(white.Alpha(0.66))
				}).Clicked() {
					s.openNpComments()
				}
				if iconButtonColor(c, iconMore, "更多", "更多", white.Alpha(0.7)).Clicked() {
					bd := ui.Rect{}
					s.openSongInfo(song)
					_ = bd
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

// npHeart 画红心按钮。
func (s *Shell) npHeart(c *ui.Context, white ui.Color) {
	label := "♡ 收藏"
	col := white.Alpha(0.75)
	if s.npLiked {
		label = "♥ 已收藏"
		col = ui.Hex("#ff5b6e")
	}
	if s.npFavBusy {
		label = "收藏中…"
	}
	b := ui.ButtonBase(c).Padding(0, 4).Radius(8).Label("收藏").Children(func() {
		ui.Text(c, label).FontSize(12).FontWeight(600).TextColor(col)
	})
	if b.Hovered() {
		b = b.Background(white.Alpha(0.08))
	}
	if b.Clicked() {
		s.npToggleFavorite()
	}
}

// npScrub 画进度条（可拖动 seek）。
func (s *Shell) npScrub(c *ui.Context, pos time.Duration, accent, white ui.Color) {
	dur := s.playerDuration()
	hi := dur.Seconds()
	if hi <= 0 {
		hi = 1
	}
	if !s.seeking {
		s.seekValue = clampF(float64(pos.Seconds()), 0, hi)
	}
	ui.Row(c).FillWidth().Gap(8).AlignItems(ui.Center).Children(func() {
		shown := pos
		if s.seeking {
			shown = time.Duration(s.seekValue * float64(time.Second))
		}
		ui.Text(c, formatClock(shown)).FontSize(11).TextColor(white.Alpha(0.6))
		seek := ui.Slider(c, &s.seekValue, 0, hi).Grow(1)
		if seek.Dragging() || seek.Changed() {
			s.seeking = true
		}
		if s.seeking && !seek.Dragging() {
			if s.player != nil && dur > 0 {
				s.player.Seek(time.Duration(s.seekValue * float64(time.Second)))
			}
			s.seeking = false
		}
		ui.Text(c, formatClock(dur)).FontSize(11).TextColor(white.Alpha(0.6))
	})
}

// npTransport 画播放控件。
func (s *Shell) npTransport(c *ui.Context, white ui.Color) {
	ui.Row(c).FillWidth().Justify(ui.Center).AlignItems(ui.Center).Gap(18).Children(func() {
		if iconButtonColor(c, iconModeLoop, s.currentPlayMode(), "切换播放模式", white).Clicked() {
			s.cyclePlayMode()
		}
		if iconButtonColor(c, iconPrev, "上一首", "上一首", white).Clicked() {
			s.prevSong()
		}
		if accentPlayButton(c, s.npPlaying(), 52).Clicked() {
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
		vol := ui.Slider(c, &s.volume, 0, 1).MaxWidth(140)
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
	if cur != s.npLyricAt {
		s.npLyricAt = cur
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
				col := white.Alpha(0.28)
				size := float32(24)
				weight := 700
				var spans []ui.Span
				if on {
					col = white
					size = 30
					weight = 800
					sung, unsung := lyricLineSpans(line, pos)
					sung, unsung = s.convertText(sung), s.convertText(unsung)
					hasWords := len(line.Words) > 0
					if hasWords {
						spans = []ui.Span{
							{Text: sung, Color: accent.Mix(white, 0.4), Weight: 800},
							{Text: unsung, Color: white, Weight: 800},
						}
					}
				}
				b := ui.ButtonBase(c).Padding(8, 12).Radius(12).AlignItems(ui.Start).Label(s.convertText(line.Text))
				if b.Hovered() && !on {
					b = b.Background(white.Alpha(0.06))
				}
				b.Children(func() {
					if len(spans) > 0 {
						ui.RichText(c, spans...).FontSize(size).FontWeight(weight).Wrap()
					} else {
						ui.Text(c, s.convertText(line.Text)).FontSize(size).FontWeight(weight).
							TextColor(col).Wrap()
					}
				})
				if b.Clicked() && s.player != nil {
					s.player.Seek(line.At)
				}
				if on {
					active = b
					haveActive = true
				}
			}
		})
	})
	// 跟随播放：把当前行缓动到视口约三分之一处（云母歌词的自动下滑）。
	if haveActive {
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
}
