//go:build gpuscreen_selection

package ui

// 真窗 GPU 截图：歌曲列表多选操作条 / 加入歌单弹窗 / 自建歌单拖拽排序
// 在真实 KDE Wayland 窗口、2x DPI 下渲染成 PNG。仅 -tags gpuscreen_selection
// 手工运行，不进 CI。
//
// 用法：
//   ECHO_SELECTION_FRAMES=/tmp/opencode/selection-gpu \
//     go test -tags gpuscreen_selection ./ui -run TestSelectionGPUFrames -count=1
//
// 批量写操作只改本地演示状态，不发网络请求；真正会改账号的写操作仍按
// docs/architecture/09-manual-checklist.md 由用户在场真网手验。

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"testing"
	"time"

	mygo "github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"

	"probe/domain"
)

func selectionDemoSongs() []SearchRow {
	titles := []string{"晴天", "七里香", "夜曲", "稻香", "告白气球", "半岛铁盒", "简单爱", "以父之名"}
	rows := make([]SearchRow, 0, len(titles))
	for i, title := range titles {
		song := domain.SearchSong{SongSummary: domain.SongSummary{
			ID:      fmt.Sprintf("%d", 1000+i),
			Hash:    "a1b2c3d4e5f60718293a4b5c6d7e8f90",
			Title:   title,
			AlbumID: "222",
			Artists: []domain.ArtistRef{{Name: "周杰伦"}},
			DurationMS: func() *uint64 {
				v := uint64(225000)
				return &v
			}(),
		}}
		rows = append(rows, rowOfSong(song))
	}
	return rows
}

func selectionDemoShell() *Shell {
	s := NewShell(ShellDeps{Update: func(fn func()) { fn() }})
	s.loggedIn = true
	s.sidebarCollapsed = false
	s.playlists = []PlaylistRow{
		{CloudListID: 11, Title: "通勤路上", Kind: "owned", SongCount: 8},
		{CloudListID: 12, Title: "深夜写码", Kind: "owned", SongCount: 23},
		{CloudListID: 13, Title: "收藏合集", Kind: "collected", SongCount: 120},
	}
	s.page = pagePlaylist
	s.detailRow = PlaylistRow{CloudListID: 11, Title: "通勤路上", Kind: "owned", Revision: 5, SortIndex: 2, SongCount: 8}
	s.detailTracks = selectionDemoSongs()
	s.detailFiles = []uint64{101, 102, 103, 104, 105, 106, 107, 108}
	s.detailRevision = 9
	s.detailState = stateLoaded
	// 截图用假依赖：只让操作条/弹窗把完整入口画出来，不发任何网络请求。
	s.deps.MyPlaylists = func(context.Context) ([]PlaylistRow, error) {
		return s.playlists, nil
	}
	s.deps.SetFavoriteBatch = func(context.Context, []domain.SearchSong, bool) (int, error) { return 0, nil }
	s.deps.AddPlaylistTracks = func(context.Context, uint64, []domain.SearchSong) error { return nil }
	s.deps.RemovePlaylistTracks = func(context.Context, uint64, []uint64) error { return nil }
	s.deps.SortPlaylistTracks = func(context.Context, uint64, uint64, []uint64) error { return nil }
	return s
}

func selectionDemoSelected(s *Shell, idx ...int) {
	s.sel = shellSelection{active: true, scope: selectionScopePlaylist, chosen: make(map[int]struct{})}
	for _, i := range idx {
		s.sel.chosen[i] = struct{}{}
	}
}

func TestSelectionGPUFrames(t *testing.T) {
	// 全部截图在 TestMain 里做；这里只作 -run 的锚点。
}

func TestMain(m *testing.M) {
	dir := os.Getenv("ECHO_SELECTION_FRAMES")
	if dir == "" {
		os.Exit(m.Run())
	}
	if err := os.MkdirAll(dir, 0755); err != nil {
		fmt.Println("mkdir:", err)
		os.Exit(1)
	}
	mygo.App.WhenReady(func() {
		s := selectionDemoShell()
		w := mygo.NewWindow(mygo.WindowOptions{
			Title:          "列表批量操作与拖拽排序",
			Width:          1180,
			Height:         760,
			UseContentSize: true,
			Frameless:      true,
			Content:        ui.View(ShellView(s)),
		})
		w.SetContentSize(1180, 760)
		go func() {
			time.Sleep(1200 * time.Millisecond)
			shot := func(name string, apply func()) {
				path := filepath.Join(dir, "selection-"+name+".png")
				if _, err := os.Stat(path); err == nil {
					return
				}
				w.Update(apply)
				time.Sleep(600 * time.Millisecond)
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

			// 1. 自建歌单多选操作条：已选 3 首，显示全选/批量动作/退出。
			shot("01-toolbar", func() {
				s.sel = shellSelection{}
				s.page = pagePlaylist
				selectionDemoSelected(s, 0, 2, 4)
				s.notice = ""
			})

			// 2. 加入歌单弹窗：列出可加入的自建歌单（收藏歌单不列）。
			shot("02-playlist-picker", func() {
				selectionDemoSelected(s, 0, 1, 2)
				s.sel.dialog = selectionDialogAddToPlaylist
				s.sel.targetPlaylist = 11
			})

			// 3. 拖动排序入口：非多选时行右侧仍是上移/下移/移出，头部提示
			//    「按住曲目行可拖动排序」。
			shot("03-reorder-affordance", func() {
				s.sel = shellSelection{}
				s.notice = ""
				s.detailTracks = selectionDemoSongs()
			})

			// 4. 拖拽松手提交后的结果态：顺序已按服务端返回值重读，并给出成功提示。
			shot("04-reorder-result", func() {
				rows := selectionDemoSongs()
				reordered := []SearchRow{rows[1], rows[2], rows[0], rows[3], rows[4], rows[5], rows[6], rows[7]}
				s.detailTracks = reordered
				s.detailFiles = []uint64{102, 103, 101, 104, 105, 106, 107, 108}
				s.notice = "调整曲序成功"
				s.sel = shellSelection{}
			})

			// 5. 搜索结果多选：与歌单/专辑共用同一套操作条。
			shot("05-search-toolbar", func() {
				s.sel = shellSelection{}
				s.page = pageSearch
				s.query = "周杰伦"
				s.searchKeyword = "周杰伦"
				s.suggestInput = "周杰伦"
				s.suggestPending = ""
				s.searchStarted = true
				s.searchCommitted = true
				s.searchState = stateLoaded
				s.searchStatus = ""
				s.results = selectionDemoSongs()
				s.sel = shellSelection{active: true, scope: selectionScopeSearch, chosen: map[int]struct{}{0: {}, 3: {}}}
				s.notice = ""
			})

			mygo.App.Quit()
		}()
	})
	if err := mygo.App.Run(); err != nil {
		fmt.Println("run:", err)
	}
	os.Exit(0)
}
