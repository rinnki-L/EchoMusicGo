package ui

import (
	"fmt"
	"image/png"
	"os"
	"path/filepath"
	"testing"

	"github.com/egoist/mygo/ui"
)

// Cloudy 全页冒烟：每个页面在亮/暗、2x 缩放下都能建帧；设置 ECHO_FRAMES
// 时把每页 PNG 写到该目录，供人工/黄金截图比对（默认不写文件）。

var cloudySmokePages = []struct {
	name string
	page page
}{

	{"search", pageSearch},
	{"library", pageLibrary},
	{"playlist", pagePlaylist},
	{"settings", pageSettings},
	{"tracks", pageTracks},
	{"recent", pageRecent},
	{"album", pageAlbum},
	{"artist", pageArtist},
	{"fm", pagePersonalFM},
	{"cloud", pageCloud},
	{"artists", pageArtists},
	{"songinfo", pageSongInfo},
	{"playlist-tags", pagePlaylistTags},
	{"import", pageImportPlaylist},
	{"audio-match", pageAudioMatch},
	{"home", pageHome},
	{"daily", pageDaily},
	{"charts", pageCharts},
	{"profile", pageProfile},
	{"plugins", pagePlugins},
	{"listentogether", pageListenTogether},
}

func TestCloudyPagesSmoke(t *testing.T) {
	dir := os.Getenv("ECHO_FRAMES")
	if dir != "" {
		if err := os.MkdirAll(dir, 0755); err != nil {
			t.Fatalf("建截图目录失败：%v", err)
		}
	}
	for _, dark := range []bool{false, true} {
		for _, p := range cloudySmokePages {
			name := p.name
			if dark {
				name += "-dark"
			}
			t.Run(name, func(t *testing.T) {
				s := newTestShell(ShellDeps{})
				s.page = p.page
				tt := ui.NewTesterWith(ShellView(s), 1100, 720, ui.TesterOptions{Dark: dark})
				tt.SetScale(2)
				tt.Frame()
				img := tt.Image()
				if img.Bounds().Dx() <= 0 || img.Bounds().Dy() <= 0 {
					t.Fatal("帧为空")
				}
				if dir == "" {
					return
				}
				path := filepath.Join(dir, fmt.Sprintf("cloudy-%s.png", name))
				f, err := os.Create(path)
				if err != nil {
					t.Fatalf("建截图失败：%v", err)
				}
				if err := png.Encode(f, img); err != nil {
					f.Close()
					t.Fatalf("写截图失败：%v", err)
				}
				if err := f.Close(); err != nil {
					t.Fatalf("关截图失败：%v", err)
				}
			})
		}
	}
}
