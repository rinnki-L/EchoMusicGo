//go:build gpuscreen_home

package ui

// 真窗 GPU 截图：新版「为你推荐」首页 / 侧栏 / 搜索结果 / 账户菜单 /
// 每日推荐 / 排行榜 / 我的主页，在真实 KDE Wayland 窗口、2x DPI 下渲染成
// 2200×1440 PNG。仅 -tags gpuscreen_home 手工运行，不进 CI。
//
// 用法：
//   ECHO_HOME_FRAMES=/tmp/opencode/home-gpu \
//     go test -tags gpuscreen_home ./ui -run TestHomeGPUFrames -count=1

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	mygo "github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"

	"probe/api/playlistcard"
	"probe/api/rankcatalog"
	"probe/domain"
)

func TestHomeGPUFrames(t *testing.T) {}

func homeDemoSongs() []domain.SearchSong {
	names := []string{"晴天", "七里香", "夜曲", "稻香", "告白气球", "半岛铁盒",
		"简单爱", "以父之名", "菊花台", "青花瓷", "东风破", "发如雪"}
	out := make([]domain.SearchSong, 0, len(names))
	for i, n := range names {
		out = append(out, domain.SearchSong{SongSummary: domain.SongSummary{
			ID: fmt.Sprintf("%d", 1000+i), Hash: "a1b2c3d4e5f60718293a4b5c6d7e8f90",
			Title: n, AlbumID: "222", CoverURL: fmt.Sprintf("file:///tmp/opencode/home-covers/c%d.png", i%8+1),
			Artists:    []domain.ArtistRef{{Name: "周杰伦"}},
			DurationMS: func() *uint64 { v := uint64(225000); return &v }(),
		}})
	}
	return out
}

