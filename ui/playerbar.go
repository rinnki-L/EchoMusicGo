package ui

// 底部播放栏 + 队列抽屉 + 歌词面板。

import (
	"context"
	"fmt"
	"log"
	"strings"
	"time"

	"github.com/egoist/mygo/ui"

	"probe/domain"
)

func (s *Shell) playerBar(c *ui.Context) {
	t := c.Theme()
	var pos, dur time.Duration
	if s.player != nil {
		pos = s.player.Position()
		dur = s.player.Duration()
	}
	w, _ := c.Size()
	narrow := w < 780

	ui.Row(c).FillWidth().Height(72).Padding(10, 14).Gap(10).
		Background(t.Surface).Children(func() {
		cover := s.nowPlaying.CoverURL
		s.coverElem(c, cover, 48, 48)

		titleW := float32(150)
		if narrow {
			titleW = 100
		}
		ui.Column(c).Width(titleW).Gap(2).Children(func() {
			title := "未在播放"
			artist := "在搜索或歌单里点一首歌"
			artistColor := t.TextMuted
			if s.hasPlaying {
				title = songTitle(s.nowPlaying)
				artist = artistsOf(s.nowPlaying)
			}
			if s.playErr != "" {
				artist = s.playErr
				artistColor = t.Danger
			}
			ui.Text(c, title).Bold().MaxLines(1)
			ui.Text(c, artist).TextColor(artistColor).FontSize(11).MaxLines(2).Wrap()
		})

		prevLabel, nextLabel := "上一首", "下一首"
		if narrow {
			prevLabel, nextLabel = "⏮", "⏭"
		}
		if ui.Button(c, prevLabel).Clicked() {
			s.prevSong()
		}
		playLabel := "播放"
		if s.player != nil && s.player.Playing() {
			playLabel = "暂停"
		}
		if ui.PrimaryButton(c, playLabel).Clicked() {
			s.togglePlay()
		}
		if ui.Button(c, nextLabel).Clicked() {
			s.nextSong()
		}

		ui.Column(c).Grow(1).Gap(2).MinWidth(40).Children(func() {
			hi := dur.Seconds()
			if hi <= 0 {
				hi = 1
			}
			if !s.seeking {
				s.seekValue = clampF(float64(pos.Seconds()), 0, hi)
			}
			seek := ui.Slider(c, &s.seekValue, 0, hi).FillWidth()
			if seek.Dragging() || seek.Changed() {
				s.seeking = true
			}
			if s.seeking && !seek.Dragging() {
				if s.player != nil && dur > 0 {
					s.player.Seek(time.Duration(s.seekValue * float64(time.Second)))
				}
				s.seeking = false
			}
			shown := pos
			if s.seeking {
				shown = time.Duration(s.seekValue * float64(time.Second))
			}
			ui.Text(c, formatDuration(shown)+" / "+formatDuration(dur)).
				TextColor(t.TextMuted).FontSize(11)
		})

		queueLen := 0
		if s.queue != nil {
			queueLen = s.queue.Len()
		}
		queueLabel := fmt.Sprintf("队列 (%d)", queueLen)
		if narrow {
			queueLabel = fmt.Sprintf("队列 %d", queueLen)
		}
		if ui.Button(c, queueLabel).Clicked() {
			s.queueOpen = !s.queueOpen
		}
		if ui.Button(c, "歌词").Clicked() {
			s.toggleLyrics()
		}

		volW := float32(72)
		if narrow {
			volW = 60
		} else {
			ui.Text(c, "音量").TextColor(t.TextMuted).FontSize(11)
		}
		vol := ui.Slider(c, &s.volume, 0, 1).Width(volW)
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

func clampF(v, lo, hi float64) float64 {
	if v < lo {
		return lo
	}
	if v > hi {
		return hi
	}
	return v
}

// saveVolume 把音量写入偏好；失败只记日志，不打断播放。
func (s *Shell) saveVolume() {
	s.volumeDirty = false
	save := s.deps.SaveVolume
	if save == nil {
		return
	}
	v := s.volume
	go func() {
		if err := save(v); err != nil {
			log.Printf("ui: 保存音量偏好失败: %v", err)
		}
	}()
}

func (s *Shell) queueDrawer(c *ui.Context) {
	t := c.Theme()
	w, h := c.Size()
	items := s.queue.Items()

	ui.Overlay(c, func() {
		ui.Box(c).Absolute().Left(0).Top(0).Width(w).Height(h).
			Background(ui.RGBA(0, 0, 0, 0.25)).
			OnClick(func() { s.queueOpen = false })

		ui.Column(c).Absolute().Right(0).Top(0).Width(320).Height(h).
			Padding(14).Gap(8).Background(t.Background).
			Shadow(-6, 0, 20, 0, ui.RGBA(0, 0, 0, 0.35)).
			Children(func() {
				ui.Row(c).FillWidth().Children(func() {
					ui.Text(c, fmt.Sprintf("播放队列 (%d)", len(items))).FontSize(16).Bold()
					ui.Spacer(c).Grow(1)
					if ui.Button(c, "关闭").Clicked() {
						s.queueOpen = false
					}
				})

				if len(items) == 0 {
					ui.Text(c, "队列为空：搜索或打开歌单后点一首歌，就会出现在这里。").
						TextColor(t.TextMuted).FontSize(12).Wrap()
					return
				}
				idx := s.queue.Index()
				ui.List(c, &s.queueList, len(items), func(i int) {
					song := items[i]
					j := i
					ui.Row(c).FillWidth().Background(rowBackground(t, i == idx)).
						Radius(t.Radius).Children(func() {
						line := fmt.Sprintf("%d. %s  ·  %s", i+1, songTitle(song), artistsOf(song))
						if ui.Text(c, line).FillWidth().Padding(6, 8).RowClicked() {
							s.jumpQueue(j)
						}
					})
				}).Grow(1)
			})
	})
}

// toggleLyrics 打开/关闭歌词面板；打开时按当前曲目加载。
func (s *Shell) toggleLyrics() {
	s.lyricsOpen = !s.lyricsOpen
	if s.lyricsOpen {
		s.loadLyrics(s.nowPlaying, s.hasPlaying)
	}
}

func (s *Shell) loadLyrics(song domain.SearchSong, has bool) {
	s.lyricsGen++
	gen := s.lyricsGen
	s.lyricsSongID = song.ID
	s.lyricsText = ""
	s.lyricsErr = ""
	if !has {
		s.lyricsState = stateEmpty
		s.lyricsErr = "先播放一首歌，再打开歌词。"
		return
	}
	if s.deps.Lyrics == nil {
		s.lyricsState = stateUnavailable
		s.lyricsErr = "未接入歌词服务"
		return
	}
	s.lyricsState = stateLoading
	lyrics := s.deps.Lyrics
	go func() {
		text, err := lyrics(context.Background(), song)
		s.update(func() { s.applyLyrics(gen, song, text, err) })
	}()
}

func (s *Shell) applyLyrics(gen uint64, song domain.SearchSong, text string, err error) {
	if gen != s.lyricsGen {
		return
	}
	if err != nil {
		log.Printf("ui: 歌词加载失败: %v", err)
		s.lyricsState = stateError
		s.lyricsErr = "歌词加载失败：" + briefReason(err)
		return
	}
	text = strings.TrimSpace(text)
	if text == "" {
		s.lyricsState = stateEmpty
		s.lyricsErr = fmt.Sprintf("《%s》没有可用歌词：可换一首歌，或稍后再试。", songTitle(song))
		return
	}
	s.lyricsText = text
	s.lyricsState = stateLoaded
}

func (s *Shell) lyricsPanel(c *ui.Context) {
	t := c.Theme()
	w, h := c.Size()
	title := "歌词"
	if s.hasPlaying {
		title = "歌词 · " + songTitle(s.nowPlaying)
	}

	ui.Overlay(c, func() {
		ui.Box(c).Absolute().Left(0).Top(0).Width(w).Height(h).
			Background(ui.RGBA(0, 0, 0, 0.2)).
			OnClick(func() { s.lyricsOpen = false })

		ui.Column(c).Absolute().Right(0).Top(0).Width(380).Height(h).
			Padding(14).Gap(8).Background(t.Background).
			Shadow(-6, 0, 20, 0, ui.RGBA(0, 0, 0, 0.35)).
			Children(func() {
				ui.Row(c).FillWidth().Gap(8).Children(func() {
					ui.Text(c, title).FontSize(16).Bold().MaxLines(1).Grow(1)
					if ui.Button(c, "关闭").Clicked() {
						s.lyricsOpen = false
					}
				})
				ui.Divider(c)
				switch s.lyricsState {
				case stateLoading:
					ui.Text(c, "歌词加载中…").TextColor(t.TextMuted).FontSize(12)
					return
				case stateError, stateEmpty, stateUnavailable:
					msg := s.lyricsErr
					if s.lyricsState == stateUnavailable {
						msg = "未接入歌词服务：歌词端点已就绪，KRC 解析留待后续接入。"
					}
					ui.Text(c, msg).TextColor(t.TextMuted).FontSize(12).Wrap()
					return
				}
				if s.lyricsState != stateLoaded {
					ui.Text(c, "还没有歌词：先播放一首歌。").TextColor(t.TextMuted).FontSize(12)
					return
				}
				ui.Scroll(c).Fill().Grow(1).Children(func() {
					ui.Column(c).FillWidth().Gap(6).Children(func() {
						ui.Text(c, s.lyricsText).FontSize(13).Wrap().LineHeight(1.6)
						ui.Text(c, "原始歌词文本（KRC 时间轴解析不在本次范围）").
							TextColor(t.TextMuted).FontSize(10)
					})
				})
			})
	})
}
