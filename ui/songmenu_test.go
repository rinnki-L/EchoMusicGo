package ui

import (
	"testing"

	"github.com/egoist/mygo/ui"

	"probe/domain"
)

// Cloudy 歌曲行菜单：从「更多」打开，动作走既有导航/队列/播放路径，
// 不新增后端能力。

func songForMenu() SearchRow {
	song := song("sm1", "菜单测试曲")
	song.Artists = []domain.ArtistRef{{ID: uint64Ptr(7), Name: "测试歌手"}}
	song.AlbumID = "9"
	album := "测试专辑"
	song.AlbumTitle = &album
	return rowOfSong(song)
}

func uint64Ptr(v uint64) *uint64 { return &v }

func TestSongMenuOpensWithCloudyActions(t *testing.T) {
	s := newTestShell(ShellDeps{})
	played := false
	row := songForMenu()
	tt := ui.NewTester(func(c *ui.Context) {
		c.SetTheme(appTheme())
		ui.Row(c).Fill().Padding(20).Children(func() {
			s.songRow(c, c.Theme(), row, 0, false, false, func() { played = true }, nil, true)
		})
		s.cloudyMenu(c)
	}, 600, 200)
	tt.Frame()

	if err := tt.Click("更多"); err != nil {
		t.Fatalf("歌曲行没有「更多」按钮：%v", err)
	}
	tt.Frame()
	for _, want := range []string{"立即播放", "下一首播放", "查看歌手", "查看专辑"} {
		if !tt.HasText(want) {
			t.Errorf("歌曲菜单缺少 %q：%q", want, tt.Texts())
		}
	}
	if err := tt.Click("立即播放"); err != nil {
		t.Fatalf("点「立即播放」失败：%v", err)
	}
	if !played {
		t.Fatal("立即播放未调用行的播放回调")
	}
}

func TestSongMenuNextInsertsAfterCurrent(t *testing.T) {
	q := newLocalQueue(song("q1", "队列一"), song("q2", "队列二"))
	q.SetIndex(0)
	s := newTestShell(ShellDeps{Queue: q})
	row := songForMenu()
	before := s.queue.Len()
	s.openSongMenu(0, 0, row, func() {})
	// 直接找到「下一首播放」的动作并执行：菜单行由 openCloudyMenu 写入状态。
	if len(s.menu.items) == 0 {
		t.Fatal("菜单没有条目")
	}
	for _, it := range s.menu.items {
		if it.Label == "下一首播放" {
			it.Do()
		}
	}
	if got := s.queue.Len(); got != before+1 {
		t.Fatalf("下一首播放后队列长度 = %d, want %d", got, before+1)
	}
	items := s.queue.Items()
	if items[1].ID != row.Song.ID {
		t.Fatalf("「下一首播放」应插在当前曲之后，实际顺序 %s,%s",
			items[0].ID, items[1].ID)
	}
	if got, ok := s.queue.Next(); !ok || got.ID != row.Song.ID {
		t.Fatalf("强制下一首应为插入曲，实际 %+v ok=%v", got, ok)
	}
}