func homeDemoShell() *Shell {
	s := NewShell(ShellDeps{
		Update: func(fn func()) { fn() },
		// 非 nil 让侧栏「我的歌单 / 收藏的歌单」两组真正渲染（截图用假数据）。
		MyPlaylists:    func(ctx context.Context) ([]PlaylistRow, error) { return nil, nil },
		PersonalFMNext: func(ctx context.Context) ([]FMTrack, error) { return nil, nil },
		FetchCover: func(ctx context.Context, url string) ([]byte, error) {
			return os.ReadFile(strings.TrimPrefix(url, "file://"))
		},
	})
	songs := homeDemoSongs()
	s.loggedIn = true
	s.nickname = "里昂"
	s.accountState = stateLoaded
	s.accountInfo = &AccountInfo{
		Nickname:  "里昂",
		Biography: "喜欢在深夜听周杰伦。",
		Badge:     "VIP",
		Facts: []AccountFact{
			{Label: "听歌", Value: "12345 首"},
			{Label: "等级", Value: "LV.8"},
		},
	}
	s.daily = mapRows(songs[:6])
	s.dailyState = stateLoaded
	s.homeRows = mapRows(songs[:8])
	s.homeState = stateLoaded
	s.newSongs = mapRows(songs)
	s.newSongState = stateLoaded
	s.styleRows = mapRows(songs[:8])
	s.styleState = stateLoaded
	s.styleGroups = []StyleTagGroupRow{
		{Name: "流派", Tags: []StyleTagRow{
			{ID: "1", Name: "流行", Selected: true}, {ID: "2", Name: "摇滚"}, {ID: "3", Name: "电子"},
		}},
		{Name: "心情", Tags: []StyleTagRow{{ID: "4", Name: "治愈"}, {ID: "5", Name: "燃"}}},
	}
	rankTitles := []string{"飙升榜", "新歌榜", "热歌榜", "原创榜", "说唱榜", "国风榜"}
	for i, title := range rankTitles {
		id := uint64(100 + i)
		s.ranks = append(s.ranks, rankcatalog.Rank{ID: &id, Title: title, UpdateFrequency: "每日更新",
			CoverURL: fmt.Sprintf("file:///tmp/opencode/home-covers/c%d.png", i%8+1)})
	}
	s.rankState = stateLoaded
	for i := 0; i < 8; i++ {
		count := uint64(23456 * (i + 1))
		s.topCards = append(s.topCards, playlistcard.PlaylistCard{
			ID: fmt.Sprintf("top-%d", i), Title: fmt.Sprintf("热歌推荐 %d", i), Creator: "小编",
			CoverURL: fmt.Sprintf("file:///tmp/opencode/home-covers/c%d.png", i%8+1),
			Metadata: playlistcard.PlaylistMetadata{PlayCount: &count},
		})
	}
	s.topState = stateLoaded
	s.deckHints = deckHints // 截图不跑首次自动抬卡提示，避免半透明层次
	s.fmTracks = []FMTrack{{Song: songs[0], Headline: "因为你常听周杰伦"}}
	s.fmIndex = 0
	s.fmState = stateLoaded
	s.rankPreviewFor = s.rankGen
	s.rankPreview = make(map[uint64][]SearchRow)
	s.rankPreviewState = make(map[uint64]searchState)
	s.rankPreviewErr = make(map[uint64]string)
	for i := range s.ranks {
		id := uint64(100 + i)
		s.rankPreview[id] = mapRows(songs[i%len(songs) : i%len(songs)+3])
		s.rankPreviewState[id] = stateLoaded
	}
	for i := 0; i < 30; i++ {
		s.editorCards = append(s.editorCards, playlistcard.PlaylistCard{
			ID: fmt.Sprintf("ed-%d", i), Title: fmt.Sprintf("编辑精选 %d", i), Creator: "编辑",
			CoverURL: fmt.Sprintf("file:///tmp/opencode/home-covers/c%d.png", (i+3)%8+1),
		})
	}
	s.editorState = stateLoaded
	s.newAlbumRegions = []NewAlbumRegionRow{{Key: "chn"}, {Key: "eur"}, {Key: "jpn"}, {Key: "kor"}}
	for ri := range s.newAlbumRegions {
		for i := 0; i < 10; i++ {
			s.newAlbumRegions[ri].Cards = append(s.newAlbumRegions[ri].Cards, NewAlbumCardRow{
				AlbumID: uint64(9000 + ri*10 + i), Title: fmt.Sprintf("新碟 %d-%d", ri, i), Creator: "歌手",
				CoverURL: fmt.Sprintf("file:///tmp/opencode/home-covers/c%d.png", (i+ri)%8+1),
			})
		}
	}
	s.newAlbumState = stateLoaded
	s.playlists = []PlaylistRow{
		{CloudListID: 1, Title: "我喜欢的音乐", Kind: "owned", SongCount: 128},
		{CloudListID: 2, Title: "深夜循环", Kind: "owned", SongCount: 42},
		{CloudListID: 3, Title: "周杰伦合集", Kind: "collected", SongCount: 87},
		{CloudListID: 4, Title: "华语经典", Kind: "collected", SongCount: 61},
	}
	s.libraryState = stateLoaded
	s.searchKeyword = "周杰伦"
	s.query = "周杰伦"
	s.results = mapRows(songs)
	s.searchState = stateLoaded
	s.searchCommitted = true
	s.discoveryStarted = true
	return s
}

