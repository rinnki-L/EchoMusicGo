package ui

// Now Playing 全屏层（Cloudy 1.4.2 ui_nowplaying.go / ui_stage.go / ui_analysis.go
// / ui_queue.go / ui_comment_drawer.go 的移植，AGPL-3.0）。
//
// 五个页签：歌词 / 律动 / 分析 / 待播清单 / 选歌；右侧评论抽屉可与歌词、分析
// 并存。背景是八景 shader（见 backdrop.go），从播放栏展开、收回。控件在指针
// 离开或静止后收拢（npCalm）。
//
// 依赖方向 ui → player：分析页直接读 player 的 PCM 旁路分析（player/analysis.go）。

import (
	"context"
	"strings"
	"time"

	"github.com/egoist/mygo/ui"

	"probe/domain"
	"probe/player"
)

// 页签下标。
const (
	npTabLyrics = iota
	npTabStage
	npTabAnalysis
	npTabQueue
	npTabWall
)

// npTabs 是五个页签。
var npTabs = []string{"歌词", "律动", "分析", "待播清单", "选歌"}

// 律动页风格（0流光 1云阶 2倾诉）。
var npStageStyles = []string{"流光", "云阶", "倾诉"}

// npFallbackGradient 返回无 GPU 时的两段深色渐层（由封面色派生）。
func npFallbackGradient(accent ui.Color) (top, foot ui.Color) {
	h, s, _ := hsv(float64(accent.R)/255, float64(accent.G)/255, float64(accent.B)/255)
	if s > 0.12 {
		s = min(max(s*1.2, 0.4), 0.6)
	}
	return hsvColor(h, s, 0.28), hsvColor(h, s, 0.12)
}

// npAccent 是当前曲目主色；没有封面时退回中性深色。
func (s *Shell) npAccent() ui.Color {
	base := ui.Hex("#2c2c30")
	if s.hasPlaying && s.covers != nil {
		if c, ok := s.covers.accent(s.nowPlaying.CoverURL); ok {
			return c
		}
	}
	return base
}

func (s *Shell) toggleNowPlaying() {
	if !s.hasPlaying {
		s.notice = "先播放一首歌，再打开播放页"
		s.refresh()
		return
	}
	s.npOpen = !s.npOpen
	if s.npOpen {
		s.npClosing = false
		s.npLastFrame = time.Time{}
		s.npLyricAt = -999
		s.npCountsSong = ""
	}
	s.refresh()
}

func (s *Shell) closeNowPlaying() {
	if !s.npOpen || s.npClosing {
		return
	}
	s.barragePanel = false
	s.barrageClearFlights()
	// 收起播放页即释放动态封面/KTV 背景视频，避免后台继续解码循环。
	s.closeNpVideos()
	if motionEnabled {
		s.npClosing = true
		s.refresh()
		return
	}
	s.npOpen = false
	player.SetAnalyzing(false)
	s.refresh()
}

// setNpTab 切到第 i 个页签；离开分析页时关闭分析测量。
func (s *Shell) setNpTab(i int) {
	if i < 0 || i >= len(npTabs) {
		return
	}
	s.npTab = i
	if i != npTabAnalysis {
		player.SetAnalyzing(false)
	}
	s.refresh()
}

// playerDuration 只读当前时长；nil player 返回 0。
func (s *Shell) playerDuration() time.Duration {
	if s.player == nil {
		return 0
	}
	return s.player.Duration()
}

// npPlaying 报告是否在播放。
func (s *Shell) npPlaying() bool { return s.player != nil && s.player.Playing() }

// npStepBackdrop 推进背景漂移（播放时）并更新低频。
func (s *Shell) npStepBackdrop(c *ui.Context, accent ui.Color) {
	now := c.Now()
	playing := s.npPlaying()
	if !s.npLastFrame.IsZero() && playing {
		dt := now.Sub(s.npLastFrame).Seconds()
		if dt > 0 && dt < 0.5 {
			s.npDrift += dt
		}
	}
	s.npLastFrame = now
	// 低频驱动场景呼吸；没有分析数据就慢慢平复。
	target := float32(0)
	if an, ok := s.npAnalysis(); ok {
		target = an.Low
		for _, v := range an.L[:6] {
			target = max(target, v)
		}
	}
	s.npBass += (target - s.npBass) * 0.2
}

