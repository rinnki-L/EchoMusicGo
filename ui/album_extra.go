package ui

// item8：有声书——专辑识别标签（category==2）+ 搜索结果里的「有声书」区块。

import (
	"context"
	"fmt"
	"log"
	"strings"

	"github.com/egoist/mygo/ui"
)

// ensureAlbumExtra 当前专辑变化时拉一次有声书识别信息（懒加载）。
func (s *Shell) ensureAlbumExtra() {
	albumID := s.albumID
	if albumID == 0 || s.albumExtraFor == albumID {
		return
	}
	s.albumExtraFor = albumID
	s.albumExtra = nil
	if s.deps.AlbumAudios == nil {
		s.albumExtraState = stateUnavailable
		s.albumExtraErr = "未接入有声书识别服务"
		return
	}
	s.albumExtraGen++
	gen := s.albumExtraGen
	s.albumExtraState = stateLoading
	s.albumExtraErr = ""
	fetch := s.deps.AlbumAudios
	go func() {
		view, err := fetch(context.Background(), albumID)
		s.update(func() {
			if gen != s.albumExtraGen {
				return
			}
			if err != nil {
				log.Printf("ui: 有声书识别加载失败: %v", err)
				s.albumExtraState = stateError
				s.albumExtraErr = s.briefReason(err)
				return
			}
			s.albumExtra = view
			s.albumExtraState = stateLoaded
		})
	}()
}

// albumAudiobookTag 在有声书专辑的标题旁显示「有声书」标签（非有声书不占位）。
func (s *Shell) albumAudiobookTag(c *ui.Context, t *ui.Theme) {
	if s.albumExtra == nil || !s.albumExtra.Audiobook {
		return
	}
	ui.Row(c).Gap(6).AlignItems(ui.Center).Children(func() {
		ui.Text(c, "有声书").FontSize(11).Bold().TextColor(t.AccentText).
			Padding(2, 8).Background(t.Accent).Radius(6)
		if s.albumExtra.Category != "" {
			ui.Text(c, "分类 "+s.albumExtra.Category).FontSize(12).TextColor(t.TextMuted)
		}
	})
}

// ensureAudiobookSearch 关键词变化时拉一次有声书搜索结果。
func (s *Shell) ensureAudiobookSearch() {
	if s.deps.AudiobookSearch == nil {
		return
	}
	kw := strings.TrimSpace(s.searchKeyword)
	if kw == "" {
		s.abSearchState = stateIdle
		s.abSearchResults = nil
		s.abSearchFor = ""
		return
	}
	if kw == s.abSearchFor {
		return
	}
	s.abSearchFor = kw
	s.abSearchGen++
	gen := s.abSearchGen
	s.abSearchState = stateLoading
	s.abSearchErr = ""
	s.abSearchResults = nil
	fetch := s.deps.AudiobookSearch
	go func() {
		results, err := fetch(context.Background(), kw, 1, 20)
		s.update(func() {
			if gen != s.abSearchGen {
				return
			}
			if err != nil {
				log.Printf("ui: 有声书搜索失败: %v", err)
				s.abSearchState = stateError
				s.abSearchErr = s.briefReason(err)
				return
			}
			if len(results) == 0 {
				s.abSearchState = stateEmpty
				return
			}
			s.abSearchResults = results
			s.abSearchState = stateLoaded
		})
	}()
}

// audiobookSearchSection 在搜索页画「有声书」区块；未接入时省略。
func (s *Shell) audiobookSearchSection(c *ui.Context, t *ui.Theme) {
	if s.deps.AudiobookSearch == nil || strings.TrimSpace(s.searchKeyword) == "" {
		return
	}
	ui.Column(c).FillWidth().Gap(8).Children(func() {
		cloudySectionTitle(c, "有声书")
		switch s.abSearchState {
		case stateLoading, stateIdle:
			cloudySkeletonRowsLabeled(c, pageShimmer(c), 3, "有声书搜索中…")
			return
		}
		if stateView(c, s.abSearchState, s.abSearchErr,
			"没有找到相关有声书", stateViewText{
				loading: "有声书搜索中…", errorMsg: "有声书搜索失败：" + s.abSearchErr,
				unavailable: s.abSearchErr,
			}) {
			return
		}
		cloudyCard(c, func() {
			for _, card := range s.abSearchResults {
				card := card
				line := card.Title
				if card.Creator != "" {
					line += " · " + card.Creator
				}
				if card.SongCount != nil {
					line += fmt.Sprintf(" · %d 集", *card.SongCount)
				}
				if line == "" {
					line = "未知有声书"
				}
				el := ui.Text(c, line).FontSize(13).TextColor(t.TextMuted).Padding(6, 4).MaxLines(1)
				if card.AlbumID != 0 {
					el.TextColor(t.Accent)
					el.OnClick(func() { s.openAlbum(card.AlbumID, card.Title) })
				}
			}
		})
	})
}
