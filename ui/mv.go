package ui

// MV 播放页：列出收藏的 MV（user_video_collect），点选后经 video_url 取 MP4 直链，
// 用 MyGo ui/video（ui.Video + *ui.VideoPlayer）播放；支持播放/暂停/进度/收藏/全屏。
//
// 视频直链可能含签名，绝不写日志/错误；播放器创建失败只提示，不冒充可播。
// 依赖方向：ui → mygo ui；不 import services（deps 由 main 注入）。

import (
	"context"
	"log"
	"time"

	"github.com/egoist/mygo/ui"
)

// MVRow 是收藏 MV 列表的一行 view model。
type MVRow struct {
	ID         uint64
	Title      string
	Artist     string
	CoverURL   string
	Hash       string // 可播 source 的 hash（main 用 services.PlayableHash 选）
	DurationMS *uint64
}

const mvPageSize = 50

func (s *Shell) loadMV() {
	s.mvGen++
	gen := s.mvGen
	s.mvErr = ""
	if s.deps.MVCollected == nil {
		s.mvState = stateUnavailable
		s.mvErr = "未接入 MV 服务"
		return
	}
	s.mvState = stateLoading
	fetch := s.deps.MVCollected
	go func() {
		rows, err := fetch(context.Background(), 1, mvPageSize)
		s.update(func() { s.applyMV(gen, rows, err) })
	}()
}

func (s *Shell) applyMV(gen uint64, rows []MVRow, err error) {
	if gen != s.mvGen {
		return
	}
	if err != nil {
		log.Printf("ui: MV 列表加载失败: %v", err)
		s.mvState = stateError
		s.mvErr = briefReason(err)
		return
	}
	if len(rows) == 0 {
		s.mvRows = nil
		s.mvState = stateEmpty
		return
	}
	s.mvRows = rows
	s.mvState = stateLoaded
}

// openMV 取址并创建播放器。当前 MV 来自收藏列表，故初始视为「已收藏」。
func (s *Shell) openMV(row MVRow) {
	if s.mvBusy || s.deps.MVOpenURL == nil || s.deps.MVOpenPlayer == nil {
		s.notice = "未接入 MV 播放服务"
		s.refresh()
		return
	}
	if row.Hash == "" {
		s.notice = "该视频没有可用的播放地址"
		s.refresh()
		return
	}
	urlFn, playerFn := s.deps.MVOpenURL, s.deps.MVOpenPlayer
	current := row
	s.mvBusy = true
	s.notice = ""
	s.refresh()
	go func() {
		url, err := urlFn(context.Background(), current.Hash)
		if err != nil {
			s.update(func() { s.applyMVOpen(nil, "", current, err) })
			return
		}
		player, perr := playerFn(url)
		s.update(func() { s.applyMVOpen(player, url, current, perr) })
	}()
}

func (s *Shell) applyMVOpen(player *ui.VideoPlayer, url string, row MVRow, err error) {
	s.mvBusy = false
	if err != nil {
		log.Printf("ui: MV 播放准备失败: %v", err)
		s.notice = "MV 播放失败：" + briefReason(err)
		s.refresh()
		return
	}
	s.mvCurrent = &row
	s.mvURL = url
	s.mvPlayer = player
	s.mvCollected = true
	if player != nil {
		player.Play()
		s.mvPlaying = true
	}
	s.refresh()
}

// toggleMVCollect 收藏/取消收藏当前 MV。
func (s *Shell) toggleMVCollect() {
	if s.mvBusy || s.mvCurrent == nil {
		return
	}
	var fn func(context.Context, uint64) error
	if s.mvCollected {
		fn = s.deps.MVUncollect
	} else {
		fn = s.deps.MVCollect
	}
	if fn == nil {
		s.notice = "未接入 MV 收藏服务"
		s.refresh()
		return
	}
	id := s.mvCurrent.ID
	want := !s.mvCollected
	s.mvBusy = true
	s.refresh()
	go func() {
		err := fn(context.Background(), id)
		s.update(func() {
			s.mvBusy = false
			if err != nil {
				log.Printf("ui: MV 收藏操作失败: %v", err)
				s.notice = "操作失败：" + briefReason(err)
				s.refresh()
				return
			}
			s.mvCollected = want
			if want {
				s.notice = "已收藏 MV"
			} else {
				s.notice = "已取消收藏 MV"
			}
			s.refresh()
		})
	}()
}

func (s *Shell) closeMV() {
	if s.mvPlayer != nil {
		s.mvPlayer.Close()
	}
	s.mvPlayer = nil
	s.mvCurrent = nil
	s.mvURL = ""
	s.mvPlaying = false
	s.refresh()
}

