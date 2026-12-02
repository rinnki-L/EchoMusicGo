package ui

// 「每日推荐」页、「为你推荐」首页底部「风格推荐」区块，以及台历书签
// 点击回归的测试（对应本轮三项改动）。
//
//   - TestDailyPageLayout / TestDailyPageStates：Cloudy dailyPage 的头部
//     （212 封面 + 小标 + 30/800 标题 + 曲目数/口味 + 两个胶囊）与三态；
//   - TestHomeStyleSectionGrid / TestHomeStyleSectionStates：风格推荐与
//     「今日为你推荐」同一套网格（168 列 / Gap 20·28 / 封面卡）+ 胶囊标签；
//   - TestDeckBookmarkClicksDoNotJump：书签命中区不再压到前页卡片，
//     点击四书签只翻台历前页，页面、滚动位置、deck 位置都不跳。

import (
	"context"
	"testing"

	"github.com/egoist/mygo/ui"

	"probe/domain"
)

// ---------- 每日推荐页 ----------

func TestDailyPageLayout(t *testing.T) {
	var played []string
	s := newTestShell(ShellDeps{
		Play: func(ctx context.Context, song domain.SearchSong) error {
			played = append(played, song.Title)
			return nil
		},
	})
	s.page = pageDaily
	s.discoveryStarted = true
	s.loggedIn = true
	s.daily = mapRows([]domain.SearchSong{
		song("d1", "晴天"), song("d2", "夜曲"), song("d3", "稻香"),
	})
	s.dailyState = stateLoaded
	tt := ui.NewTester(ShellView(s), 1100, 900)
	tt.Frame()

	for _, want := range []string{
		"每日推荐", "每日歌曲推荐",
		"3 首 · 根据你的音乐口味生成，每天更新",
		"播放全部", "随机播放",
		"1. 晴天", "2. 夜曲", "3. 稻香",
	} {
		if !tt.HasText(want) {
			t.Fatalf("每日推荐页缺少 %q：%v", want, tt.Texts())
		}
	}

	// 播放全部：整份日推入队并从第一首开始。
	if err := tt.Click("播放全部"); err != nil {
		t.Fatalf("点播放全部失败: %v", err)
	}
	tt.Frame()
	if got := s.queue.Items(); len(got) != 3 || got[0].ID != "d1" {
		t.Fatalf("播放全部队列=%v", got)
	}
	if s.nowPlaying.ID != "d1" {
		t.Fatalf("播放全部 nowPlaying=%q, want d1", s.nowPlaying.ID)
	}
	_ = played
}

func TestDailyPageStateMessages(t *testing.T) {
	cases := []struct {
		name  string
		state searchState
		want  string
	}{
		{"error", stateError, "加载失败"},
		{"empty", stateEmpty, "今天没有每日推荐"},
		{"unavailable", stateUnavailable, "接线后"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			s := newTestShell(ShellDeps{})
			s.page = pageDaily
			s.discoveryStarted = true
			s.loggedIn = true
			s.dailyState = tc.state
			s.dailyErr = "boom"
			tt := ui.NewTester(ShellView(s), 1100, 820)
			tt.Frame()
			if !tt.HasText(tc.want) {
				t.Fatalf("state=%v 缺少 %q：%v", tc.state, tc.want, tt.Texts())
			}
			// 头部标题始终在，三态不吞掉页面骨架。
			if !tt.HasText("每日歌曲推荐") {
				t.Fatalf("state=%v 缺少头部标题：%v", tc.state, tt.Texts())
			}
		})
	}
}

// ---------- 首页底部「风格推荐」 ----------

func homeStyleShell(deps ShellDeps) *Shell {
	s := newTestShell(deps)
	s.page = pageHome
	s.discoveryStarted = true
	s.loggedIn = true
	s.rankState = stateEmpty
	s.topState = stateEmpty
	s.dailyState = stateEmpty
	s.editorState = stateEmpty
	s.newSongState = stateEmpty
	s.newAlbumState = stateEmpty
	return s
}

func TestHomeStyleSectionGrid(t *testing.T) {
	up := newUpdates()
	calls := 0
	s := homeStyleShell(ShellDeps{Update: up.send,
		StyleRecommendations: func(ctx context.Context, tagIDs []string) (*StylePage, error) {
			calls++
			return stylePageOf(song("s1", "风格一"), song("s2", "风格二")), nil
		},
	})
	s.styleGroups = []StyleTagGroupRow{
		{Name: "流派", Tags: []StyleTagRow{{ID: "1", Name: "摇滚", Selected: true}, {ID: "2", Name: "流行"}}},
		{Name: "心情", Tags: []StyleTagRow{{ID: "3", Name: "开心"}}},
	}
	s.styleRows = mapRows([]domain.SearchSong{song("s1", "风格一"), song("s2", "风格二")})
	s.styleState = stateLoaded

	tt := ui.NewTester(ShellView(s), 1400, 1200)
	tt.Frame()
	for _, want := range []string{"风格推荐", "流派", "摇滚", "流行", "开心", "风格一", "风格二"} {
		if !tt.HasText(want) {
			t.Fatalf("风格推荐区块缺少 %q：%v", want, tt.Texts())
		}
	}

	// 胶囊标签点击：切换选择并按新标签重拉（保留原多选语义）。
	if err := tt.Click("流行"); err != nil {
		t.Fatalf("点标签失败: %v", err)
	}
	tt.Frame()
	up.flush(t, 1)
	if calls != 1 {
		t.Fatalf("改标签应重拉一次，实际 %d", calls)
	}
	if ids := s.styleTagIDs(); len(ids) != 2 || ids[0] != "1" || ids[1] != "2" {
		t.Fatalf("标签选择=%v, want [1 2]", ids)
	}
}

