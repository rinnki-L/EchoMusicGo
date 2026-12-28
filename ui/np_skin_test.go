package ui

import (
	"testing"

	"github.com/egoist/mygo/ui"
)

func TestNpSkinNormalize(t *testing.T) {
	cases := map[string]string{
		"":          "classic",
		"classic":   "classic",
		"photoWall": "photoWall",
		"miro":      "miro",
		"claddagh":  "claddagh",
		"cadenza":   "cadenza",
		"cappella":  "cappella",
		"fume":      "fume",
		"pendolo":   "pendolo",
		"diorama":   "diorama",
		"bogus":     "classic",
		"PhotoWall": "classic", // 大小写敏感，未知回落
	}
	for in, want := range cases {
		if got := normalizeNpSkin(in); got != want {
			t.Errorf("normalizeNpSkin(%q)=%q want %q", in, got, want)
		}
	}
}

func TestNpSkinIndexAt(t *testing.T) {
	if npSkinIndex("photoWall") != 2 {
		t.Fatalf("photoWall 应是下标 2")
	}
	if npSkinIndex("cover") != 1 || npSkinIndex("ktv") != 3 || npSkinIndex("miro") != 4 ||
		npSkinIndex("claddagh") != 5 || npSkinIndex("cadenza") != 6 || npSkinIndex("cappella") != 7 {
		t.Fatalf("cover/ktv/miro/claddagh/cadenza/cappella 下标应为 1/3/4/5/6/7")
	}
	if npSkinIndex("fume") != 8 || npSkinIndex("pendolo") != 9 || npSkinIndex("diorama") != 10 {
		t.Fatalf("fume/pendolo/diorama 下标应为 8/9/10")
	}
	if npSkinLabel("claddagh") != "回环" {
		t.Fatalf("claddagh 标签 = %q", npSkinLabel("claddagh"))
	}
	if npSkinAt(-1).key != "classic" || npSkinAt(99).key != "classic" {
		t.Fatalf("越界应回落 classic")
	}
	if labels := npSkinLabels(); len(labels) != len(npSkins) {
		t.Fatalf("标签数应等于皮肤数")
	}
	if npSkinLabel("pendolo") != "时计" {
		t.Fatalf("pendolo 标签应为「时计」")
	}
}

func TestNpSkinLabelsTranslate(t *testing.T) {
	for zh, en := range map[string]string{
		"经典": "Classic", "封面歌词": "Cover Lyrics", "照片墙": "Photo Wall",
		"KTV": "KTV", "米偌": "Miro", "回环": "Claddagh", "心象": "Cadenza",
		"群唱": "Cappella", "浮名": "Fume", "时计": "Pendolo", "镜台": "Diorama",
	} {
		if got := translate("en", zh); got != en {
			t.Fatalf("translate(%q) = %q，期望 %q", zh, got, en)
		}
	}
}

func TestNpVideoReset(t *testing.T) {
	st := npVideoState{key: "a", urls: []string{"u"}, fetched: true, fetching: true, openTried: true, gen: 5}
	st.reset("b")
	if st.key != "b" || st.urls != nil || st.fetched || st.fetching || st.openTried || st.player != nil {
		t.Fatalf("reset 后状态未清空: %+v", st)
	}
	if st.gen != 6 {
		t.Fatalf("reset 应作废在途请求 gen=6，得 %d", st.gen)
	}
}

func TestPwLayShortQueueCenters(t *testing.T) {
	// 少量封面：区域比内容大 → 边界 W/H 为 0（居中）。
	l := pwLay(3, 800, 600, 56, 112, 128, 14)
	if l.cols != 3 || l.rows != 1 {
		t.Fatalf("3 张应排成 1 行 3 列，得 %d 行 %d 列", l.rows, l.cols)
	}
	if l.bounds.W != 0 || l.bounds.H != 0 {
		t.Fatalf("短队列边界应为 0，得 %+v", l.bounds)
	}
}

func TestPwLayLongQueueScrollable(t *testing.T) {
	// 大量封面：墙比区域大 → 边界为正，可拖。
	l := pwLay(200, 800, 600, 56, 112, 128, 14)
	if l.bounds.W <= 0 && l.bounds.H <= 0 {
		t.Fatalf("长队列至少一个方向应可拖，得 %+v", l.bounds)
	}
	// clamp 把偏移收进边界。
	p := l.clamp(ui.Point{X: 1e6, Y: 1e6})
	if p.X > l.bounds.X+l.bounds.W+0.01 || p.Y > l.bounds.Y+l.bounds.H+0.01 {
		t.Fatalf("clamp 后应落在边界内，得 %+v 边界 %+v", p, l.bounds)
	}
}

func TestPwCell(t *testing.T) {
	l := pwLayout{tile: 100, gap: 10, pitch: 110, cols: 4, rows: 2}
	if c := l.cell(0); c.X != 0 || c.Y != 0 {
		t.Fatalf("第 0 格应在原点，得 %+v", c)
	}
	if c := l.cell(5); c.X != 110 || c.Y != 110 {
		t.Fatalf("第 5 格应在 (1,1)，得 %+v", c)
	}
}
