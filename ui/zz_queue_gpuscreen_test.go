//go:build gpuscreen_queue

package ui

// 真窗 GPU 截图：播放队列抽屉 / 清空确认 / Now Playing 待播清单 /
// 拖动排序结果 / 「下一首播放」插入结果。仅 -tags gpuscreen_queue 手工运行，
// 不进 CI。
//
// 用法：
//   ECHO_QUEUE_FRAMES=/tmp/opencode/queue-gpu \
//     go test -tags gpuscreen_queue ./ui -run TestQueueGPUFrames -count=1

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

func queueDemoSongs() []domain.SearchSong {
	titles := []string{"晴天", "七里香", "夜曲", "稻香", "告白气球", "半岛铁盒", "简单爱", "以父之名"}
	out := make([]domain.SearchSong, 0, len(titles))
	for i, title := range titles {
		out = append(out, domain.SearchSong{SongSummary: domain.SongSummary{
			ID:      fmt.Sprintf("%d", 1000+i),
			Hash:    "a1b2c3d4e5f60718293a4b5c6d7e8f90",
			Title:   title,
			AlbumID: "222",
			Artists: []domain.ArtistRef{{Name: "周杰伦"}},
			DurationMS: func() *uint64 {
				v := uint64(225000)
				return &v
			}(),
		}})
	}
	return out
}

func queueDemoShell() (*Shell, *localQueue) {
	s := NewShell(ShellDeps{
		Update: func(fn func()) { fn() },
		MyPlaylists: func(context.Context) ([]PlaylistRow, error) {
			return []PlaylistRow{
				{CloudListID: 21, Title: "我喜欢的音乐", SongCount: 128, Kind: "owned"},
				{CloudListID: 22, Title: "通勤路上", SongCount: 36, Kind: "owned"},
				{CloudListID: 23, Title: "深夜写码", SongCount: 54, Kind: "owned"},
			}, nil
		},
		PlaylistTracks: func(context.Context, uint64) ([]domain.SearchSong, error) {
			return queueDemoSongs(), nil
		},
	})
	s.loggedIn = true
	s.motionLevel = motionOff
	q := newLocalQueue(queueDemoSongs()...)
	q.SetIndex(2)
	s.queue = q
	s.queue.OnChange(func() {})
	s.nowPlaying, _ = q.Current()
	s.hasPlaying = true
	s.page = pageDiscover
	return s, q
}

func TestQueueGPUFrames(t *testing.T) {
	// 全部截图在 TestMain 里做；这里只作 -run 的锚点。
}

func TestMain(m *testing.M) {
	dir := os.Getenv("ECHO_QUEUE_FRAMES")
	if dir == "" {
		os.Exit(m.Run())
	}
	if err := os.MkdirAll(dir, 0755); err != nil {
		fmt.Println("mkdir:", err)
		os.Exit(1)
	}
	mygo.App.WhenReady(func() {
		s, q := queueDemoShell()
		w := mygo.NewWindow(mygo.WindowOptions{
			Title:          "播放队列编辑",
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
				path := filepath.Join(dir, "queue-"+name+".png")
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

			// 1. 播放栏队列抽屉：当前曲高亮、每行移出、顶部清空。
			shot("01-drawer", func() {
				s.npOpen = false
				s.queueOpen = true
				s.queueClearConfirm = false
				s.notice = ""
			})

			// 2. 清空队列二次确认。
			shot("02-clear-confirm", func() {
				s.queueOpen = true
				s.queueClearConfirm = true
				s.notice = ""
			})

			// 3. Now Playing 待播清单：与抽屉共用同一队列与编辑动作。
			shot("03-np-queue", func() {
				s.queueOpen = false
				s.queueClearConfirm = false
				s.npOpen = true
				s.npTab = npTabQueue
				s.notice = ""
			})

			// 4. 待播清单里的清空确认（同一状态）。
			shot("04-np-clear-confirm", func() {
				s.queueOpen = false
				s.queueClearConfirm = true
				s.npOpen = true
				s.npTab = npTabQueue
				s.notice = ""
			})

			// 5. 拖动排序后的结果态：顺序变化 + 提示。
			shot("05-drag-result", func() {
				s.npOpen = false
				s.queueOpen = true
				s.queueClearConfirm = false
				q.Move([]int{2}, 0) // 当前曲「夜曲」拖到最前
				s.nowPlaying, _ = q.Current()
				s.notice = "已调整播放队列顺序"
			})

			// 7. 添加歌单到播放队列的抽屉。
			shot("07-add-playlist", func() {
				s.queueOpen = false
				s.npOpen = true
				s.npTab = npTabQueue
				s.queueAdding = true
				s.queueClearConfirm = false
				s.notice = ""
			})

			// 8. 空队列：列出我的歌单，点一个整张开始播放。
			shot("08-empty-playlists", func() {
				s.npOpen = true
				s.npTab = npTabQueue
				s.queueAdding = false
				q.Clear()
				s.notice = ""
			})

			// 6. 「下一首播放」插入到当前曲之后（随机/单曲循环下一次强制播放）。
			shot("06-next-insert", func() {
				s.queueOpen = true
				s.queueClearConfirm = false
				inserted := domain.SearchSong{SongSummary: domain.SongSummary{
					ID: "2000", Hash: "ffffffffffffffffffffffffffffffff", Title: "下一首测试曲",
					Artists: []domain.ArtistRef{{Name: "周杰伦"}},
				}}
				q.InsertAfterNext(inserted)
				s.notice = "已插入到下一首播放"
			})

			mygo.App.Quit()
		}()
	})
	if err := mygo.App.Run(); err != nil {
		fmt.Println("run:", err)
	}
	os.Exit(0)
}
