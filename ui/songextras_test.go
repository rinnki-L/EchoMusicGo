package ui

import (
	"testing"
	"time"

	"github.com/egoist/mygo/ui"

	"probe/domain"
)

func TestSongQualityBadgesRender(t *testing.T) {
	s := newTestShell(ShellDeps{})
	s.xQualityState = stateLoaded
	s.xQuality = &SongQualityView{Badges: []QualityBadge{
		{Label: "无损", Available: true},
		{Label: "Hi-Res", Available: false},
	}}
	tt := ui.NewTester(func(c *ui.Context) { s.songQualityBadges(c, c.Theme()) }, 600, 120)
	tt.Frame()
	if !tt.HasText("音质") || !tt.HasText("无损") || !tt.HasText("Hi-Res") {
		t.Fatal("音质徽标未渲染")
	}
}

func TestSongClimaxLineAndMarkers(t *testing.T) {
	s := newTestShell(ShellDeps{})
	s.extrasGen = 1
	s.applySongClimax(1, &SongClimaxView{StartMS: 30000, EndMS: 60000}, nil)
	if s.xClimaxState != stateLoaded {
		t.Fatalf("climax state=%v", s.xClimaxState)
	}
	if s.seek.climaxStart != 30*time.Second || s.seek.climaxEnd != 60*time.Second {
		t.Fatalf("seek 高潮标记=%v-%v", s.seek.climaxStart, s.seek.climaxEnd)
	}
	tt := ui.NewTester(func(c *ui.Context) { s.songClimaxLine(c, c.Theme()) }, 600, 120)
	tt.Frame()
	if !tt.HasText("高潮段") {
		t.Fatal("高潮段文字未渲染")
	}
}

func TestSongRankingDetailSection(t *testing.T) {
	s := newTestShell(ShellDeps{})
	top := uint64(3)
	cnt := uint64(12)
	s.xRankingState = stateLoaded
	s.xRanking = &SongRankingDetailView{Rows: []SongRankingDetailRow{
		{Name: "飙升榜", PlatformName: "酷狗", TopRanking: &top, Count: &cnt},
	}}
	tt := ui.NewTester(func(c *ui.Context) { s.songRankingDetailSection(c, c.Theme()) }, 700, 240)
	tt.Frame()
	if !tt.HasText("上榜详情") || !tt.HasText("飙升榜") {
		t.Fatal("上榜详情未渲染")
	}
}

func TestEnsureSongExtrasResetsPerSong(t *testing.T) {
	s := newTestShell(ShellDeps{}) // 无依赖 → 各块 unavailable
	s.ensureSongExtrasForSong(domain.SearchSong{SongSummary: domain.SongSummary{Hash: "hash", ID: "100", AlbumID: "200"}})
	if s.xQualityState != stateUnavailable || s.xClimaxState != stateUnavailable {
		t.Fatalf("无依赖应为 unavailable: q=%v c=%v", s.xQualityState, s.xClimaxState)
	}
}
