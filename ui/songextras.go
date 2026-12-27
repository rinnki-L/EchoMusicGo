package ui

// 歌曲长尾数据 UI：音质徽标（privilege_lite）、高潮段（song_climax）、上榜详情
// （song_ranking_filter）、歌手图片（images_audio）。四个端点匿名可用；各自独立
// 三态，任一失败不影响其它。数据在切换到当前曲目时按 song key 惰性加载一次。
//
// 依赖方向：ui 只经 ShellDeps 拿 view model，不 import services/api。

import (
	"context"
	"fmt"
	"log"
	"strconv"
	"strings"
	"time"

	"github.com/egoist/mygo/ui"

	"probe/domain"
)

// shellExtras 收纳当前曲目的长尾数据（匿名嵌入，s.extrasXxx 访问）。
type shellExtras struct {
	extrasKey string
	extrasGen uint64

	xQualityState searchState
	xQuality      *SongQualityView
	xQualityErr   string

	xClimaxState searchState
	xClimax      *SongClimaxView
	xClimaxErr   string

	xRankingState searchState
	xRanking      *SongRankingDetailView
	xRankingErr   string

	xImagesState searchState
	xSongImages  []string
	xImagesErr   string
}

// parseSongMixID 把歌曲的展示 ID（MixSongID/album_audio_id）解析成 uint64。
func parseSongMixID(song domain.SearchSong) uint64 {
	id, err := strconv.ParseUint(strings.TrimSpace(song.ID), 10, 64)
	if err != nil {
		return 0
	}
	return id
}

func parseSongAlbumID(song domain.SearchSong) uint64 {
	id, err := strconv.ParseUint(strings.TrimSpace(song.AlbumID), 10, 64)
	if err != nil {
		return 0
	}
	return id
}

// ensureSongExtrasForSong 在当前曲目变化时加载一次长尾数据。同一首歌重复调用
// 直接返回。
func (s *Shell) ensureSongExtrasForSong(song domain.SearchSong) {
	hash := strings.TrimSpace(song.Hash)
	mix := parseSongMixID(song)
	album := parseSongAlbumID(song)
	key := fmt.Sprintf("%s|%d|%d", hash, mix, album)
	if s.extrasKey == key {
		return
	}
	s.extrasKey = key
	s.extrasGen++
	gen := s.extrasGen

	// 复位四项
	s.xQuality, s.xQualityErr = nil, ""
	s.xClimax, s.xClimaxErr = nil, ""
	s.xRanking, s.xRankingErr = nil, ""
	s.xSongImages, s.xImagesErr = nil, ""
	s.seek.climaxStart, s.seek.climaxEnd = 0, 0

	if hash == "" && mix == 0 {
		s.xQualityState, s.xClimaxState, s.xRankingState, s.xImagesState = stateUnavailable, stateUnavailable, stateUnavailable, stateUnavailable
		return
	}

	// 音质徽标（需 hash）
	if s.deps.SongQuality == nil || hash == "" {
		s.xQualityState = stateUnavailable
	} else {
		s.xQualityState = stateLoading
		fetch := s.deps.SongQuality
		go func() {
			v, err := fetch(context.Background(), hash, album)
			s.update(func() { s.applySongQuality(gen, v, err) })
		}()
	}

	// 高潮段（需 hash）
	if s.deps.SongClimax == nil || hash == "" {
		s.xClimaxState = stateUnavailable
	} else {
		s.xClimaxState = stateLoading
		fetch := s.deps.SongClimax
		h := hash
		go func() {
			v, err := fetch(context.Background(), h)
			s.update(func() { s.applySongClimax(gen, v, err) })
		}()
	}

	// 上榜详情（需 mix id）
	if s.deps.SongRankingDetail == nil || mix == 0 {
		s.xRankingState = stateUnavailable
	} else {
		s.xRankingState = stateLoading
		fetch := s.deps.SongRankingDetail
		m := mix
		go func() {
			v, err := fetch(context.Background(), m)
			s.update(func() { s.applySongRankingDetail(gen, v, err) })
		}()
	}

	// 歌手图片（照片墙/头像图源，需 hash）
	if s.deps.ArtistImages == nil || hash == "" {
		s.xImagesState = stateUnavailable
	} else {
		s.xImagesState = stateLoading
		fetch := s.deps.ArtistImages
		h := hash
		m := mix
		go func() {
			imgs, err := fetch(context.Background(), h, m, 8)
			s.update(func() { s.applyArtistImages(gen, imgs, err) })
		}()
	}
}

func (s *Shell) applySongQuality(gen uint64, v *SongQualityView, err error) {
	if gen != s.extrasGen {
		return
	}
	if err != nil {
		log.Printf("ui: 音质权限加载失败: %v", err)
		s.xQualityState = stateError
		s.xQualityErr = s.briefReason(err)
		return
	}
	s.xQuality = v
	if v == nil || len(v.Badges) == 0 {
		s.xQualityState = stateEmpty
		return
	}
	s.xQualityState = stateLoaded
}

