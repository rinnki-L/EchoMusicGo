package ui

// 私人 FM 电台页：一次取一批推荐（Action=play），当前歌曲大封面 + 歌名歌手，
// 三个操作：上一首 / 不喜欢（Action=garbage）/ 下一首。
//
// 三态纪律（LESSON.md §五）：加载 / 空 / 错误显式区分；未登录给引导文案
// （FM 必须登录态，匿名请求会直接被 api 层以 authentication 拒绝）。
//
// 播放复用 s.playRows：把当前 FM 缓冲设为队列并从第 i 首开始，这样播放栏、
// 队列抽屉、自动续播都与其它来源一致，不另造一套播放路径。
//
// 反馈是旁路：不喜欢即便反馈失败也继续换歌（与上游 reportAdvance 一致），
// 失败只进日志，不阻断切歌。

import (
	"context"
	"log"
	"time"

	"github.com/egoist/mygo/ui"

	"probe/domain"
)

// FMTrack 是私人 FM 的一首曲目界面视图：播放需要的歌曲元数据 + 反馈需要的
// FM 标记。由 main.go 从 services 的 FmSong 映射而来，避免把 api DTO 泄漏进界面。
type FMTrack struct {
	Song domain.SearchSong
	// Mark 是 personal_fm.mark，反馈（不喜欢）时回传给服务端。
	Mark string
	// Headline 是推荐理由（recommendation.headline），有则显示。
	Headline string
	// Similarity 是相似度文本（personal_fm.similarity），有则显示。
	Similarity string
}

// ensurePersonalFM 在进入 FM 页时按需加载第一批。未登录时只把状态归零，
// 由页面显示登录引导；登录成功后下一帧 loggedIn 为真且状态仍是 idle，会自动加载。
func (s *Shell) ensurePersonalFM() {
	if !s.loggedIn {
		s.fmState = stateIdle
		s.fmTracks = nil
		s.fmIndex = 0
		return
	}
	if s.fmState != stateIdle {
		return
	}
	s.loadPersonalFM()
}

// loadPersonalFM 进入加载态并异步取第一批 FM 歌曲。
func (s *Shell) loadPersonalFM() {
	s.fmGen++
	gen := s.fmGen
	s.fmErr = ""
	s.fmTracks = nil
	s.fmIndex = 0
	if !s.loggedIn {
		s.fmState = stateIdle
		return
	}
	if s.deps.PersonalFMNext == nil {
		s.fmState = stateUnavailable
		s.fmErr = "未接入私人 FM 服务"
		return
	}
	s.fmState = stateLoading
	fetch := s.deps.PersonalFMNext
	go func() {
		tracks, err := fetch(context.Background())
		s.update(func() { s.applyPersonalFM(gen, tracks, err) })
	}()
}

// applyPersonalFM 落第一批结果；成功时定位到第一首并开始播放。
func (s *Shell) applyPersonalFM(gen uint64, tracks []FMTrack, err error) {
	if gen != s.fmGen {
		return
	}
	if err != nil {
		log.Printf("ui: 私人 FM 加载失败: %v", err)
		s.fmState = stateError
		s.fmErr = s.briefReason(err)
		return
	}
	if len(tracks) == 0 {
		s.fmState = stateEmpty
		s.fmErr = ""
		s.fmTracks = nil
		s.fmIndex = 0
		return
	}
	s.fmTracks = tracks
	s.fmIndex = 0
	s.fmState = stateLoaded
	s.playFMTrack(0)
}

// fmRows 把当前 FM 缓冲映射成可复用的曲目行。
func (s *Shell) fmRows() []SearchRow {
	songs := make([]domain.SearchSong, len(s.fmTracks))
	for i := range s.fmTracks {
		songs[i] = s.fmTracks[i].Song
	}
	return mapRows(songs)
}

// playFMTrack 把当前 FM 缓冲设为队列并从第 i 首播放。
func (s *Shell) playFMTrack(i int) {
	if i < 0 || i >= len(s.fmTracks) {
		return
	}
	s.fmIndex = i
	s.playRows(s.fmRows(), i)
}

