package ui

import (
	"context"
	"testing"

	"probe/domain"
)

func menuLabels(items []cloudyMenuItem) map[string]cloudyMenuItem {
	out := make(map[string]cloudyMenuItem, len(items))
	for _, it := range items {
		out[it.Label] = it
	}
	return out
}

func TestOpenSongMenuHasExpectedItems(t *testing.T) {
	var copied string
	s := newTestShell(ShellDeps{
		Queue:             newLocalQueue(),
		AddPlaylistTracks: func(ctx context.Context, id uint64, songs []domain.SearchSong) error { return nil },
		CopyText:          func(text string) error { copied = text; return nil },
	})
	artistID := uint64(9)
	albumTitle := "叶惠美"
	row := SearchRow{
		Title:   "晴天",
		Artists: "周杰伦",
		Album:   "叶惠美",
		Song: domain.SearchSong{SongSummary: domain.SongSummary{
			ID: "100", Hash: "0123456789abcdef0123456789abcdef", AlbumID: "200",
			AlbumTitle: &albumTitle, Title: "晴天", Artists: []domain.ArtistRef{{ID: &artistID, Name: "周杰伦"}},
		}},
	}
	s.openSongMenu(10, 10, row, func() {})
	if !s.menu.open {
		t.Fatal("菜单未打开")
	}
	labels := menuLabels(s.menu.items)
	for _, want := range []string{"立即播放", "下一首播放", "排队候播", "加入歌单", "歌曲详情", "查看歌手", "查看专辑", "分享", "复制信息"} {
		if _, ok := labels[want]; !ok {
			t.Errorf("歌曲菜单缺少 %q", want)
		}
	}
	if _, ok := labels["从歌单删除"]; ok {
		t.Fatal("无 remove 上下文时不应出现从歌单删除")
	}

	// 排队候播：追加到队尾。
	labels["排队候播"].Do()
	if s.queue.Len() != 1 {
		t.Fatalf("排队候播后队列=%d, want 1", s.queue.Len())
	}

	// 复制信息：把「歌名 - 歌手 - 专辑」写入剪贴板。
	labels["复制信息"].Do()
	if copied != "晴天 - 周杰伦 - 叶惠美" {
		t.Fatalf("复制的歌曲信息 = %q", copied)
	}
}

func TestOpenSongMenuRemoveItem(t *testing.T) {
	s := newTestShell(ShellDeps{Queue: newLocalQueue()})
	removed := false
	row := SearchRow{Title: "x", Song: domain.SearchSong{SongSummary: domain.SongSummary{ID: "1"}}}
	s.openSongMenu(10, 10, row, func() {}, songMenuOptions{remove: func() { removed = true }})
	labels := menuLabels(s.menu.items)
	item, ok := labels["从歌单删除"]
	if !ok {
		t.Fatal("带 remove 上下文时应出现从歌单删除")
	}
	if !item.Danger {
		t.Fatal("从歌单删除应为危险色")
	}
	item.Do()
	if !removed {
		t.Fatal("点击从歌单删除未触发回调")
	}
}
