package ui

// item4：歌手页「资料章节 / 听众画像 / 合作歌手 / 听歌足迹 / 热词找歌」区块。
// 数据来自 artist_info / artist_author / artist_memory / artist_song_hotword(_songs)。

import (
	"context"
	"fmt"
	"log"
	"strings"

	"github.com/egoist/mygo/ui"

	"probe/domain"
)

// ensureArtistExtra 在歌手变化时拉一次资料增强（懒加载，每帧调用）。
func (s *Shell) ensureArtistExtra() {
	artistID := s.artistID
	if artistID == 0 || s.artistExtraFor == artistID {
		return
	}
	s.artistExtraFor = artistID
	s.artistExtra = nil
	s.artistHotwordActive = ""
	if s.deps.ArtistProfileExtra == nil {
		s.artistExtraState = stateUnavailable
		s.artistExtraErr = "未接入歌手资料增强服务"
		return
	}
	s.artistExtraGen++
	gen := s.artistExtraGen
	s.artistExtraState = stateLoading
	s.artistExtraErr = ""
	fetch := s.deps.ArtistProfileExtra
	go func() {
		extra, err := fetch(context.Background(), artistID)
		s.update(func() { s.applyArtistExtra(gen, extra, err) })
	}()
}

func (s *Shell) applyArtistExtra(gen uint64, extra *ArtistProfileExtra, err error) {
	if gen != s.artistExtraGen {
		return
	}
	if err != nil {
		log.Printf("ui: 歌手资料增强加载失败: %v", err)
		s.artistExtraState = stateError
		s.artistExtraErr = s.briefReason(err)
		return
	}
	if extra == nil {
		s.artistExtraState = stateEmpty
		s.artistExtraErr = ""
		return
	}
	s.artistExtra = extra
	s.artistExtraState = stateLoaded
}

// ensureHotwordSongs 拉某热词下的歌曲（点击热词触发）。
func (s *Shell) ensureHotwordSongs(word string) {
	if s.deps.ArtistHotwordSongs == nil || s.artistID == 0 {
		return
	}
	if s.artistHotwordState == nil {
		s.artistHotwordState = map[string]searchState{}
		s.artistHotwordErr = map[string]string{}
		s.artistHotwordSongs = map[string][]domain.SearchSong{}
	}
	s.artistHotwordActive = word
	if s.artistHotwordState[word] == stateLoading || s.artistHotwordState[word] == stateLoaded {
		return
	}
	s.artistHotwordState[word] = stateLoading
	s.artistHotwordErr[word] = ""
	artistID := s.artistID
	fetch := s.deps.ArtistHotwordSongs
	go func() {
		songs, err := fetch(context.Background(), artistID, word)
		s.update(func() {
			if err != nil {
				log.Printf("ui: 热词找歌失败: %v", err)
				s.artistHotwordState[word] = stateError
				s.artistHotwordErr[word] = s.briefReason(err)
				return
			}
			if len(songs) == 0 {
				s.artistHotwordState[word] = stateEmpty
				return
			}
			s.artistHotwordSongs[word] = songs
			s.artistHotwordState[word] = stateLoaded
		})
	}()
}

