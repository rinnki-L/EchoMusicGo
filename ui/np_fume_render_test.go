package ui

import (
	"strings"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"
)

// TestFumeSkinRendersStates 验证「浮名」在正常、空歌词、长句、窄窗、中英混排
// 与翻译行下都能构建并出帧。文章正文由 Painter 绘制，不进 Tester 的 label
// 表，所以只对页眉/空态文案做文本断言，画面用帧尺寸兜底。
func TestFumeSkinRendersStates(t *testing.T) {
	cases := []struct {
		name  string
		w, h  int
		doc   *LyricDoc
		pos   time.Duration
		state searchState
		err   string
		want  string
	}{
		{
			name: "normal", w: 1100, h: 720, pos: 32 * time.Second, state: stateLoaded, want: "浮名",
			doc: &LyricDoc{Lines: []LyricLine{
				{At: 0, Text: "故事的小黄花"},
				{At: 5 * time.Second, Text: "从出生那年就飘着"},
				{At: 10 * time.Second, Text: "童年的荡秋千"},
			}},
		},
		{
			name: "empty", w: 1100, h: 720, pos: 0, state: stateEmpty, want: "暂无歌词",
			doc: &LyricDoc{},
		},
		{
			name: "blankLines", w: 1100, h: 720, pos: 0, state: stateLoaded, want: "暂无歌词",
			doc: &LyricDoc{Lines: []LyricLine{{At: 0, Text: "   "}, {At: time.Second, Text: ""}}},
		},
		{
			name: "error", w: 1100, h: 720, pos: 0, state: stateError,
			err: "歌词加载失败：测试原因", want: "歌词加载失败：测试原因",
			doc: nil,
		},
		{
			name: "long", w: 1100, h: 720, pos: 2 * time.Second, state: stateLoaded, want: "浮名",
			doc: &LyricDoc{Lines: []LyricLine{
				{At: 0, Text: strings.Repeat("这是一句很长的歌词用来验证文章自动换行和字号收缩", 5)},
			}},
		},
		{
			name: "narrowMixed", w: 520, h: 720, pos: 2 * time.Second, state: stateLoaded, want: "浮名",
			doc: &LyricDoc{Lines: []LyricLine{
				{At: 0, Text: "We are the champions 我们一起唱到天亮"},
			}},
		},
		{
			name: "translation", w: 1100, h: 720, pos: 2 * time.Second, state: stateLoaded, want: "浮名",
			doc: &LyricDoc{Lines: []LyricLine{
				{At: 0, Text: "夜空中最亮的星", Translation: "The brightest star in the night sky", Romanization: "Ye kong zhong zui liang de xing"},
				{At: 8 * time.Second, Text: "请指引我靠近你"},
			}},
		},
	}
	for _, c := range cases {
		c := c
		t.Run(c.name, func(t *testing.T) {
			s, _ := npTestShell(t, ShellDeps{})
			s.lyricsSongID = s.nowPlaying.ID
			s.lyricsState = c.state
			s.lyricsErr = c.err
			s.lyricDoc = c.doc
			s.npSkin = "fume"
			s.npSkinPick = npSkinIndex("fume")
			s.npOpen = true
			tt := ui.NewTester(ShellView(s), c.w, c.h)
			tt.Frame()
			tt.Frame()
			img := tt.Image()
			if img.Bounds().Dx() <= 0 || img.Bounds().Dy() <= 0 {
				t.Fatalf("%s 皮肤帧为空", c.name)
			}
			if c.want != "" && !tt.HasText(c.want) {
				t.Fatalf("%s 缺少文本 %q：%q", c.name, c.want, tt.Texts())
			}
		})
	}
}

func TestFumeLayoutCacheReused(t *testing.T) {
	s, _ := npTestShell(t, ShellDeps{})
	s.lyricsSongID = s.nowPlaying.ID
	s.lyricsState = stateLoaded
	s.lyricDoc = &LyricDoc{Lines: fumeTestLines(10)}
	s.npSkin = "fume"
	s.npSkinPick = npSkinIndex("fume")
	s.npOpen = true
	tt := ui.NewTester(ShellView(s), 900, 600)
	tt.Frame()
	first := s.npFume.key
	if len(s.npFume.article.Blocks) == 0 {
		t.Fatalf("文章未生成：%+v", s.npFume.article)
	}
	if !s.npFume.cam.Init {
		t.Fatal("镜头未初始化")
	}
	tt.Frame()
	if s.npFume.key != first {
		t.Fatalf("同一句/尺寸不应重排：%+v -> %+v", first, s.npFume.key)
	}
}

// TestFumeClickSeeksToBlock 验证主键按下被接管、松开后按命中块 seek；
// 副键不触发跳转。
func TestFumeClickSeeksToBlock(t *testing.T) {
	s, p := npTestShell(t, ShellDeps{})
	s.lyricsSongID = s.nowPlaying.ID
	s.lyricsState = stateLoaded
	s.lyricDoc = &LyricDoc{Lines: fumeTestLines(16)}
	s.npSkin = "fume"
	s.npSkinPick = npSkinIndex("fume")
	s.npOpen = true
	tt := ui.NewTester(ShellView(s), 1100, 720)
	tt.Frame()
	cam := s.npFume.cam
	cur := s.lyricIndexAt(s.player.Position())
	var screenX, screenY float32
	var want time.Duration
	found := false
	for i := range s.npFume.article.Blocks {
		b := &s.npFume.article.Blocks[i]
		if b.Source == cur {
			continue
		}
		x := 550 + (b.X+b.W/2-cam.X)*cam.Scale
		y := 96 + 312 + (b.Y+b.H/2-cam.Y)*cam.Scale
		if x > 40 && x < 1060 && y > 170 && y < 610 {
			screenX, screenY, want, found = x, y, b.Line.At, true
			break
		}
	}
	if !found {
		t.Fatal("找不到可点击的可见块")
	}
	tt.ClickAt(screenX, screenY)
	tt.Frame()
	if p.seeks != 1 || p.pos != want {
		t.Fatalf("主键点击后 seeks=%d pos=%v，期望 1/%v", p.seeks, p.pos, want)
	}
	before := p.seeks
	tt.RightClickAt(screenX, screenY)
	tt.Frame()
	if p.seeks != before {
		t.Fatalf("副键不应 seek：%d -> %d", before, p.seeks)
	}
}