// fmPrev 切到上一首；已在第一首时只提示，不循环。
func (s *Shell) fmPrev() {
	if s.fmState != stateLoaded || len(s.fmTracks) == 0 {
		return
	}
	if s.fmIndex <= 0 {
		s.notice = "已经是第一首"
		s.refresh()
		return
	}
	s.playFMTrack(s.fmIndex - 1)
}

// fmNext 切到下一首；到缓冲末尾时补充一批。
func (s *Shell) fmNext() { s.fmAdvance(false) }

// fmDislike 标记不喜欢并换到下一首。
func (s *Shell) fmDislike() { s.fmAdvance(true) }

// fmAdvance 前进一首；disliked 为真时先把当前曲目反馈给服务端（旁路）。
// 到末尾时拉新一批追加（按歌曲 ID 去重），从第一首新歌继续。
func (s *Shell) fmAdvance(disliked bool) {
	if s.fmState != stateLoaded || len(s.fmTracks) == 0 {
		return
	}
	if s.fmIndex < 0 || s.fmIndex >= len(s.fmTracks) {
		return
	}
	if disliked {
		s.reportFMGarbage()
	}
	if s.fmIndex+1 < len(s.fmTracks) {
		s.playFMTrack(s.fmIndex + 1)
		return
	}
	s.loadMorePersonalFM()
}

// reportFMGarbage 在后台把当前曲目标记为不喜欢；失败只记日志。
func (s *Shell) reportFMGarbage() {
	garbage := s.deps.PersonalFMGarbage
	if garbage == nil {
		return
	}
	track := s.fmTracks[s.fmIndex]
	var playtimeMS uint64
	if s.player != nil {
		if pos := s.player.Position(); pos > 0 {
			playtimeMS = uint64(pos.Milliseconds())
		}
	}
	go func() {
		if err := garbage(context.Background(), track, playtimeMS); err != nil {
			log.Printf("ui: 标记不喜欢失败: %v", err)
		}
	}()
}

// loadMorePersonalFM 到缓冲末尾时异步补充一批，追加到当前缓冲后继续播放。
func (s *Shell) loadMorePersonalFM() {
	if s.deps.PersonalFMNext == nil {
		s.notice = "未接入私人 FM 服务"
		s.refresh()
		return
	}
	s.fmGen++
	gen := s.fmGen
	fetch := s.deps.PersonalFMNext
	go func() {
		tracks, err := fetch(context.Background())
		s.update(func() { s.applyMoreFM(gen, tracks, err) })
	}()
}

// applyMoreFM 追加新一批（按 ID 去重），从第一条新歌开始播放；无新歌时提示。
func (s *Shell) applyMoreFM(gen uint64, tracks []FMTrack, err error) {
	if gen != s.fmGen {
		return
	}
	if err != nil {
		log.Printf("ui: 私人 FM 补充加载失败: %v", err)
		s.notice = "补充推荐失败：" + s.briefReason(err) + "。可稍后点「下一首」重试"
		s.refresh()
		return
	}
	seen := make(map[string]bool, len(s.fmTracks))
	for _, t := range s.fmTracks {
		if t.Song.ID != "" {
			seen[t.Song.ID] = true
		}
	}
	start := len(s.fmTracks)
	for _, t := range tracks {
		if t.Song.ID != "" {
			if seen[t.Song.ID] {
				continue
			}
			seen[t.Song.ID] = true
		}
		s.fmTracks = append(s.fmTracks, t)
	}
	if len(s.fmTracks) == start {
		s.notice = "暂时没有更多推荐：稍后再点「下一首」"
		s.refresh()
		return
	}
	s.playFMTrack(start)
}