func TestHomeStyleSectionStates(t *testing.T) {
	cases := []struct {
		name  string
		state searchState
		want  string
	}{
		{"loading", stateLoading, "加载中"},
		{"error", stateError, "加载失败"},
		{"empty", stateEmpty, "这个偏好组合暂时没有推荐"},
		{"unavailable", stateUnavailable, "接线后"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			s := homeStyleShell(ShellDeps{})
			s.styleGroups = []StyleTagGroupRow{
				{Name: "流派", Tags: []StyleTagRow{{ID: "1", Name: "摇滚", Selected: true}}},
			}
			s.styleState = tc.state
			s.styleErr = "boom"
			tt := ui.NewTester(ShellView(s), 1400, 1000)
			tt.Frame()
			if !tt.HasText(tc.want) {
				t.Fatalf("state=%v 缺少 %q：%v", tc.state, tc.want, tt.Texts())
			}
			if !tt.HasText("风格推荐") || !tt.HasText("摇滚") {
				t.Fatalf("state=%v 应保留标题与筛选行：%v", tc.state, tt.Texts())
			}
		})
	}
}

// ---------- 台历书签点击回归 ----------

// TestDeckBookmarkClicksDoNotJump 回归：点击书签的任意位置（含最左侧），
// 都只翻台历前页，不触发前页卡片的整卡点击（那会导航到详情页并跳走）。
// 另验点击书签不会改变页面滚动位置与 deck 位置。
func TestDeckBookmarkClicksDoNotJump(t *testing.T) {
	// 左边缘点击：书签命中区收窄到 deckTabW 后，最左侧也只属于书签，
	// 不再与前面的整卡按钮重叠。
	for _, tc := range []struct {
		tab    string
		target deckPage
	}{
		{"翻到为你推荐", deckPick},
		{"翻到官方榜单", deckCharts},
		{"翻到私人 FM", deckFM},
	} {
		for _, frac := range []float32{0.15, 0.85} {
			s := deckTestShell()
			tt := ui.NewTester(ShellView(s), 1100, 900)
			tt.Frame()
			tab, ok := tt.Find(tc.tab)
			if !ok {
				t.Fatalf("找不到书签 %q：%v", tc.tab, tt.Texts())
			}
			deckY := s.deck.bounds.Y
			tt.ClickAt(tab.X+tab.W*frac, tab.Y+tab.H/2)
			if !driveDeck(tt, s, tc.target) {
				t.Fatalf("%s frac=%.2f 未翻到目标页：front=%v page=%v",
					tc.tab, frac, s.deck.front, s.page)
			}
			if s.page != pageHome {
				t.Fatalf("%s frac=%.2f 点击书签却跳页：page=%v", tc.tab, frac, s.page)
			}
			if s.deck.bounds.Y != deckY {
				t.Fatalf("%s frac=%.2f deck 位置跳变：%.1f → %.1f",
					tc.tab, frac, deckY, s.deck.bounds.Y)
			}
		}
	}

	// 第四个书签「日推」：从别的页翻回每日推荐，同样只翻页不跳页。
	{
		s := deckTestShell()
		s.deck.front = deckPick
		tt := ui.NewTester(ShellView(s), 1100, 900)
		tt.Frame()
		tab, ok := tt.Find("翻到每日推荐")
		if !ok || tab.W == 0 {
			t.Fatalf("找不到日推书签或几何为 0：%+v ok=%v", tab, ok)
		}
		tt.ClickAt(tab.X+tab.W*0.15, tab.Y+tab.H/2)
		if !driveDeck(tt, s, deckDaily) {
			t.Fatalf("日推书签未翻回每日推荐：front=%v page=%v", s.deck.front, s.page)
		}
		if s.page != pageHome {
			t.Fatalf("日推书签点击却跳页：page=%v", s.page)
		}
	}

	// 滚动后点击书签：页面滚动位置必须保持（不自动往下滚、不跳回顶部）。
	for _, tc := range []struct {
		tab    string
		target deckPage
	}{
		{"翻到官方榜单", deckCharts},
		{"翻到私人 FM", deckFM},
	} {
		s := deckTestShell()
		tt := ui.NewTester(ShellView(s), 900, 500) // 矮窗，确保页面可滚动
		tt.Frame()
		tt.Scroll(450, 250, 0, 160)
		tt.Frame()
		anchor, ok := tt.Find("今日为你推荐")
		if !ok {
			t.Fatalf("找不到滚动锚点：%v", tt.Texts())
		}
		deckY := s.deck.bounds.Y
		if err := tt.Click(tc.tab); err != nil {
			t.Fatalf("点击书签 %q 失败: %v", tc.tab, err)
		}
		if !driveDeck(tt, s, tc.target) {
			t.Fatalf("%s 未翻到目标页：front=%v", tc.tab, s.deck.front)
		}
		if s.page != pageHome {
			t.Fatalf("%s 点击书签却跳页：page=%v", tc.tab, s.page)
		}
		if s.deck.bounds.Y != deckY {
			t.Fatalf("%s deck 位置跳变：%.1f → %.1f", tc.tab, deckY, s.deck.bounds.Y)
		}
		after, ok := tt.Find("今日为你推荐")
		if !ok {
			t.Fatalf("%s 滚动锚点消失", tc.tab)
		}
		if after.Y != anchor.Y {
			t.Fatalf("%s 页面滚动位置跳变：%.1f → %.1f", tc.tab, anchor.Y, after.Y)
		}
	}
}
