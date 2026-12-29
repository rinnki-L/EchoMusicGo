package ui

// 「群唱」皮肤：纯布局表驱动测试 + 渲染冒烟。布局不依赖 ui.Context，
// 覆盖正常/空/长句/窄窗/中英混排/翻译与可见消息裁剪。

import (
	"strings"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"
)

func TestCappellaLayoutTable(t *testing.T) {
	longLine := strings.Repeat("这是一句很长的歌词", 40)
	mixed := "Hello 世界，this is a mixed 中英 lyric line with some extra words to wrap"

	cases := []struct {
		name            string
		lines           []LyricLine
		width           float32
		wantPlans       int
		minBubbleMax    float32
		maxBubbleMax    float32
		maxPrimary      int
		wantBothSides   bool
		wantTranslation bool
	}{
		{
			name: "正常",
			lines: []LyricLine{
				{At: 0, Text: "故事的小黄花"},
				{At: 4 * time.Second, Text: "从出生那年就飘着"},
				{At: 8 * time.Second, Text: "童年的荡秋千"},
				{At: 12 * time.Second, Text: "随记忆一直晃到现在"},
				{At: 16 * time.Second, Text: "吹着前奏望着天空"},
				{At: 20 * time.Second, Text: "我想起花瓣试着掉落"},
				{At: 24 * time.Second, Text: "为你翘课的那一天"},
				{At: 28 * time.Second, Text: "花落的那一天"},
			},
			width:         1100,
			wantPlans:     8,
			minBubbleMax:  300,
			maxBubbleMax:  cappellaMaxBubbleWidth,
			maxPrimary:    cappellaMaxPrimaryLines,
			wantBothSides: true,
		},
		{
			name:         "空",
			lines:        nil,
			width:        900,
			wantPlans:    0,
			minBubbleMax: 100,
			maxBubbleMax: cappellaMaxBubbleWidth,
		},
		{
			name:         "长句",
			lines:        []LyricLine{{At: 0, Text: longLine}},
			width:        900,
			wantPlans:    1,
			minBubbleMax: 300,
			maxBubbleMax: cappellaMaxBubbleWidth,
			maxPrimary:   cappellaMaxPrimaryLines,
		},
		{
			name:         "窄窗",
			lines:        []LyricLine{{At: 0, Text: longLine}},
			width:        320,
			wantPlans:    1,
			minBubbleMax: 100,
			maxBubbleMax: 230,
			maxPrimary:   cappellaMaxPrimaryLines,
		},
		{
			name:         "中英混排",
			lines:        []LyricLine{{At: 0, Text: mixed}},
			width:        420,
			wantPlans:    1,
			minBubbleMax: 150,
			maxBubbleMax: 280,
			maxPrimary:   cappellaMaxPrimaryLines,
		},
		{
			name: "翻译",
			lines: []LyricLine{{
				At:           0,
				Text:         "夜空中最亮的星",
				Translation:  "The brightest star in the night sky",
				Romanization: "Ye kong zhong zui liang de xing",
			}},
			width:           900,
			wantPlans:       1,
			minBubbleMax:    300,
			maxBubbleMax:    cappellaMaxBubbleWidth,
			maxPrimary:      cappellaMaxPrimaryLines,
			wantTranslation: true,
		},
	}

	for _, tc := range cases {
		tc := tc
		t.Run(tc.name, func(t *testing.T) {
			layout := buildCappellaLayout(tc.lines, tc.width)
			if len(layout.Plans) != tc.wantPlans {
				t.Fatalf("plans=%d，期望 %d", len(layout.Plans), tc.wantPlans)
			}
			if layout.BubbleMax < tc.minBubbleMax || layout.BubbleMax > tc.maxBubbleMax {
				t.Fatalf("BubbleMax=%v，期望 [%v,%v]", layout.BubbleMax, tc.minBubbleMax, tc.maxBubbleMax)
			}
			if tc.width >= cappellaMaxChatWidth && layout.ChatWidth != cappellaMaxChatWidth {
				t.Fatalf("宽窗聊天列应固定为 %v，得 %v", cappellaMaxChatWidth, layout.ChatWidth)
			}
			if tc.width < cappellaMaxChatWidth && layout.ChatWidth != tc.width {
				t.Fatalf("窄窗聊天列应等于窗宽 %v，得 %v", tc.width, layout.ChatWidth)
			}
			// 一行消息 = 左右留白 + 头像 + 间距 + 气泡，必须装进聊天列。
			if row := layout.Avatar + cappellaAvatarGap + layout.BubbleMax; row > layout.ChatWidth-2*layout.SidePad+0.01 {
				t.Fatalf("消息行 %v 超出聊天列可用宽度 %v（聊天列 %v）", row, layout.ChatWidth-2*layout.SidePad, layout.ChatWidth)
			}
			sides := map[int]bool{}
			for _, plan := range layout.Plans {
				sides[plan.Side] = true
				if plan.Active.PrimaryLines > tc.maxPrimary {
					t.Fatalf("第 %d 句主行数 %d 超过上限 %d", plan.Index, plan.Active.PrimaryLines, tc.maxPrimary)
				}
				if plan.Active.Width > layout.BubbleMax+0.01 {
					t.Fatalf("第 %d 句气泡宽 %v 超过上限 %v", plan.Index, plan.Active.Width, layout.BubbleMax)
				}
				if plan.Active.Height <= 0 || plan.Inactive.Height <= 0 {
					t.Fatalf("第 %d 句高度非正: active=%v inactive=%v", plan.Index, plan.Active.Height, plan.Inactive.Height)
				}
				if plan.Active.Height <= plan.Inactive.Height {
					t.Fatalf("当前句应比历史句更大: active=%v inactive=%v", plan.Active.Height, plan.Inactive.Height)
				}
				if tc.wantTranslation {
					if plan.Translation == "" || plan.Romanization == "" || plan.Active.TranslationLines == 0 {
						t.Fatalf("译文/音译应进入气泡计划: %+v", plan)
					}
				}
			}
			if tc.wantBothSides && (!sides[cappellaSideLeft] || !sides[cappellaSideRight]) {
				t.Fatalf("应有左右两侧消息，实际 %v", sides)
			}
		})
	}
}