// personalFMPage 渲染私人 FM 电台页，按 Cloudy ui_radio.go:285-407 的 fmPage：
// 标题行 + 320 高的大卡（封面铺底、236 封面叠着下一首、30/800 歌名、
// 推荐理由与「不喜欢 / 上一首 / 播放 / 下一首」），不再是居中的裸封面。
//
// 与 Cloudy 的差异（数据源所限）：没有 FM 模式分段（推荐/熟悉/探索）、
// 「心动模式」与「风格漫游」两个区块——酷狗 470c938 没有对应端点，不造数据，
// 记入 docs/architecture/11-cloudy-only.md。
func (s *Shell) personalFMPage(c *ui.Context) {
	t := c.Theme()
	ui.Column(c).Fill().Gap(pageGap).Children(func() {
		pageHeader(c, "私人 FM", "无尽推荐", func() {
			if s.loggedIn && s.fmState == stateLoaded {
				if iconButton(c, iconRefresh, "刷新", "刷新私人 FM").Clicked() {
					s.loadPersonalFM()
					s.refresh()
				}
			}
		})

		if !s.loggedIn {
			ui.Column(c).Gap(8).Children(func() {
				ui.Text(c, "私人 FM 需要登录酷狗账号：扫码登录后，电台会按你的口味推荐。").
					TextColor(t.TextMuted).FontSize(CaptionSize).Wrap()
				if primaryButton(c, "扫码登录").Clicked() {
					s.openLogin()
				}
			})
			return
		}

		if stateView(c, s.fmState, s.fmErr,
			"暂时没有推荐内容：稍后点「刷新」再试，或换个时间段", stateViewText{
				loading:     "私人 FM 加载中…",
				errorMsg:    "私人 FM 加载失败：" + s.fmErr + "。可点「刷新」重试，或检查网络",
				unavailable: "未接入私人 FM 服务",
			}) {
			// 错误/空态保留原来的刷新入口，避免收敛后少一个可点控件。
			if s.fmState == stateError || s.fmState == stateEmpty {
				if iconButton(c, iconRefresh, "刷新", "重新加载私人 FM").Clicked() {
					s.loadPersonalFM()
					s.refresh()
				}
			}
			return
		}

		if s.fmIndex < 0 || s.fmIndex >= len(s.fmTracks) {
			return
		}
		pageScroll(c, 0, func() {
			s.fmCard(c)
		})
	})
}

