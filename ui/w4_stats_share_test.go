package ui

import (
	"bytes"
	"image/png"
	"strings"
	"testing"
)

func sampleStatsOverview() *StatsOverview {
	return &StatsOverview{
		Week: StatsWindow{
			TotalPlays:      12,
			TotalListenedMS: 3_900_000,
			TopSongs:        []StatEntry{{Title: "晴天", Subtitle: "周杰伦", PlayCount: 8}},
			TopArtists:      []StatEntry{{Title: "周杰伦", PlayCount: 9}},
			TopAlbums:       []StatEntry{{Title: "叶惠美", Subtitle: "周杰伦", PlayCount: 5}},
		},
		All: StatsWindow{
			TotalPlays:      99,
			TotalListenedMS: 42 * 3_600_000,
			TopSongs:        []StatEntry{{Title: "七里香", Subtitle: "周杰伦", PlayCount: 30}},
		},
	}
}

func TestStatsShareTextChinese(t *testing.T) {
	text := statsShareText(sampleStatsOverview(), 0, "zh")
	for _, want := range []string{"听歌统计 · 本周", "播放次数：12 次", "听歌时长：1 小时 5 分", "1. 晴天 · 周杰伦 · 8 次", "EchoMusicGo · 本机统计"} {
		if !strings.Contains(text, want) {
			t.Fatalf("分享文本缺少 %q:\n%s", want, text)
		}
	}
	all := statsShareText(sampleStatsOverview(), 1, "zh")
	if !strings.Contains(all, "七里香") || strings.Contains(all, "晴天") {
		t.Fatalf("全部窗口文本不符:\n%s", all)
	}
}

func TestStatsShareTextEnglish(t *testing.T) {
	text := statsShareText(sampleStatsOverview(), 0, "en")
	for _, want := range []string{"Listening Stats · This week", "Play count: 12 plays", "Listening time: 1 h 5 min", "Top Songs"} {
		if !strings.Contains(text, want) {
			t.Fatalf("英文分享文本缺少 %q:\n%s", want, text)
		}
	}
}

func TestRenderStatsSharePNG(t *testing.T) {
	data, err := renderStatsSharePNG(sampleStatsOverview(), 0, true, "zh")
	if err != nil {
		t.Fatal(err)
	}
	if len(data) < 1000 {
		t.Fatalf("PNG 太小: %d 字节", len(data))
	}
	img, err := png.Decode(bytes.NewReader(data))
	if err != nil {
		t.Fatal(err)
	}
	if b := img.Bounds(); b.Dx() != 1440 || b.Dy() != 2000 {
		t.Fatalf("分享图尺寸 = %dx%d, want 1440x2000", b.Dx(), b.Dy())
	}
}

func TestCopyStatsText(t *testing.T) {
	var copied string
	s := newTestShell(ShellDeps{
		CopyText: func(text string) error {
			copied = text
			return nil
		},
	})
	s.statsData = sampleStatsOverview()
	s.statsTab = 0
	s.copyStatsText()
	if !strings.Contains(copied, "晴天") {
		t.Fatalf("复制文本缺少内容: %q", copied)
	}
	if !strings.Contains(s.notice, "已复制") {
		t.Fatalf("缺少成功提示: %q", s.notice)
	}
}

func TestStatsShareMenuItems(t *testing.T) {
	s := newTestShell(ShellDeps{})
	items := s.statsShareMenuItems()
	if len(items) != 3 {
		t.Fatalf("分享菜单项 = %d, want 3", len(items))
	}
	labels := []string{items[0].Label, items[1].Label, items[2].Label}
	want := []string{"保存图片", "复制图片", "复制文本"}
	for i := range want {
		if labels[i] != want[i] {
			t.Fatalf("菜单项[%d] = %q, want %q", i, labels[i], want[i])
		}
	}
}