func TestCappellaLongLineBounded(t *testing.T) {
	longLine := strings.Repeat("很长很长的歌词", 120)
	layout := buildCappellaLayout([]LyricLine{{At: 0, Text: longLine}}, 300)
	plan := layout.Plans[0]
	if plan.Active.PrimaryLines > cappellaMaxPrimaryLines {
		t.Fatalf("长句主行数 %d 超过 %d", plan.Active.PrimaryLines, cappellaMaxPrimaryLines)
	}
	maxHeight := cappellaActivePadY*2 + float32(cappellaMaxPrimaryLines)*cappellaActiveFontSize*cappellaLineHeight + 2
	if plan.Active.Height > maxHeight {
		t.Fatalf("长句高度 %v 超过估算上限 %v", plan.Active.Height, maxHeight)
	}
}

func TestCappellaNarrowShrinksBubble(t *testing.T) {
	text := strings.Repeat("窄窗里的歌词需要自动收窄并换行", 4)
	wide := buildCappellaLayout([]LyricLine{{At: 0, Text: text}}, 1100)
	narrow := buildCappellaLayout([]LyricLine{{At: 0, Text: text}}, 320)
	if narrow.BubbleMax >= wide.BubbleMax {
		t.Fatalf("窄窗气泡上限应更小: narrow=%v wide=%v", narrow.BubbleMax, wide.BubbleMax)
	}
	if narrow.Avatar >= wide.Avatar {
		t.Fatalf("窄窗头像应更小: narrow=%v wide=%v", narrow.Avatar, wide.Avatar)
	}
	if narrow.Plans[0].Active.PrimaryLines < wide.Plans[0].Active.PrimaryLines {
		t.Fatalf("窄窗换行数不应少于宽窗: narrow=%d wide=%d",
			narrow.Plans[0].Active.PrimaryLines, wide.Plans[0].Active.PrimaryLines)
	}
}

