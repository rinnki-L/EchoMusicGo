package ui

import (
	"context"
	"testing"

	"github.com/egoist/mygo/ui"
)

func TestArtistHotwordCloudRenders(t *testing.T) {
	freq := uint64(42)
	s := newTestShell(ShellDeps{
		ArtistProfileExtra: func(context.Context, uint64) (*ArtistProfileExtra, error) {
			return nil, nil
		},
	})
	s.page = pageArtist
	s.artistID = 1
	s.artistExtraFor = 1
	s.artistExtraState = stateLoaded
	s.artistExtra = &ArtistProfileExtra{
		Hotwords: []ArtistHotwordRow{
			{Word: "情歌", Frequency: &freq},
			{Word: "中国风"},
			{Word: "青春"},
		},
	}
	tt := ui.NewTester(ShellView(s), 1100, 900)
	tt.Frame()
	if !tt.HasText("热词词云") {
		t.Fatal("歌手页缺少热词词云标题")
	}
	for _, word := range []string{"情歌", "中国风", "青春"} {
		if !tt.HasText(word) {
			t.Fatalf("词云缺少词条 %q", word)
		}
	}
}

func TestLayoutWordCloudKeepsBoundsAndNoOverlap(t *testing.T) {
	items := []wordCloudItem{
		{Text: "情歌", Weight: 100, Index: 0},
		{Text: "周杰伦", Weight: 80, Index: 1},
		{Text: "中国风", Weight: 60, Index: 2},
		{Text: "青春", Weight: 40, Index: 3},
		{Text: "回忆", Weight: 20, Index: 4},
		{Text: "R&B", Weight: 10, Index: 5},
	}
	const w, h = 640.0, 200.0
	placed := layoutWordCloud(items, w, h)
	if len(placed) == 0 {
		t.Fatal("词云没有摆放任何词")
	}
	for i, p := range placed {
		if p.X < 0 || p.Y < 0 || p.X+p.W > w+0.01 || p.Y+p.H > h+0.01 {
			t.Fatalf("词 %q 越界: %+v", p.Text, p)
		}
		for j := i + 1; j < len(placed); j++ {
			q := placed[j]
			if p.X < q.X+q.W && p.X+p.W > q.X && p.Y < q.Y+q.H && p.Y+p.H > q.Y {
				t.Fatalf("词重叠: %q %+v / %q %+v", p.Text, p, q.Text, q)
			}
		}
	}
	// 权重最高的词字号不应小于权重最低的词。
	var big, small *wordCloudPlacement
	for i := range placed {
		switch placed[i].Text {
		case "情歌":
			big = &placed[i]
		case "R&B":
			small = &placed[i]
		}
	}
	if big != nil && small != nil && big.FontSize < small.FontSize {
		t.Fatalf("权重高的词反而更小: %v < %v", big.FontSize, small.FontSize)
	}
}

func TestWordCloudLayoutCacheKey(t *testing.T) {
	items := []wordCloudItem{
		{Text: "情歌", Weight: 100, Index: 0},
		{Text: "青春", Weight: 40, Index: 1},
	}
	s := newTestShell(ShellDeps{})
	first := s.cachedWordCloudLayout(items, 640, 200)
	if len(first) == 0 {
		t.Fatal("首次布局不应为空")
	}
	second := s.cachedWordCloudLayout(items, 640, 200)
	if len(second) == 0 || &first[0] != &second[0] {
		t.Fatal("相同输入应复用同一布局切片")
	}
	if key := wordCloudLayoutKey(items, 640, 200); key != s.wordCloudCacheKey {
		t.Fatalf("缓存键未记录: %q", s.wordCloudCacheKey)
	}
	third := s.cachedWordCloudLayout(items, 700, 200)
	if len(third) > 0 && len(first) > 0 && &third[0] == &first[0] {
		t.Fatal("容器宽度变化应重新布局")
	}
	changed := append([]wordCloudItem(nil), items...)
	changed[0].Weight = 1
	fourth := s.cachedWordCloudLayout(changed, 700, 200)
	if len(fourth) > 0 && len(third) > 0 && &fourth[0] == &third[0] {
		t.Fatal("权重变化应重新布局")
	}
}

func TestLayoutWordCloudEmptyAndTiny(t *testing.T) {
	if got := layoutWordCloud(nil, 400, 120); len(got) != 0 {
		t.Fatalf("空输入应返回空: %+v", got)
	}
	if got := layoutWordCloud([]wordCloudItem{{Text: "很长很长的词", Weight: 1}}, 20, 10); len(got) != 0 {
		t.Fatalf("放不下时应跳过: %+v", got)
	}
}

func TestEstimateWordWidthCJK(t *testing.T) {
	cjk := estimateWordWidth("歌手", 20)
	ascii := estimateWordWidth("ab", 20)
	if cjk <= ascii {
		t.Fatalf("中文应比同字符数 ASCII 宽: cjk=%v ascii=%v", cjk, ascii)
	}
	if cjk != 48 {
		t.Fatalf("2 个 CJK 在 20px 下宽度 = %v, want 48", cjk)
	}
}
