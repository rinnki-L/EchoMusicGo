package ui

import (
	"context"
	"testing"

	"github.com/egoist/mygo/ui"
)

// 曲目详情页按 Cloudy 页头：accent 类型小标 + 30/800 标题 + 计数行 + 动作胶囊。
func TestTracksPageShowsCloudyDetailHeader(t *testing.T) {
	s := newTestShell(ShellDeps{})
	s.beginTracks("榜单", "飙升榜", "每日更新")
	s.tracksRows = []SearchRow{
		{Title: "一", Artists: "歌手", Song: song("1", "一")},
		{Title: "二", Artists: "歌手", Song: song("2", "二")},
	}
	s.tracksState = stateLoaded

	tt := ui.NewTester(ShellView(s), 1100, 720)
	tt.Frame()
	for _, want := range []string{"榜单", "飙升榜", "共 2 首", "播放全部", "随机播放"} {
		if !tt.HasText(want) {
			t.Errorf("曲目详情页缺少 %q", want)
		}
	}
	if err := tt.Click("随机播放"); err != nil {
		t.Fatalf("点击随机播放失败: %v", err)
	}
	tt.Frame()
	if s.queue.Len() != 2 {
		t.Fatalf("随机播放后队列 = %d 首, want 2", s.queue.Len())
	}
}

// 歌单详情页同样走 Cloudy 页头与计数行；自建歌单保留管理动作。
func TestPlaylistPageShowsCloudyDetailHeader(t *testing.T) {
	s := newTestShell(ShellDeps{
		RenamePlaylist:       func(_ context.Context, _ uint64, _ string, _ uint64, _ int64) error { return nil },
		SortPlaylistTracks:   func(_ context.Context, _ uint64, _ uint64, _ []uint64) error { return nil },
		RemovePlaylistTracks: func(_ context.Context, _ uint64, _ []uint64) error { return nil },
	})
	// 用测试助手构造可写歌单（详情行 + file_id + loaded）。
	ownedDetail(s, 11, 22)
	s.detailRow.CoverURL = ""
	tt := ui.NewTester(ShellView(s), 1100, 720)
	tt.Frame()
	for _, want := range []string{"自建歌单", "我的歌单", "共 2 首", "播放全部", "随机播放", "重命名", "移出", "排序 · 默认顺序"} {
		if !tt.HasText(want) {
			t.Errorf("歌单详情页缺少 %q", want)
		}
	}
}