// artistExtraSections 画歌手资料增强；未接入时整块省略，三态齐全。
func (s *Shell) artistExtraSections(c *ui.Context, t *ui.Theme) {
	if s.deps.ArtistProfileExtra == nil {
		return
	}
	switch s.artistExtraState {
	case stateLoading, stateIdle:
		cloudySkeletonRowsLabeled(c, pageShimmer(c), 3, "歌手资料加载中…")
		return
	}
	if stateView(c, s.artistExtraState, s.artistExtraErr,
		"这位歌手暂时没有更多资料", stateViewText{
			loading:     "歌手资料加载中…",
			errorMsg:    "歌手资料加载失败：" + s.artistExtraErr,
			unavailable: s.artistExtraErr,
		}) {
		return
	}
	extra := s.artistExtra
	if extra == nil {
		return
	}

	if len(extra.Sections) > 0 {
		ui.Column(c).FillWidth().Gap(6).Children(func() {
			cloudySectionTitle(c, "歌手简介")
			for _, sec := range extra.Sections {
				if strings.TrimSpace(sec.Title) != "" {
					ui.Text(c, sec.Title).FontSize(14).Bold().Padding(2, 0)
				}
				ui.Text(c, sec.Content).FontSize(13).TextColor(t.TextMuted).Wrap()
			}
		})
	}

	// 听众画像 / 作品数。
	if len(extra.Listeners) > 0 || extra.Songs != nil || extra.Albums != nil || extra.Videos != nil {
		ui.Column(c).FillWidth().Gap(6).Children(func() {
			cloudySectionTitle(c, "听众与作品")
			parts := make([]string, 0, 4)
			if extra.Songs != nil {
				parts = append(parts, fmt.Sprintf("歌曲 %d", *extra.Songs))
			}
			if extra.Albums != nil {
				parts = append(parts, fmt.Sprintf("专辑 %d", *extra.Albums))
			}
			if extra.Videos != nil {
				parts = append(parts, fmt.Sprintf("MV %d", *extra.Videos))
			}
			if len(parts) > 0 {
				ui.Text(c, strings.Join(parts, " · ")).FontSize(13).TextColor(t.TextMuted)
			}
			for _, l := range extra.Listeners {
				line := l.Label
				if l.Count != nil {
					line += fmt.Sprintf("：%d", *l.Count)
				}
				ui.Text(c, line).FontSize(12.5).TextColor(t.TextMuted)
			}
		})
	}

	if len(extra.Collaborators) > 0 {
		ui.Column(c).FillWidth().Gap(6).Children(func() {
			cloudySectionTitle(c, "合作歌手")
			cloudyCard(c, func() {
				for i, p := range extra.Collaborators {
					line := p.Name
					if p.Role != "" {
						line += " · " + p.Role
					}
					if p.Songs != nil {
						line += fmt.Sprintf(" · 合作 %d 首", *p.Songs)
					}
					cloudyInfoRow(c, line, "", i == 0)
				}
			})
		})
	}

	if m := extra.Memory; m != nil && (m.Plays != nil || m.FollowDays != nil) {
		ui.Column(c).FillWidth().Gap(6).Children(func() {
			cloudySectionTitle(c, "听歌足迹")
			cloudyCard(c, func() {
				first := true
				row := func(label, value string) {
					if value == "" {
						return
					}
					cloudyInfoRow(c, label, value, first)
					first = false
				}
				if m.Plays != nil {
					row("累计播放", fmt.Sprintf("%d 次", *m.Plays))
				}
				if m.Duration != nil {
					row("累计时长", fmt.Sprintf("%d 分钟", *m.Duration))
				}
				if m.FollowDays != nil {
					row("关注", fmt.Sprintf("%d 天", *m.FollowDays))
				}
				row("首次听", m.FirstListen)
			})
		})
	}

	if len(extra.Hotwords) > 0 {
		ui.Column(c).FillWidth().Gap(6).Children(func() {
			cloudySectionTitle(c, "热词找歌")
			ui.Row(c).FillWidth().Wrap().Gap(8).Children(func() {
				for _, h := range extra.Hotwords {
					word := h.Word
					label := word
					if h.Frequency != nil {
						label = fmt.Sprintf("%s · %d", word, *h.Frequency)
					}
					bg := t.SurfaceHover
					if s.artistHotwordActive == word {
						bg = t.Accent
					}
					if pillButton(c, nil, label, bg, t.Text).Clicked() {
						s.ensureHotwordSongs(word)
					}
				}
			})
			s.artistHotwordResult(c, t)
		})
	}

	if len(extra.Failures) > 0 {
		ui.Text(c, "部分资料不可用："+strings.Join(extra.Failures, "；")).
			FontSize(12).TextColor(t.TextMuted).Wrap()
	}
}

// artistHotwordResult 画当前热词的歌曲结果（三态）。
func (s *Shell) artistHotwordResult(c *ui.Context, t *ui.Theme) {
	word := s.artistHotwordActive
	if word == "" {
		return
	}
	state := s.artistHotwordState[word]
	if state == stateLoading || state == stateIdle {
		cloudySkeletonRowsLabeled(c, pageShimmer(c), 3, "热词歌曲加载中…")
		return
	}
	if stateView(c, state, s.artistHotwordErr[word], "这个热词没有找到歌曲", stateViewText{
		loading: "热词歌曲加载中…", errorMsg: "热词找歌失败：" + s.artistHotwordErr[word],
		unavailable: s.artistHotwordErr[word],
	}) {
		return
	}
	for _, song := range s.artistHotwordSongs[word] {
		names := make([]string, 0, len(song.Artists))
		for _, a := range song.Artists {
			if a.Name != "" {
				names = append(names, a.Name)
			}
		}
		line := song.Title
		if len(names) > 0 {
			line += " · " + strings.Join(names, "、")
		}
		ui.Text(c, line).FontSize(13).TextColor(t.TextMuted).Padding(4, 0).MaxLines(1)
	}
}