func TestMain(m *testing.M) {
	dir := os.Getenv("ECHO_HOME_FRAMES")
	if dir == "" {
		os.Exit(m.Run())
	}
	if err := os.MkdirAll(dir, 0755); err != nil {
		fmt.Println("mkdir:", err)
		os.Exit(1)
	}
	mygo.App.WhenReady(func() {
		s := homeDemoShell()
		w := mygo.NewWindow(mygo.WindowOptions{
			Title:          "EchoMusic home",
			Width:          1100,
			Height:         720,
			UseContentSize: true,
			Frameless:      true,
			Content:        ui.View(ShellView(s)),
		})
		w.SetContentSize(1100, 720)
		go func() {
			time.Sleep(1400 * time.Millisecond)
			shot := func(name string, apply func()) {
				path := filepath.Join(dir, "home-"+name+".png")
				if _, err := os.Stat(path); err == nil {
					return
				}
				w.Update(func() { apply() })
				time.Sleep(700 * time.Millisecond)
				png, err := w.CapturePage()
				if err != nil {
					fmt.Println("capture", name, err)
					return
				}
				if err := os.WriteFile(path, png, 0644); err != nil {
					fmt.Println("write", name, err)
					return
				}
				fmt.Println("wrote", path, len(png))
			}
			shot("01-home", func() { s.page = pageHome; s.menu.open = false })
			shot("07-deck-pick", func() {
				s.deck.front = deckPick
				s.deck.flipping, s.deck.pulling = false, false
			})
			shot("08-deck-charts", func() {
				s.deck.front = deckCharts
				s.deck.flipping, s.deck.pulling = false, false
			})
			shot("09-deck-fm", func() {
				s.deck.front = deckFM
				s.deck.flipping, s.deck.pulling = false, false
			})
			shot("10-home-full", func() {
				s.deck.front = deckDaily
				w.SetContentSize(1100, 1400)
			})
			shot("14-tracks", func() {
				s.page = pageTracks
				s.tracksKind, s.tracksTitle, s.tracksSubtitle = "榜单", "飙升榜", "每日更新"
				s.tracksCover = "file:///tmp/opencode/home-covers/c1.png"
				s.tracksRows = s.homeRows
				s.tracksState = stateLoaded
				w.SetContentSize(1100, 720)
			})
			shot("15-playlist", func() {
				s.page = pagePlaylist
				s.detailRow = PlaylistRow{CloudListID: 1, Title: "我喜欢的音乐", Kind: "owned", SongCount: len(s.homeRows),
					CoverURL: "file:///tmp/opencode/home-covers/c2.png"}
				s.detailTracks = s.homeRows
				s.detailState = stateLoaded
				s.detailList = ui.ListState{}
				w.SetContentSize(1100, 720)
			})
			shot("13-personal-fm", func() {
				s.page = pagePersonalFM
				s.fmState = stateLoaded
				s.fmIndex = 0
				w.SetContentSize(1100, 720)
			})
			shot("12-sections", func() {
				s.page = pageHome
				s.deck.front = deckDaily
				w.SetContentSize(1100, 2600)
			})
			w.SetContentSize(1100, 1400)
			w.SetContentSize(1100, 720)
			shot("02-search-results", func() { s.page = pageSearch; s.menu.open = false })
			shot("03-account-menu", func() {
				s.page = pageHome
				s.menu = cloudyMenuState{open: true, x: 24, y: 470, items: []cloudyMenuItem{
					{Label: "我的主页", Icon: iconUser},
					{Label: "设置", Icon: iconSettings},
					{Label: "退出登录", Icon: iconClose, Danger: true},
				}}
			})
			shot("04-daily", func() { s.menu.open = false; s.page = pageDaily })
			shot("05-charts", func() { s.page = pageCharts })
			shot("06-profile", func() { s.page = pageProfile })
			// 风格推荐区块单独一屏：把其它区块清空，让风格网格靠近页首、720 高内可见。
			shot("11-style", func() {
				s.page = pageHome
				s.deck.front = deckDaily
				// 清空其它区块（含 deck 各页的数据），让风格网格尽量靠上。
				s.daily, s.dailyState = nil, stateEmpty
				s.homeRows, s.homeState = nil, stateEmpty
				s.ranks, s.rankState = nil, stateEmpty
				s.topState = stateEmpty
				s.editorState = stateEmpty
				s.newSongState = stateEmpty
				s.newAlbumState = stateEmpty
				s.loggedIn = false
				s.styleState = stateLoaded
				// 各空区块仍各占一行标题+说明，风格区在底部；加高窗口让它完整可见。
				w.SetContentSize(1100, 1300)
			})
			mygo.App.Quit()
		}()
	})
	if err := mygo.App.Run(); err != nil {
		fmt.Println("run:", err)
	}
	os.Exit(0)
}
