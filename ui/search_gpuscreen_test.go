//go:build gpuscreen_search2

package ui

import (
	"fmt"
	"os"
	"path/filepath"
	"testing"
	"time"

	mygo "github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"
)

func TestSearchGPUFrames(t *testing.T) {}

func searchDemoShell() *Shell {
	s := NewShell(ShellDeps{Update: func(fn func()) { fn() }})
	s.searchStarted = true
	s.searchCommitted = false
	s.query = "晴天"
	s.suggestInput = "晴天"
	s.suggestWords = []string{"晴天", "晴天 周杰伦", "晴天盛大弦乐版", "晴天 伴奏", "晴天有点孤单玩具丢在旁边", "晴天 dj", "晴天 钢琴", "晴天 铃声"}
	s.suggestState = stateLoaded
	s.suggestNav = true
	s.suggestHighlight = 1
	return s
}

func TestMain(m *testing.M) {
	dir := os.Getenv("ECHO_SEARCH2_FRAMES")
	if dir == "" {
		os.Exit(m.Run())
	}
	if err := os.MkdirAll(dir, 0755); err != nil {
		fmt.Println("mkdir:", err)
		os.Exit(1)
	}
	mygo.App.WhenReady(func() {
		s := searchDemoShell()
		w := mygo.NewWindow(mygo.WindowOptions{
			Title:          "EchoMusic search",
			Width:          1100,
			Height:         760,
			UseContentSize: true,
			Frameless:      true,
			Content:        ui.View(ShellView(s)),
		})
		w.SetContentSize(1100, 760)
		go func() {
			time.Sleep(1400 * time.Millisecond)
			shot := func(name string, apply func()) {
				path := filepath.Join(dir, name+".png")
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
			shot("sidebar", func() {
				s.page = pageSettings
				s.suggestClosed = false
				s.resetSuggestNav(false)
				s.suggestNav = true
				s.suggestHighlight = 1
				s.suggestWords = []string{"晴天", "晴天 周杰伦", "晴天盛大弦乐版", "晴天 伴奏", "晴天有点孤单玩具丢在旁边", "晴天 dj", "晴天 钢琴", "晴天 铃声"}
				s.suggestState = stateLoaded
			})
			shot("main", func() {
				s.page = pageSearch
				s.suggestClosed = false
				s.resetSuggestNav(false)
				s.suggestNav = true
				s.suggestHighlight = 1
				s.suggestWords = []string{"晴天", "晴天 周杰伦", "晴天盛大弦乐版", "晴天 伴奏", "晴天有点孤单玩具丢在旁边", "晴天 dj", "晴天 钢琴", "晴天 铃声"}
				s.suggestState = stateLoaded
				s.searchCommitted = false
				s.results = nil
				s.searchState = stateIdle
			})
			mygo.App.Quit()
		}()
	})
	if err := mygo.App.Run(); err != nil {
		fmt.Println("run:", err)
	}
	os.Exit(0)
}
