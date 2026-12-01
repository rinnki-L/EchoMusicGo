package ui

// 「歌手分类」页的帧测试：筛选、分组渲染、点卡进歌手详情、三态。

import (
	"context"
	"errors"
	"sync/atomic"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"

	"probe/domain"
)

// flushUntil 逐个执行后台回调，直到条件成立。封面下载失败也会走 Update，
// 与数据回调共用同一条通道，因此不能按「第 N 个回调」计数。
func flushUntil(t *testing.T, up *updates, cond func() bool) {
	t.Helper()
	deadline := time.After(3 * time.Second)
	for !cond() {
		select {
		case fn := <-up.ch:
			fn()
		case <-deadline:
			t.Fatal("后台回调超时，条件未成立")
		}
	}
}

func artistDirectoryFixture() *ArtistDirectoryPage {
	songCount := uint64(300)
	fans := uint64(1000)
	return &ArtistDirectoryPage{
		Groups: []ArtistGroupRow{{
			Label: "华语男歌手",
			Artists: []ArtistCardRow{
				{ID: 5, Name: "周杰伦", CoverURL: "https://img.example/a.jpg", SongCount: &songCount, Fans: &fans},
				{ID: 0, Name: "无 ID 的歌手"},
			},
		}},
		SexFilters: []ArtistFilterRow{
			{Label: "全部", Sex: 0},
			{Label: "男", Sex: 1},
		},
		TypeFilters: []ArtistFilterRow{
			{Label: "全部", Category: 0, Musician: 0},
			{Label: "流行", Category: 1, Musician: 0},
		},
	}
}

func TestArtistDirectoryUnavailable(t *testing.T) {
	s := newTestShell(ShellDeps{})
	s.page = pageArtists
	s.ensureArtistDirectory()
	if s.artistDirState != stateUnavailable {
		t.Fatalf("nil 依赖应为 unavailable，实际 %v", s.artistDirState)
	}
	tt := ui.NewTester(ShellView(s), 900, 600)
	tt.Frame()
	if !tt.HasText("未接入歌手目录服务") {
		t.Fatal("unavailable 态未提示未接入")
	}
}

func TestArtistDirectoryRendersAndOpensArtist(t *testing.T) {
	up := newUpdates()
	var lastSex, lastCategory, lastMusician atomic.Uint32
	s := newTestShell(ShellDeps{
		Update: up.send,
		ArtistDirectory: func(ctx context.Context, sex, category, musician uint32) (*ArtistDirectoryPage, error) {
			lastSex.Store(sex)
			lastCategory.Store(category)
			lastMusician.Store(musician)
			return artistDirectoryFixture(), nil
		},
		ArtistDetail: func(ctx context.Context, id uint64) (*ArtistInfo, error) {
			return &ArtistInfo{ID: id, Name: "周杰伦"}, nil
		},
		ArtistSongs: func(ctx context.Context, id uint64, page, size uint32) (*domain.Page[domain.SearchSong], error) {
			return &domain.Page[domain.SearchSong]{}, nil
		},
	})
	s.page = pageArtists

	tt := ui.NewTester(ShellView(s), 1000, 700)
	tt.Frame()
	flushUntil(t, up, func() bool { return s.artistDirState == stateLoaded })
	tt.Frame()

	if lastSex.Load() != 0 || lastCategory.Load() != 0 || lastMusician.Load() != 0 {
		t.Fatalf("首屏应请求全部（0/0/0），实际 %d/%d/%d", lastSex.Load(), lastCategory.Load(), lastMusician.Load())
	}
	for _, want := range []string{"华语男歌手", "周杰伦", "300 首 · 1000 粉丝", "全部", "男", "流行"} {
		if !tt.HasText(want) {
			t.Fatalf("目录页缺少 %q：%q", want, tt.Texts())
		}
	}
	if s.artistDirSex != 0 || s.artistDirType != 0 {
		t.Fatalf("默认应选中「全部」项：sex=%d type=%d", s.artistDirSex, s.artistDirType)
	}

	// 切「男」：带新的 sex 重新请求。
	if err := tt.Click("男"); err != nil {
		t.Fatalf("点击性别筛选失败: %v", err)
	}
	tt.Frame()
	flushUntil(t, up, func() bool { return lastSex.Load() == 1 && s.artistDirState == stateLoaded })
	if lastSex.Load() != 1 || lastCategory.Load() != 0 || lastMusician.Load() != 0 {
		t.Fatalf("筛选后参数不符：%d/%d/%d", lastSex.Load(), lastCategory.Load(), lastMusician.Load())
	}
	tt.Frame()

	// 点歌手卡进详情。
	if err := tt.Click("周杰伦"); err != nil {
		t.Fatalf("点击歌手卡失败: %v", err)
	}
	tt.Frame()
	if s.page != pageArtist || s.artistID != 5 {
		t.Fatalf("应进歌手详情：page=%v id=%d", s.page, s.artistID)
	}
	if len(s.back) == 0 || s.back[len(s.back)-1].p != pageArtists {
		t.Fatalf("返回栈应记录歌手目录页：%+v", s.back)
	}
}

func TestArtistDirectoryInvalidCardID(t *testing.T) {
	s := newTestShell(ShellDeps{})
	s.page = pageArtists
	s.artistDir = artistDirectoryFixture()
	s.artistDirState = stateLoaded
	tt := ui.NewTester(ShellView(s), 900, 600)
	tt.Frame()
	if err := tt.Click("无 ID 的歌手"); err != nil {
		t.Fatalf("点击无 ID 卡失败: %v", err)
	}
	tt.Frame()
	if s.page != pageArtists {
		t.Fatalf("ID 无效不应切页，实际 %v", s.page)
	}
	if s.notice == "" {
		t.Fatal("ID 无效应给提示")
	}
}

func TestArtistDirectoryStates(t *testing.T) {
	// empty
	empty := newTestShell(ShellDeps{})
	empty.page = pageArtists
	empty.artistDir = &ArtistDirectoryPage{}
	empty.artistDirState = stateEmpty
	tt := ui.NewTester(ShellView(empty), 900, 600)
	tt.Frame()
	if !tt.HasText("这个筛选组合没有歌手") {
		t.Fatal("空态文案缺失")
	}

	// error：只给简要原因
	errored := newTestShell(ShellDeps{})
	errored.page = pageArtists
	errored.artistDirState = stateError
	errored.artistDirErr = "网络连接失败"
	tt = ui.NewTester(ShellView(errored), 900, 600)
	tt.Frame()
	if !tt.HasText("加载失败：网络连接失败") {
		t.Fatal("error 态未显示原因")
	}
}

func TestArtistDirectoryLoadErrorLeavesPageUsable(t *testing.T) {
	up := newUpdates()
	s := newTestShell(ShellDeps{
		Update: up.send,
		ArtistDirectory: func(ctx context.Context, sex, category, musician uint32) (*ArtistDirectoryPage, error) {
			return nil, errors.New("网络请求失败")
		},
	})
	s.page = pageArtists
	s.ensureArtistDirectory()
	up.flush(t, 1)
	if s.artistDirState != stateError || s.artistDirErr != "网络请求失败" {
		t.Fatalf("错误未落地: state=%v err=%q", s.artistDirState, s.artistDirErr)
	}
	tt := ui.NewTester(ShellView(s), 900, 600)
	tt.Frame()
	if !tt.HasText("刷新") {
		t.Fatal("错误态应保留刷新入口")
	}
}