func TestCappellaInkContrast(t *testing.T) {
	light := &ui.Theme{Dark: false, Text: ui.Hex("#1d1d1f"), Background: ui.Hex("#f5f5f7")}
	if got := cappellaInk(ui.Hex("#f4f4f7"), light); got != light.Text {
		t.Fatalf("浅色底应使用主题深色文字，得 %+v", got)
	}
	dark := &ui.Theme{Dark: true, Text: ui.Hex("#ffffff"), Background: ui.Hex("#0b0b0d")}
	if got := cappellaInk(ui.Hex("#1b1b21"), dark); got != dark.Text {
		t.Fatalf("深色底应使用主题浅色文字，得 %+v", got)
	}
}

func TestCappellaMixedTextMeasure(t *testing.T) {
	cjk := cappellaTextWidth("中", 20)
	ascii := cappellaTextWidth("a", 20)
	mixed := cappellaTextWidth("中a", 20)
	if cjk != 20 {
		t.Fatalf("CJK 宽度=%v，期望 1em=20", cjk)
	}
	if !(ascii < cjk) {
		t.Fatalf("ASCII 宽度 %v 应小于 CJK %v", ascii, cjk)
	}
	if !(mixed > ascii && mixed < cjk+ascii) {
		t.Fatalf("混排宽度 %v 不介于 %v 与 %v 之间", mixed, ascii, cjk+ascii)
	}
}

func TestCappellaTranslationAddsSecondaryRows(t *testing.T) {
	plain := buildCappellaLayout([]LyricLine{{At: 0, Text: "夜空中最亮的星"}}, 900)
	withSub := buildCappellaLayout([]LyricLine{{
		At:           0,
		Text:         "夜空中最亮的星",
		Translation:  "The brightest star in the night sky",
		Romanization: "Ye kong zhong zui liang de xing",
	}}, 900)
	p := plain.Plans[0]
	s := withSub.Plans[0]
	if s.Inactive.Height <= p.Inactive.Height {
		t.Fatalf("带译文气泡应更高: plain=%v translated=%v", p.Inactive.Height, s.Inactive.Height)
	}
	if s.Translation != "The brightest star in the night sky" || s.Romanization == "" {
		t.Fatalf("译文/音译未保留: %+v", s)
	}
	if s.Active.TranslationLines == 0 || s.Active.RomanizationLines == 0 {
		t.Fatalf("副行数应 >0: %+v", s.Active)
	}
}

func TestCappellaVisibleMessages(t *testing.T) {
	lines := make([]LyricLine, 40)
	for i := range lines {
		lines[i] = LyricLine{At: time.Duration(i) * time.Second, Text: "第" + strings.Repeat("一", i%3+1) + "句"}
	}
	layout := buildCappellaLayout(lines, 900)

	vis := appendCappellaVisible(nil, &layout, 30, 5000)
	if len(vis) == 0 || len(vis) > cappellaMaxVisibleMessages {
		t.Fatalf("可见条数=%d，期望 1..%d", len(vis), cappellaMaxVisibleMessages)
	}
	if !vis[len(vis)-1].Active || vis[len(vis)-1].Plan.Index != 30 {
		t.Fatalf("最后一条应是当前句 30: %+v", vis[len(vis)-1])
	}
	for i := 1; i < len(vis); i++ {
		if vis[i].Plan.Index <= vis[i-1].Plan.Index {
			t.Fatalf("可见消息应旧→新排序: %d -> %d", vis[i-1].Plan.Index, vis[i].Plan.Index)
		}
	}

	// 极矮的视口仍保留至少两条上下文消息（裁剪由父级 Clip 兜底）。
	tiny := appendCappellaVisible(nil, &layout, 30, 40)
	if len(tiny) < 2 {
		t.Fatalf("矮视口应至少保留 2 条，实际 %d", len(tiny))
	}
	// 空布局直接返回。
	if got := appendCappellaVisible(nil, &cappellaLayout{}, 3, 500); len(got) != 0 {
		t.Fatalf("空布局应无可见消息，实际 %d", len(got))
	}
}

