//go:build gpuscreen_lyric

package ui

// 真窗截图：桌面歌词的皮肤配色与左/中/右对齐。仅 -tags gpuscreen_lyric
// 手工运行，不进 CI。
//
//	ECHO_LYRIC_FRAMES=/tmp/opencode/lyric-gpu \
//	  go test -tags gpuscreen_lyric ./ui -run TestLyricGPUFrames -count=1

import (
	"fmt"
	"os"
	"path/filepath"
	"testing"
	"time"

	mygo "github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"
)

func TestLyricGPUFrames(t *testing.T) {}

func TestMain(m *testing.M) {
	dir := os.Getenv("ECHO_LYRIC_FRAMES")
	if dir == "" {
		os.Exit(m.Run())
	}
	if err := os.MkdirAll(dir, 0755); err != nil {
		fmt.Println("mkdir:", err)
		os.Exit(1)
	}
	mygo.App.WhenReady(func() {
		fp := &fakePlayer{playing: true, pos: 5 * time.Second, dur: time.Minute}
		s := newTestShell(ShellDeps{Player: fp})
		s.hasPlaying = true
		s.nowPlaying = song("1", "晴天")
		s.lyricsSongID = "1"
		s.lyricsState = stateLoaded
		s.lyricDoc = &LyricDoc{Lines: []LyricLine{
			{At: 0, Text: "这是一句用来验证左中右对齐的桌面歌词"},
			{At: 20 * time.Second, Text: "下一行预览也跟随同样的对齐方式"},
		}}
		s.desktopLyricSize = 34
		s.desktopLyricBold = true
		s.desktopLyricNextLine = true
		w := mygo.NewWindow(mygo.WindowOptions{
			Title: "desktop lyrics frames", Width: 900, Height: 160,
			UseContentSize: true, Frameless: true, Transparent: true,
			AlwaysOnTop: true, SkipTaskbar: true,
			Content: ui.View(DesktopLyricsView(s)),
		})
		w.Show()
		go func() {
			time.Sleep(1400 * time.Millisecond)
			shot := func(name string, apply func()) {
				w.Update(apply)
				time.Sleep(500 * time.Millisecond)
				png, err := w.CapturePage()
				if err != nil {
					fmt.Println("capture", name, err)
					return
				}
				path := filepath.Join(dir, name+".png")
				if err := os.WriteFile(path, png, 0644); err != nil {
					fmt.Println("write", path, err)
					return
				}
				fmt.Println("wrote", path, len(png))
			}
			s.lyricSkin = "gold"
			for _, look := range []string{"glass", "light", "outline", "color", "plain"} {
				look := look
				shot("style-"+look, func() { s.desktopLyricLook = look })
			}
			shot("tools-top", func() {
				s.desktopLyricLook = "glass"
				s.desktopLyricToolsUnder = false
			})
			shot("tools-bottom", func() { s.desktopLyricToolsUnder = true })
			for _, skin := range []string{"gold", "teal"} {
				skin := skin
				shot("skin-"+skin, func() { s.lyricSkin = skin; s.desktopLyricToolsUnder = false })
			}
			shot("align-left", func() { s.lyricSkin = "gold"; s.desktopLyricAlign = 1 })
			shot("align-center", func() { s.desktopLyricAlign = 0 })
			shot("align-right", func() { s.desktopLyricAlign = 2 })
			shot("align-alternate-even", func() { s.desktopLyricAlign = 3; fp.pos = 5 * time.Second })
			shot("align-alternate-odd", func() { s.desktopLyricAlign = 3; fp.pos = 25 * time.Second })
			shot("next-translation-only", func() {
				s.desktopLyricAlign = 0
				s.desktopLyricNextAlways = false
				s.lyricDoc.Lines[0].Translation = "这一句的译文，用来验证有翻译时的副行规则"
				fp.pos = 5 * time.Second
			})
			shot("next-translation-and-next", func() {
				s.desktopLyricNextAlways = true
			})
			shot("more-panel", func() {
				s.lyricDoc.Lines[0].Translation = ""
				s.desktopLyricNextAlways = false
				s.desktopLyricMore = true
			})
			mygo.App.Quit()
		}()
	})
	if err := mygo.App.Run(); err != nil {
		fmt.Println("run:", err)
	}
	os.Exit(0)
}
