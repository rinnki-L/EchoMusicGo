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
		s.fmErr = briefReason(err)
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
		s.notice = "补充推荐失败：" + briefReason(err) + "。可稍后点「下一首」重试"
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

// personalFMPage 渲染私人 FM 电台页。
func (s *Shell) personalFMPage(c *ui.Context) {
	t := c.Theme()
	ui.Column(c).Fill().Gap(pageGap).Children(func() {
		pageHeader(c, "私人 FM", "根据你的口味连续推荐", func() {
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
				if ui.PrimaryButton(c, "扫码登录").Clicked() {
					s.openLogin()
				}
			})
			return
		}

		switch s.fmState {
		case stateLoading:
			ui.Text(c, "私人 FM 加载中…").TextColor(t.TextMuted).FontSize(CaptionSize).Wrap()
			return
		case stateError:
			ui.Text(c, "私人 FM 加载失败："+s.fmErr+"。可点「刷新」重试，或检查网络").
				TextColor(t.TextMuted).FontSize(CaptionSize).Wrap()
			if iconButton(c, iconRefresh, "刷新", "重新加载私人 FM").Clicked() {
				s.loadPersonalFM()
				s.refresh()
			}
			return
		case stateEmpty:
			ui.Text(c, "暂时没有推荐内容：稍后点「刷新」再试，或换个时间段").
				TextColor(t.TextMuted).FontSize(CaptionSize).Wrap()
			if iconButton(c, iconRefresh, "刷新", "重新加载私人 FM").Clicked() {
				s.loadPersonalFM()
				s.refresh()
			}
			return
		case stateUnavailable:
			ui.Text(c, "未接入私人 FM 服务").TextColor(t.TextMuted).FontSize(CaptionSize).Wrap()
			return
		}

		if s.fmIndex < 0 || s.fmIndex >= len(s.fmTracks) {
			return
		}
		s.fmNowPlaying(c, t)
	})
}

// fmNowPlaying 渲染当前曲目：大封面 + 歌名歌手 + 推荐信息 + 三个操作。
func (s *Shell) fmNowPlaying(c *ui.Context, t *ui.Theme) {
	track := s.fmTracks[s.fmIndex]
	ui.Column(c).Fill().Grow(1).Gap(16).Children(func() {
		ui.Row(c).FillWidth().Children(func() {
			ui.Spacer(c).Grow(1)
			s.coverElem(c, track.Song.CoverURL, 240, 240, CoverMedia)
			ui.Spacer(c).Grow(1)
		})
		ui.Column(c).Gap(6).Children(func() {
			ui.Text(c, songTitle(track.Song)).FontSize(TitleSize).Bold().MaxLines(1)
			ui.Text(c, artistsOf(track.Song)).TextColor(t.TextMuted).FontSize(BodySize).MaxLines(1)
			if track.Headline != "" {
				ui.Text(c, "推荐理由："+track.Headline).TextColor(t.TextMuted).FontSize(CaptionSize).Wrap()
			}
			if track.Similarity != "" {
				ui.Text(c, "相似度："+track.Similarity).TextColor(t.TextMuted).FontSize(CaptionSize)
			}
		})
		ui.Row(c).Gap(12).AlignItems(ui.Center).Children(func() {
			if iconButton(c, iconPrev, "上一首", "上一首").Clicked() {
				s.fmPrev()
			}
			if iconButton(c, iconThumbsDown, "不喜欢", "不喜欢这首").Clicked() {
				s.fmDislike()
			}
			if roundIconButton(c, iconNext, "下一首", "下一首").Clicked() {
				s.fmNext()
			}
		})
	})
}