// fmCard 是私人 FM 的大卡：当前曲目的封面铺底并虚化，封面叠着下一首，
// 右侧是电台标签、歌名、歌手、推荐理由与操作。
func (s *Shell) fmCard(c *ui.Context) {
	p := s.pal
	track := s.fmTracks[s.fmIndex]
	wide := s.homeContentWidth(c)
	card := ui.Box(c.Key("fm-card")).FillWidth().Height(320).Radius(26).
		Background(ui.Hex("#232328")).Shadow(0, 18, 44, -16, p.cardShade).Clip()
	card.Children(func() {
		// 封面铺底：放得比卡片大一圈，模糊后四周不留浅边。
		if bm := s.covers.get(track.Song.CoverURL); bm != nil {
			fill := ui.Image(c, bm).Absolute().Left(-40).Top(-40).Width(wide + 80).Height(400).
				Fit(ui.Cover).Blur(46).Opacity(0.55)
			fill.PassThrough()
		} else if track.Song.CoverURL != "" {
			s.covers.request(track.Song.CoverURL)
		}
		ui.Box(c).Absolute().Left(0).Top(0).Right(0).Bottom(0).Radius(26).PassThrough().
			LinearGradient(ui.LinearGradient{Angle: 90, Stops: []ui.GradientStop{
				{Color: ui.RGBA(0, 0, 0, 0.38), At: 0},
				{Color: ui.RGBA(0, 0, 0, 0.12), At: 1},
			}})
		ui.Row(c.Key("fm-content")).Absolute().Left(0).Top(0).Right(0).Bottom(0).
			Padding(36, 40).Gap(40).AlignItems(ui.Center).Children(func() {
			s.fmCovers(c)
			ui.Column(c).Grow(1).Shrink(1).MinWidth(0).Gap(8).Children(func() {
				ui.Row(c).Gap(6).AlignItems(ui.Center).Children(func() {
					ui.Icon(c, iconRadio).Size(14, 14).TextColor(ui.Hex("#ffffff").Alpha(0.75))
					ui.Text(c, "私人 FM").FontSize(12).FontWeight(600).TextColor(ui.Hex("#ffffff").Alpha(0.75))
				})
				ui.Text(c, songTitle(track.Song)).FontSize(30).FontWeight(800).
					LetterSpacing(-0.6).MaxLines(2).LineHeight(1.2).TextColor(ui.Hex("#ffffff"))
				ui.Text(c, artistsOf(track.Song)).FontSize(14).TextColor(ui.Hex("#ffffff").Alpha(0.7)).
					SingleLine().MinWidth(0)
				if track.Headline != "" {
					ui.Text(c, track.Headline).FontSize(13).TextColor(ui.Hex("#ffffff").Alpha(0.65)).
						MaxLines(2).Wrap()
				}
				if track.Similarity != "" {
					ui.Text(c, "相似度 "+track.Similarity).FontSize(12).
						TextColor(ui.Hex("#ffffff").Alpha(0.45)).SingleLine()
				}
				ui.Row(c).Gap(14).AlignItems(ui.Center).Margin(20, 0, 0, -8).Children(func() {
					if iconButtonColor(c, iconTrash, "不喜欢", "不喜欢这首", ui.Hex("#ffffff").Alpha(0.8)).Clicked() {
						s.fmDislike()
					}
					if iconButtonColor(c, iconPrev, "上一首", "上一首", ui.Hex("#ffffff").Alpha(0.8)).Clicked() {
						s.fmPrev()
					}
					play := ui.ButtonBase(c.Key("fm-play")).Size(56, 56).Center().Radius(999).
						Background(ui.Hex("#ffffff")).TextColor(ui.Hex("#1d1d1f")).Label("播放/暂停")
					pose := ui.Pose{}
					if play.Pressed() {
						pose.Scale = 0.92
					} else if play.Hovered() {
						pose.Scale = 1.05
					}
					play.AnimatePose(pose, motionAnim(motionHover))
					play.Children(func() {
						playPause(c, play, s.player != nil && s.player.Playing(), 22)
					})
					if play.Clicked() {
						s.togglePlay()
					}
					if iconButtonColor(c, iconNext, "下一首", "下一首", ui.Hex("#ffffff").Alpha(0.8)).Clicked() {
						s.fmNext()
					}
				})
			})
		})
	})
}

// fmCovers 是当前封面 + 右后方探出的下一首封面：换歌时后者前进。
func (s *Shell) fmCovers(c *ui.Context) {
	const size, peek = 232.0, 34.0
	ui.Box(c.Key("fm-cover-stack")).Size(size+peek, size).Shrink(0).Children(func() {
		if s.fmIndex+1 < len(s.fmTracks) {
			next := s.fmTracks[s.fmIndex+1]
			cover := ui.Box(c.Key("fm-next")).Absolute().Left(peek).Top(10).
				Size(size-32, size-32).Radius(14).
				Shadow(0, 20, 44, -10, ui.RGBA(0, 0, 0, 0.55))
			cover.Children(func() {
				s.coverElem(c, next.Song.CoverURL, size-32, size-32, CoverCard)
			})
		}
		cur := s.fmTracks[s.fmIndex]
		cover := ui.Box(c.Key("fm-cover")).Absolute().Left(0).Top(0).Size(size, size).
			Radius(14).Shadow(0, 20, 44, -10, ui.RGBA(0, 0, 0, 0.55))
		pose := ui.Pose{}
		if s.player == nil || !s.player.Playing() {
			pose.Scale = 0.94
		}
		cover.AnimatePose(pose, ui.Animation{Spring: ui.SpringOptions{Duration: 600 * time.Millisecond}})
		cover.Children(func() {
			s.coverElem(c, cur.Song.CoverURL, size, size, CoverCard)
		})
	})
}