// npAnalysis 读当前曲目的分析（若 player 支持且已测量）。
func (s *Shell) npAnalysis() (player.Analysis, bool) {
	if a, ok := s.player.(interface {
		Analysis() (player.Analysis, bool)
	}); ok {
		return a.Analysis()
	}
	return player.Analysis{}, false
}

// npAnalyzer 返回分析读法接口；*player.Player 天然满足。
func (s *Shell) npAnalyzer() (npAnalyzer, bool) {
	a, ok := s.player.(npAnalyzer)
	return a, ok
}

// npEnsureCounts 拉当前曲目的收藏态与收藏/评论数（每首一次）。
func (s *Shell) npEnsureCounts() {
	if !s.hasPlaying {
		return
	}
	id := s.nowPlaying.ID
	if s.npCountsSong == id {
		return
	}
	s.npCountsSong = id
	if s.deps.FavoriteState == nil && s.deps.FavoriteCount == nil && s.deps.CommentCount == nil {
		s.npLiked, s.npFavKnown = false, false
		return
	}
	s.npCountsGen++
	gen := s.npCountsGen
	song := s.nowPlaying
	mixID, _ := parseMixSongID(song.ID)
	favState, favCount, cCount := s.deps.FavoriteState, s.deps.FavoriteCount, s.deps.CommentCount
	go func() {
		liked, known := false, false
		if favState != nil {
			if l, k, err := favState(context.Background(), song); err == nil {
				liked, known = l, k
			}
		}
		var fc, cc uint64
		if favCount != nil && mixID != 0 {
			if v, err := favCount(context.Background(), mixID); err == nil {
				fc = v
			}
		}
		if cCount != nil && song.Hash != "" {
			if v, err := cCount(context.Background(), song.Hash); err == nil {
				cc = v
			}
		}
		s.update(func() {
			if gen != s.npCountsGen {
				return
			}
			s.npLiked, s.npFavKnown = liked, known
			s.npFavCount, s.npCommentCnt = fc, cc
			s.npCountsAt = time.Now()
		})
	}()
}

// npToggleFavorite 切换红心（写默认收藏歌单）。
func (s *Shell) npToggleFavorite() {
	if s.npFavBusy {
		return
	}
	if !s.loggedIn {
		s.notice = "登录后才能收藏"
		s.refresh()
		return
	}
	toggle := s.deps.ToggleFavorite
	if toggle == nil {
		s.notice = "未接入收藏服务"
		s.refresh()
		return
	}
	song := s.nowPlaying
	s.npFavBusy = true
	go func() {
		liked, err := toggle(context.Background(), song)
		s.update(func() {
			s.npFavBusy = false
			if err != nil {
				s.notice = "收藏操作失败：" + s.briefReason(err)
				s.refresh()
				return
			}
			s.npLiked = liked
			if liked {
				s.npFavCount++
			} else if s.npFavCount > 0 {
				s.npFavCount--
			}
			s.refresh()
		})
	}()
}

// npDislike 只在私人 FM 曲目上「不喜欢」（走现有 FM garbage 链路）。
func (s *Shell) npDislike() {
	if s.deps.PersonalFMGarbage == nil || !s.hasPlaying {
		return
	}
	idx := -1
	for i := range s.fmTracks {
		if s.fmTracks[i].Song.ID == s.nowPlaying.ID {
			idx = i
			break
		}
	}
	if idx < 0 {
		s.notice = "「不喜欢」只对私人 FM 曲目可用"
		s.refresh()
		return
	}
	track := s.fmTracks[idx]
	var playtimeMS uint64
	if s.player != nil {
		if pos := s.player.Position(); pos > 0 {
			playtimeMS = uint64(pos.Milliseconds())
		}
	}
	garbage := s.deps.PersonalFMGarbage
	go func() {
		err := garbage(context.Background(), track, playtimeMS)
		s.update(func() {
			if err != nil {
				s.notice = "操作失败：" + s.briefReason(err)
			} else {
				s.notice = "已标记不喜欢"
				s.nextSong()
			}
			s.refresh()
		})
	}()
}

func joinArtists(artists []domain.ArtistRef) string {
	names := make([]string, 0, len(artists))
	for _, a := range artists {
		if strings.TrimSpace(a.Name) != "" {
			names = append(names, a.Name)
		}
	}
	return strings.Join(names, " / ")
}