func (s *Shell) mvPage(c *ui.Context) {
	t := c.Theme()
	ui.Column(c).Fill().Gap(pageGap).Children(func() {
		pageHeader(c, "MV", "收藏的 MV 视频", func() {
			if s.mvPlayer != nil {
				if iconButton(c, iconClose, "关闭播放", "关闭 MV 播放").Clicked() {
					s.closeMV()
				}
				return
			}
			if iconButton(c, iconRefresh, "刷新", "刷新收藏的 MV").Clicked() {
				s.loadMV()
			}
		})

		if s.mvPlayer != nil {
			s.mvPlayerView(c, t)
			return
		}

		if stateView(c, s.mvState, s.mvErr, "还没有收藏的 MV：在酷狗 App 收藏后点「刷新」",
			stateViewText{loading: "MV 列表加载中…", errorMsg: "MV 列表加载失败：" + s.mvErr}) {
			return
		}
		if s.mvBusy {
			ui.Text(c, "正在准备播放…").TextColor(t.TextMuted).FontSize(CaptionSize)
		}
		for _, row := range s.mvRows {
			mv := row
			ui.Row(c).FillWidth().Gap(10).Padding(4, 8).Children(func() {
				s.coverElem(c, mv.CoverURL, 64, 64, CoverCard)
				ui.Column(c).Grow(1).Gap(2).Children(func() {
					title := mv.Title
					if title == "" {
						title = "MV"
					}
					ui.Text(c, title).FontSize(BodySize).Bold().MaxLines(1)
					if mv.Artist != "" {
						ui.Text(c, mv.Artist).TextColor(t.TextMuted).FontSize(CaptionSize).MaxLines(1)
					}
				})
				if iconButton(c, iconPlay, "播放", "播放该 MV").Clicked() {
					s.openMV(mv)
				}
			})
		}
	})
}

func (s *Shell) mvPlayerView(c *ui.Context, t *ui.Theme) {
	ui.Column(c).FillWidth().Gap(10).Children(func() {
		// 标题 + 艺人（对照 MvDetailPage.qml 的标题块）。
		title := "MV"
		artist := ""
		if s.mvCurrent != nil {
			if s.mvCurrent.Title != "" {
				title = s.mvCurrent.Title
			}
			artist = s.mvCurrent.Artist
		}
		ui.Column(c).FillWidth().Gap(2).Children(func() {
			ui.Text(c, title).FontSize(SectionSize).Bold().MaxLines(1)
			if artist != "" {
				ui.Text(c, artist).TextColor(t.TextMuted).FontSize(CaptionSize).MaxLines(1)
			}
		})

		// 视频面：黑底 + 圆角 + Contain（MvVideoSurface.qml 的黑场承载）。
		ui.Box(c).FillWidth().Height(400).Background(ui.RGBA(0, 0, 0, 1)).
			Radius(MediaRadius).Children(func() {
			ui.Video(c, s.mvPlayer).FillWidth().Height(400).Fit(ui.Contain)
		})
		if err := s.mvPlayer.Err(); err != nil {
			ui.Text(c, "播放出错："+briefReason(err)).TextColor(t.TextMuted).FontSize(CaptionSize)
		}

		// 传输控制：播放/暂停 + 两侧 mm:ss 时间 + 进度。
		pos := s.mvPlayer.Position()
		dur := s.mvPlayer.Duration()
		ui.Row(c).FillWidth().Gap(10).AlignItems(ui.Center).Children(func() {
			playLabel := "播放"
			if s.mvPlayer.Playing() {
				playLabel = "暂停"
			}
			if ui.Button(c, playLabel).Clicked() {
				if s.mvPlayer.Playing() {
					s.mvPlayer.Pause()
					s.mvPlaying = false
				} else {
					s.mvPlayer.Play()
					s.mvPlaying = true
				}
				s.refresh()
			}
			ui.Text(c, formatClock(pos)).Width(48).TextColor(t.TextMuted).FontSize(10)
			seconds := dur.Seconds()
			if seconds <= 0 {
				seconds = 0.001
			}
			s.mvSeek = pos.Seconds()
			sl := ui.Slider(c, &s.mvSeek, 0, seconds).Grow(1).MaxWidth(560).Label("播放进度")
			if sl.Changed() {
				s.mvPlayer.Seek(time.Duration(s.mvSeek * float64(time.Second)))
			}
			ui.Text(c, formatClock(dur)).Width(48).TextColor(t.TextMuted).FontSize(10)
		})

		// 收藏 + 全屏。
		ui.Row(c).FillWidth().Gap(8).AlignItems(ui.Center).Children(func() {
			collectLabel := "收藏"
			if s.mvCollected {
				collectLabel = "取消收藏"
			}
			if s.mvBusy {
				ui.Text(c, "处理中…").TextColor(t.TextMuted).FontSize(CaptionSize)
			} else if ui.Button(c, collectLabel).Clicked() {
				s.toggleMVCollect()
			}
			ui.Spacer(c).Grow(1)
			if s.deps.MVFullscreen != nil {
				if iconButton(c, iconPictureInPicture, "全屏", "全屏播放").Clicked() {
					s.deps.MVFullscreen()
				}
			}
		})
	})
}
