//go:build gpuscreen_searchres

package ui

// 真窗 GPU 截图：搜索结果页在 90 首长列表下的排版。
// 仅 -tags gpuscreen_searchres 手工运行，不进 CI。
//
// 用法：
//   XDG_CONFIG_HOME=/tmp/opencode/echo-cfg-s3 ECHO_SEARCHRES_FRAMES=/tmp/opencode/search-res-after \
//     go test -tags gpuscreen_searchres ./ui -run TestSearchResultsGPUFrames -count=1

import (
	"fmt"
	"os"
	"path/filepath"
	"testing"
	"time"

	mygo "github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"

	"probe/domain"
)

const searchResKeyword = "杀死那个石家庄人"

func searchResSongs() []domain.SearchSong {
	// 90 首：多数命中关键词，夹杂不含命中词的曲目以对比高亮。
	titles := make([]string, 0, 90)
	bases := []string{
		"杀死那个石家庄人",
		"杀死那个石家庄人 (Live)",
		"杀死那个石家庄人 伴奏",
		"秦皇岛",
		"十万嬉皮",
		"揪心的玩笑与漫长的白日梦",
	}
	for i := 0; i < 90; i++ {
		titles = append(titles, fmt.Sprintf("%s", bases[i%len(bases)]))
	}
	songs := make([]domain.SearchSong, 0, len(titles))
	for i, title := range titles {
		ms := uint64(255000 + i*1000)
		album := "万能青年旅店"
		songs = append(songs, domain.SearchSong{SongSummary: domain.SongSummary{
			ID:         fmt.Sprintf("%d", 5000+i),
			Hash:       "a1b2c3d4e5f60718293a4b5c6d7e8f90",
			Title:      title,
			AlbumID:    "222",
			AlbumTitle: &album,
			Artists:    []domain.ArtistRef{{Name: "万能青年旅店"}},
			DurationMS: &ms,
		}})
	}
	return songs
}

func searchResShell() *Shell {
	s := NewShell(ShellDeps{Update: func(fn func()) { fn() }})
	s.loggedIn = true
	s.page = pageSearch
	s.searchStarted = true
	s.query = searchResKeyword
	s.suggestInput = searchResKeyword
	s.suggestPending = ""
	s.searchCommitted = true
	s.searchKeyword = searchResKeyword
	s.searchState = stateLoaded
	s.searchStatus = ""
	s.searchHasMore = true
	s.results = mapRows(searchResSongs())
	return s
}

func TestSearchResultsGPUFrames(t *testing.T) {}

func TestMain(m *testing.M) {
	dir := os.Getenv("ECHO_SEARCHRES_FRAMES")
	if dir == "" {
		os.Exit(m.Run())
	}
	if err := os.MkdirAll(dir, 0755); err != nil {
		fmt.Println("mkdir:", err)
		os.Exit(1)
	}
	mygo.App.WhenReady(func() {
		s := searchResShell()
		w := mygo.NewWindow(mygo.WindowOptions{
			Title:          "搜索结果页",
			Width:          1180,
			Height:         760,
			UseContentSize: true,
			Frameless:      true,
			Content:        ui.View(ShellView(s)),
		})
		w.SetContentSize(1180, 760)
		go func() {
			time.Sleep(1400 * time.Millisecond)
			shot := func(name string, apply func()) {
				path := filepath.Join(dir, name+".png")
				if _, err := os.Stat(path); err == nil {
					return
				}
				w.Update(apply)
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

			// 1. 结果页默认态（90 首长列表）。
			shot("01-results", func() {
				s.sel = shellSelection{}
			})

			// 2. 多选选中态（两首勾选 + 批量操作条）。
			shot("02-selected", func() {
				s.sel = shellSelection{active: true, scope: selectionScopeSearch, chosen: map[int]struct{}{0: {}, 2: {}}}
			})

			mygo.App.Quit()
		}()
	})
	if err := mygo.App.Run(); err != nil {
		fmt.Println("run:", err)
	}
	os.Exit(0)
}