func TestCappellaReveal(t *testing.T) {
	line := LyricLine{At: 0, Text: "一二三四五六七八九十"}
	if got := cappellaRevealedRunes(line.Text, line.Words, line.At, 10*time.Second, 5*time.Second); got != 5 {
		t.Fatalf("一半时间应显示 5 字，得 %d", got)
	}
	if got := cappellaRevealedRunes(line.Text, line.Words, line.At, 10*time.Second, 20*time.Second); got != 10 {
		t.Fatalf("过了结束应显示全句，得 %d", got)
	}
	if got := cappellaRevealedRunes(line.Text, line.Words, line.At, 10*time.Second, -time.Second); got != 0 {
		t.Fatalf("开始前应显示 0 字，得 %d", got)
	}

	worded := LyricLine{
		At:   0,
		Text: "你好世界",
		Words: []LyricWord{
			{At: 0, Duration: time.Second, Text: "你好"},
			{At: time.Second, Duration: time.Second, Text: "世界"},
		},
	}
	if got := cappellaRevealedRunes(worded.Text, worded.Words, worded.At, 2*time.Second, 500*time.Millisecond); got != 1 {
		t.Fatalf("第一个词过半应显示 1 字，得 %d", got)
	}
	if got := cappellaRevealedRunes(worded.Text, worded.Words, worded.At, 2*time.Second, 1500*time.Millisecond); got != 3 {
		t.Fatalf("第二个词过半应显示 3 字，得 %d", got)
	}
	if got := cappellaRevealedRunes(worded.Text, worded.Words, worded.At, 2*time.Second, 2*time.Second); got != 4 {
		t.Fatalf("词时间轴结束应显示全句，得 %d", got)
	}
}

func TestCappellaLayoutCacheReuses(t *testing.T) {
	s := newTestShell(ShellDeps{})
	s.lyricDoc = &LyricDoc{Lines: []LyricLine{{At: 0, Text: "第一句"}, {At: time.Second, Text: "第二句"}}}
	first := s.cappellaLayoutFor(900)
	if len(first.Plans) != 2 {
		t.Fatalf("plans=%d，期望 2", len(first.Plans))
	}
	firstPlans := first.Plans
	second := s.cappellaLayoutFor(900)
	if second != first {
		t.Fatal("同一 lyricDoc 与宽度应复用同一布局")
	}
	if len(second.Plans) != len(firstPlans) || &second.Plans[0] != &firstPlans[0] {
		t.Fatal("同输入不应重建计划切片")
	}

	s.lyricDoc = &LyricDoc{Lines: []LyricLine{{At: 0, Text: "新文档"}}}
	rebuilt := s.cappellaLayoutFor(900)
	if len(rebuilt.Plans) != 1 || rebuilt.Plans[0].Text != "新文档" {
		t.Fatalf("重建布局内容不符: %+v", rebuilt.Plans)
	}
	if &rebuilt.Plans[0] == &firstPlans[0] {
		t.Fatal("lyricDoc 变化后应重建计划切片")
	}

	// 文档指针变化时必须清空旧的可见消息/计划缓存。
	s.npCappella.visible = []cappellaVisible{{Plan: &rebuilt.Plans[0]}}
	s.lyricDoc = &LyricDoc{Lines: []LyricLine{{At: 0, Text: "第三份"}}}
	_ = s.cappellaLayoutFor(900)
	if len(s.npCappella.visible) != 0 {
		t.Fatalf("lyricDoc 变化后 visible 未清空: %d", len(s.npCappella.visible))
	}

	// 歌词被清空时释放 doc/layout/visible，避免旧文档常驻。
	s.npCappella.visible = []cappellaVisible{{Plan: &s.npCappella.layout.Plans[0]}}
	s.lyricDoc = nil
	empty := s.cappellaLayoutFor(900)
	if s.npCappella.doc != nil || s.npCappella.hasLayout || s.npCappella.layout.Plans != nil {
		t.Fatalf("lyricDoc=nil 后缓存未清空: doc=%p hasLayout=%v plans=%d", s.npCappella.doc, s.npCappella.hasLayout, len(s.npCappella.layout.Plans))
	}
	if len(s.npCappella.visible) != 0 || len(empty.Plans) != 0 {
		t.Fatalf("lyricDoc=nil 后旧可见消息/计划仍在: visible=%d plans=%d", len(s.npCappella.visible), len(empty.Plans))
	}
}