func (s *Shell) applySongClimax(gen uint64, v *SongClimaxView, err error) {
	if gen != s.extrasGen {
		return
	}
	if err != nil {
		log.Printf("ui: 高潮段加载失败: %v", err)
		s.xClimaxState = stateError
		s.xClimaxErr = s.briefReason(err)
		return
	}
	if v == nil || v.EndMS <= v.StartMS {
		s.xClimaxState = stateEmpty
		return
	}
	s.xClimax = v
	s.xClimaxState = stateLoaded
	// 把高潮段交给进度条画标记（播放栏/Now Playing 共用同一 scrubState）。
	s.seek.climaxStart = time.Duration(v.StartMS) * time.Millisecond
	s.seek.climaxEnd = time.Duration(v.EndMS) * time.Millisecond
}

func (s *Shell) applySongRankingDetail(gen uint64, v *SongRankingDetailView, err error) {
	if gen != s.extrasGen {
		return
	}
	if err != nil {
		log.Printf("ui: 上榜详情加载失败: %v", err)
		s.xRankingState = stateError
		s.xRankingErr = s.briefReason(err)
		return
	}
	s.xRanking = v
	if v == nil || len(v.Rows) == 0 {
		s.xRankingState = stateEmpty
		return
	}
	s.xRankingState = stateLoaded
}

func (s *Shell) applyArtistImages(gen uint64, imgs []string, err error) {
	if gen != s.extrasGen {
		return
	}
	if err != nil {
		log.Printf("ui: 歌手图片加载失败: %v", err)
		s.xImagesState = stateError
		s.xImagesErr = s.briefReason(err)
		return
	}
	s.xSongImages = imgs
	if len(imgs) == 0 {
		s.xImagesState = stateEmpty
		return
	}
	s.xImagesState = stateLoaded
}

// songQualityBadges 画资料页音质徽标行；无数据时不占位。
func (s *Shell) songQualityBadges(c *ui.Context, t *ui.Theme) {
	if s.xQualityState != stateLoaded || s.xQuality == nil || len(s.xQuality.Badges) == 0 {
		return
	}
	ui.Row(c).FillWidth().Wrap().Gap(6).AlignItems(ui.Center).Children(func() {
		ui.Text(c, "音质").TextColor(t.TextMuted).FontSize(CaptionSize)
		for _, b := range s.xQuality.Badges {
			bg := t.SurfaceHover
			fg := t.TextMuted
			if b.Available {
				bg = t.Accent.Alpha(0.16)
				fg = t.Accent
			}
			ui.Text(c, b.Label).FontSize(CaptionSize).FontWeight(600).
				TextColor(fg).Padding(8, 3).Radius(ControlRadius).Background(bg)
		}
	})
}

// songClimaxLine 画资料页的高潮段文字行；没有数据时不占位。
func (s *Shell) songClimaxLine(c *ui.Context, t *ui.Theme) {
	if s.xClimaxState != stateLoaded || s.xClimax == nil {
		return
	}
	start := time.Duration(s.xClimax.StartMS) * time.Millisecond
	end := time.Duration(s.xClimax.EndMS) * time.Millisecond
	ui.Text(c, "高潮段： "+formatClock(start)+" – "+formatClock(end)).
		TextColor(t.TextMuted).FontSize(CaptionSize)
}

// songRankingDetailSection 画上榜详情（song_ranking_filter）。
func (s *Shell) songRankingDetailSection(c *ui.Context, t *ui.Theme) {
	if s.xRankingState != stateLoaded || s.xRanking == nil || len(s.xRanking.Rows) == 0 {
		return
	}
	ui.Column(c).FillWidth().Gap(8).Children(func() {
		cloudySectionTitle(c, "上榜详情")
		cloudyCard(c, func() {
			for i, row := range s.xRanking.Rows {
				line := strings.TrimSpace(row.Name)
				if line == "" {
					line = strings.TrimSpace(row.PlatformName)
				}
				if line == "" {
					line = "榜单"
				}
				if p := strings.TrimSpace(row.PlatformName); p != "" && p != line {
					line += " · " + p
				}
				if row.TopRanking != nil {
					line += fmt.Sprintf(" · 最高第 %d 名", *row.TopRanking)
				}
				if row.Count != nil && *row.Count > 0 {
					line += fmt.Sprintf(" · 上榜 %d 次", *row.Count)
				}
				if i > 0 {
					ui.Box(c).FillWidth().Height(1).Background(t.Border)
				}
				ui.Text(c, line).FontSize(13.5).TextColor(t.TextMuted).Wrap().Padding(10, 0)
			}
		})
	})
}