// TestFumeSongChangeResetsCamera 换歌后镜头应从新文章重新落位，而不是从
// 上一首的位置滑过去。
func TestFumeSongChangeResetsCamera(t *testing.T) {
	s, _ := npTestShell(t, ShellDeps{})
	s.lyricsSongID = s.nowPlaying.ID
	s.lyricsState = stateLoaded
	s.lyricDoc = &LyricDoc{Lines: fumeTestLines(12)}
	s.npSkin = "fume"
	s.npSkinPick = npSkinIndex("fume")
	s.npOpen = true
	tt := ui.NewTester(ShellView(s), 900, 600)
	tt.Frame()
	old := s.npFume.cam
	if s.queue != nil {
		s.queue.SetIndex(1)
	}
	s.nowPlaying = song("2", "下雨")
	s.lyricsSongID = s.nowPlaying.ID
	s.lyricDoc = &LyricDoc{Lines: []LyricLine{
		{At: 0, Text: "换歌之后的新歌词"},
		{At: 6 * time.Second, Text: "镜头应该重新开始"},
	}}
	tt.Frame()
	if s.npFume.key.song != "2" {
		t.Fatalf("布局未换到新歌：%+v", s.npFume.key)
	}
	if s.npFume.cam == old {
		t.Fatal("换歌后镜头没有重置")
	}
	target := fumeCameraTargetFor(&s.npFume.article, s.lyricIndexAt(s.player.Position()), s.player.Position(), 900, 504)
	if s.npFume.cam.X != target.X || s.npFume.cam.Y != target.Y || s.npFume.cam.Scale != target.Scale {
		t.Fatalf("换歌首帧镜头应直接落到新目标：%+v vs %+v", s.npFume.cam, target)
	}
}

// TestFumeFooterControlsMatchClassic 验证浮名页脚的播放/暂停与进度条点击和
// 经典皮肤一样可达，不被文章点击层拦截。
func TestFumeFooterControlsMatchClassic(t *testing.T) {
	for _, skin := range []string{"classic", "fume"} {
		skin := skin
		t.Run(skin, func(t *testing.T) {
			s, p := npTestShell(t, ShellDeps{})
			s.lyricsSongID = s.nowPlaying.ID
			s.lyricsState = stateLoaded
			s.lyricDoc = &LyricDoc{Lines: fumeTestLines(10)}
			s.npSkin = skin
			s.npSkinPick = npSkinIndex(skin)
			s.npOpen = true
			tt := ui.NewTester(ShellView(s), 1100, 720)
			tt.Frame()
			if err := tt.Click("暂停"); err != nil {
				t.Fatalf("点暂停失败：%v", err)
			}
			tt.Frame()
			if p.playing {
				t.Fatal("点暂停后仍在播放")
			}
			// 两个皮肤的进度条位置不同：经典在左列（约 y=568），浮名在
			// 整页页脚（约 y=640）；取轨道右侧 3/4 处点击。
			p.seeks, p.pos = 0, 32*time.Second
			if skin == "classic" {
				tt.ClickAt(300, 568)
			} else {
				tt.ClickAt(850, 640)
			}
			tt.Frame()
			if p.seeks == 0 || p.pos == 32*time.Second {
				t.Fatalf("%s 进度条点击未生效：seeks=%d pos=%v", skin, p.seeks, p.pos)
			}
		})
	}
}

func TestFumeLimitedArticleHeader(t *testing.T) {
	s, _ := npTestShell(t, ShellDeps{})
	s.lyricsSongID = s.nowPlaying.ID
	s.lyricsState = stateLoaded
	s.lyricDoc = &LyricDoc{Lines: fumeTestLines(600)}
	s.npSkin = "fume"
	s.npSkinPick = npSkinIndex("fume")
	s.npOpen = true
	tt := ui.NewTester(ShellView(s), 1100, 720)
	tt.Frame()
	if !tt.HasText("/ 512") || tt.HasText("/ 600") {
		t.Fatalf("页码未按实际块数显示：%q", tt.Texts())
	}
	if !tt.HasText("仅显示前 512 行") {
		t.Fatalf("缺少 512 行上限说明：%q", tt.Texts())
	}
}

func TestFumeErrorOnlyShowsReason(t *testing.T) {
	s, _ := npTestShell(t, ShellDeps{})
	s.lyricsSongID = s.nowPlaying.ID
	s.lyricsState = stateError
	s.lyricsErr = "歌词加载失败：服务超时"
	s.lyricDoc = nil
	s.npSkin = "fume"
	s.npSkinPick = npSkinIndex("fume")
	s.npOpen = true
	tt := ui.NewTester(ShellView(s), 1100, 720)
	tt.Frame()
	if !tt.HasText("歌词加载失败：服务超时") {
		t.Fatalf("错误原因未显示：%q", tt.Texts())
	}
	if tt.HasText("播放一首带歌词的歌曲") {
		t.Fatalf("错误态不应再显示空态引导：%q", tt.Texts())
	}
}