func TestCappellaSidesDeterministic(t *testing.T) {
	lines := []LyricLine{
		{At: 0, Text: "第一句"},
		{At: time.Second, Text: "第二句"},
		{At: 2 * time.Second, Text: "短句"},
		{At: 3 * time.Second, Text: "第四句"},
		{At: 4 * time.Second, Text: "第五句"},
	}
	a := buildCappellaLayout(lines, 900)
	b := buildCappellaLayout(lines, 900)
	if len(a.Plans) != len(b.Plans) {
		t.Fatalf("两次布局长度不同: %d vs %d", len(a.Plans), len(b.Plans))
	}
	for i := range a.Plans {
		if a.Plans[i].Side != b.Plans[i].Side || a.Plans[i].Avatar != b.Plans[i].Avatar {
			t.Fatalf("第 %d 句分侧不稳定: %+v vs %+v", i, a.Plans[i], b.Plans[i])
		}
	}
}

func TestCappellaSkinNarrowWithTranslationRenders(t *testing.T) {
	s, p := npTestShell(t, ShellDeps{})
	p.pos = time.Second
	s.lyricsSongID = s.nowPlaying.ID
	s.lyricsState = stateLoaded
	s.lyricDoc = &LyricDoc{Lines: []LyricLine{
		{
			At:           0,
			Text:         "Hello 世界，这是一句中英混排的歌词，用来测试窄窗气泡换行与行数限制。",
			Translation:  "Hello world，这是译文。",
			Romanization: "Hello shijie",
		},
		{At: 10 * time.Second, Text: "下一句"},
	}}
	s.npTab = npTabStage
	s.npStageStyle = npRhythmIndex("cappella")
	s.npOpen = true
	tt := ui.NewTester(ShellView(s), 420, 720)
	tt.Frame()
	img := tt.Image()
	if img.Bounds().Dx() <= 0 || img.Bounds().Dy() <= 0 {
		t.Fatal("群唱窄窗帧为空")
	}
	if !tt.HasText("群唱") {
		t.Fatalf("顶部群唱标识未渲染：%q", tt.Texts())
	}
	if !tt.HasText("Hello") {
		t.Fatalf("当前句正文未渲染：%q", tt.Texts())
	}
	if !tt.HasText("这是译文") {
		t.Fatalf("气泡内译文未渲染：%q", tt.Texts())
	}
}

func TestCappellaSkinLyricStatesRender(t *testing.T) {
	cases := []struct {
		name  string
		state searchState
		want  string
	}{
		{name: "空", state: stateEmpty, want: "暂无歌词"},
		{name: "加载中", state: stateLoading, want: "歌词加载中…"},
		{name: "加载失败", state: stateError, want: "歌词加载失败"},
		{name: "未接入", state: stateUnavailable, want: "未接入歌词服务"},
	}
	for _, tc := range cases {
		tc := tc
		t.Run(tc.name, func(t *testing.T) {
			s, _ := npTestShell(t, ShellDeps{})
			// 关键：先占住歌词曲目，否则 ensureLyrics 会把空态改写成 stateUnavailable。
			s.lyricsSongID = s.nowPlaying.ID
			s.lyricsState = tc.state
			s.npTab = npTabStage
			s.npStageStyle = npRhythmIndex("cappella")
			s.npOpen = true
			tt := ui.NewTester(ShellView(s), 900, 640)
			tt.Frame()
			if s.lyricsState != tc.state {
				t.Fatalf("首帧不应改写歌词状态: got=%v want=%v", s.lyricsState, tc.state)
			}
			if !tt.HasText(tc.want) {
				t.Fatalf("歌词状态 %v 的提示未渲染：%q", tc.state, tt.Texts())
			}
		})
	}
}
