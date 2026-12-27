package ui

// 底部播放栏 + 队列抽屉。歌词面板见 lyrics.go。

import (
	"fmt"
	"log"
	"time"

	"github.com/egoist/mygo/plugins/glass"
	"github.com/egoist/mygo/ui"
)

func (s *Shell) playerBar(c *ui.Context) {
	t := c.Theme()
	var pos time.Duration
	if s.player != nil {
		pos = s.player.Position()
	}
	w, _ := c.Size()
	// Cloudy 的三段布局：左右各 sideWidth（min120/max320，(w-60)/3.5），
	// 中段随窗口增长；胶囊内左右 16、上下 8，段间距 10。
	sideW := float32(clampF((float64(w)-60)/3.5, 120, 320))

	// Cloudy 的播放栏是浮在主区底部的胶囊：84 总高度里 12 是脚距，
	// 80 高的玻璃条，左右各 14。内容底部留白与这里对应（contentArea）。
	bar := ui.Row(c).Absolute().Left(14).Right(14).Bottom(12).Height(80).
		Padding(8, 16).Gap(10).Radius(40).
		Shadow(0, 6, 24, -6, ui.RGBA(0, 0, 0, 0.30))
	if s.glassOff {
		bar.Background(s.pal.card)
	} else {
		bar.Material(glass.Glass{Tint: s.glassTint(false)})
	}
	bar.Children(func() {
		// ---- 左段：封面 48 + 单行「标题 - 歌手」----
		// Cloudy 的播放栏标题 13.5/600、歌手 12。
		ui.Row(c).Width(sideW).Height(48).Gap(10).Children(func() {
			// 点封面进 Now Playing（Cloudy bar 的封面是入口）。
			npCover := s.coverElem(c, s.nowPlaying.CoverURL, 48, 48, CoverMedia)
			if npCover.Clicked() {
				s.toggleNowPlaying()
			}
			ui.Column(c).Grow(1).Gap(2).Justify(ui.Center).Children(func() {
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
				ui.Row(c).FillWidth().Gap(4).AlignItems(ui.Center).Children(func() {
					ui.Text(c, title).FontSize(13.5).FontWeight(600).MaxLines(1)
					if artist != "" {
						ui.Text(c, artist).FontSize(12).TextColor(artistColor).MaxLines(1).Grow(1)
					}
				})
			})
		})

		// ---- 中段：上一首 / 播放暂停（40 圆形 accent）/ 下一首 + 两侧时间进度 ----
		ui.Column(c).Grow(1).MinWidth(150).Gap(2).Justify(ui.Center).Children(func() {
			ui.Row(c).FillWidth().Justify(ui.Center).AlignItems(ui.Center).Gap(8).Children(func() {
				if playerTransportButton(c, iconPrev, s.tr("上一首"), s.tr("上一首")).Clicked() {
					s.prevSong()
				}
				playing := s.player != nil && s.player.Playing()
				if accentPlayButton(c, playing, 40, s.lang()).Clicked() {
					s.togglePlay()
				}
				if playerTransportButton(c, iconNext, s.tr("下一首"), s.tr("下一首")).Clicked() {
					s.nextSong()
				}
			})

			// 进度：左当前时间 / 滑杆 / 右总时长（上游 PlaybackProgress.qml: 36 宽时间、
			// 间距 12、10 号 medium 次要色；滑杆总宽受 480 上限约束）。
			ui.Row(c).FillWidth().Justify(ui.Center).AlignItems(ui.Center).Gap(12).Children(func() {
				dur := s.playerDuration()
				ui.Text(c, formatClock(s.scrubShown(pos))).Width(36).TextAlign(ui.End).
					TextColor(t.TextMuted).FontSize(10)
				s.scrubBar(c, pos, dur).Grow(1).MaxWidth(360)
				ui.Text(c, formatClock(dur)).Width(36).
					TextColor(t.TextMuted).FontSize(10)
			})
		})

		// ---- 右段：可选动作按布局顺序排列 + 固定指示器 + 音量 ----
		ui.Column(c).Width(sideW).Gap(1).Justify(ui.Center).Children(func() {
			ui.Row(c).FillWidth().Justify(ui.End).AlignItems(ui.Center).Gap(4).Children(func() {
				// 可重排/隐藏的动作（顺序见 layout_prefs.go）；未知 id 在
				// playerBarAction 里被忽略，缺省布局即旧界面。
				for _, id := range s.playerBarOrderNow() {
					if s.playerBarHidden[id] {
						continue
					}
					s.playerBarAction(c, id)
				}
				// 伴奏/原唱切换只在当前曲目明确支持时出现，不参与布局自定义。
				if s.accompanimentAvailable() {
					s.accompanimentToggle(c, ui.RGBA(0, 0, 0, 0), false)
				}
				// sleep/speed 指示器与「更多」不参与重排，固定在末尾。
				s.sleepTimerBarIndicator(c)
				s.speedBarIndicator(c)
				if playerIconButton(c, iconMore, s.tr("更多"), s.tr("倍速 / A-B 循环 / 定时关闭")).Clicked() {
					s.togglePlayerMenu()
				}
			})

			ui.Row(c).FillWidth().Gap(6).Justify(ui.End).AlignItems(ui.Center).Children(func() {
				volColor := t.TextMuted
				if s.volume > 1 {
					volColor = t.Warning // >100% 是软件增益，给一个安静的警示色（对齐上游 boost mark）
				}
				ui.Icon(c, iconVolume).Size(14, 14).TextColor(volColor)
				vol := ui.Slider(c, &s.volume, 0, volumeMax).Grow(1).MaxWidth(120)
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
		})
	})
}

// formatClock 是播放栏时间格式：mm:ss（上游 PlaybackProgress.qml time() 的两位补零）。
func formatClock(d time.Duration) string {
	if d < 0 {
		d = 0
	}
	total := int64(d / time.Second)
	return fmt.Sprintf("%02d:%02d", total/60, total%60)
}

// playerTransportButton 是播放栏上一首/下一首：34×34 圆形 hover，图标 18。
func playerTransportButton(c *ui.Context, icon *ui.SVG, label, tip string) ui.Element {
	b := ui.ButtonBase(c).Width(34).Height(34).Radius(17).Padding(0).Label(label)
	if tip != "" {
		b = b.Tooltip(tip)
	}
	if b.Hovered() {
		b = b.Background(ui.RGBA(128, 128, 128, 0.14))
	}
	return b.Children(func() {
		ui.Icon(c, icon).Size(18, 18)
	})
}

// playerIconButton 是播放栏右侧动作：36×36、图标 20、hover 淡底（上游 right strip 36）。
func playerIconButton(c *ui.Context, icon *ui.SVG, label, tip string) ui.Element {
	t := c.Theme()
	b := ui.ButtonBase(c).Width(32).Height(32).Padding(0).Radius(RadiusSmall).Label(label)
	if tip != "" {
		b = b.Tooltip(tip)
	}
	if b.Hovered() {
		b = b.Background(ui.RGBA(128, 128, 128, 0.14))
	}
	color := t.TextMuted
	if b.Hovered() {
		color = t.Text
	}
	return b.Children(func() {
		ui.Icon(c, icon).Size(20, 20).TextColor(color)
	})
}

// playerBarAction 按 id 画一个播放栏右侧动作按钮；未知 id 或所需依赖缺失时
// 不画（保持默认界面对「未接线」的宽容）。顺序与显隐由 layout_prefs 决定。
func (s *Shell) playerBarAction(c *ui.Context, id string) {
	switch id {
	case "mode":
		mode := s.currentPlayMode()
		modeLabel := "播放模式：" + playModeLabel(mode)
		if playerIconButton(c, playModeIcon(mode), modeLabel, playModeLabel(mode)+"（点击切换）").Clicked() {
			s.cyclePlayMode()
		}
	case "queue":
		queueLen := 0
		if s.queue != nil {
			queueLen = s.queue.Len()
		}
		queueLabel := fmt.Sprintf("队列 (%d)", queueLen)
		if playerIconButton(c, iconQueue, queueLabel, fmt.Sprintf("播放队列 (%d)", queueLen)).Clicked() {
			s.queueOpen = !s.queueOpen
		}
	case "cast":
		if s.deps.Cast != nil {
			s.castBarButton(c)
		}
	case "lyrics":
		if playerIconButton(c, iconLyrics, s.tr("歌词"), s.tr("显示歌词")).Clicked() {
			s.toggleLyrics()
		}
	case "mini":
		if s.deps.ToggleMini != nil {
			if playerIconButton(c, iconPictureInPicture, s.tr("迷你播放器"), s.tr("打开迷你播放器")).Clicked() {
				s.deps.ToggleMini()
			}
		}
	case "desktoplyric":
		if s.deps.ToggleDesktopLyrics != nil {
			if playerIconButton(c, iconLyrics, s.tr("桌面歌词"), s.tr("打开桌面歌词")).Clicked() {
				s.deps.ToggleDesktopLyrics()
			}
		}
	case "nowplaying":
		if playerIconButton(c, iconNote, s.tr("播放页"), s.tr("打开 Now Playing")).Clicked() {
			s.toggleNowPlaying()
		}
	case "info":
		if playerIconButton(c, iconInfo, "资料", "歌曲资料").Clicked() {
			if s.hasPlaying {
				s.openSongInfo(s.nowPlaying)
			} else {
				s.notice = "先在搜索或歌单里播放一首歌，再看歌曲资料"
			}
		}
	case "plugins":
		// 插件贡献的播放栏小组件（无声明时整块不渲染，默认界面不变）。
		for i := 0; i < len(s.pluginWidgets) && i < 3; i++ {
			w := s.pluginWidgets[i]
			if playerIconButton(c, iconSparkles, w.Label, "插件："+w.PluginName+" · "+w.Label).Clicked() {
				s.clickPluginWidget(w)
			}
		}
	}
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
	st := queueDrawerStyle(t)

	ui.Overlay(c, func() {
		ui.Box(c).Absolute().Left(0).Top(0).Width(w).Height(h).
			Background(ui.RGBA(0, 0, 0, 0.25)).
			OnClick(func() {
				s.queueOpen = false
				s.queueClearConfirm = false
			})

		drawer := ui.Column(c).Absolute().Right(0).Top(0).Width(340).Height(h).
			Padding(14).Gap(8)
		s.pane(drawer, PaneRadius, false).Children(func() {
			ui.Row(c).FillWidth().AlignItems(ui.Center).Children(func() {
				s.rollCount(c, fmt.Sprintf("播放队列 (%d)", len(items)), SectionSize, 700, t.Text).
					LetterSpacing(-0.3).Margin(0, 0, 8, 0).Grow(1)
				s.queueClearEntry(c, st)
				if iconButton(c, iconClose, "关闭", "关闭队列").Clicked() {
					s.queueOpen = false
					s.queueClearConfirm = false
				}
			})
			s.queueClearConfirmRow(c, st)

			if len(items) == 0 {
				cloudyEmpty(c, queueEmptyText())
				return
			}
			s.queueListBody(c, &s.queueList, st)
		})
	})
}
