package ui

import (
	"context"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"probe/domain"
)

func TestSongShareTargetFromRow(t *testing.T) {
	hash := "0123456789abcdef0123456789abcdef"
	row := SearchRow{Song: domain.SearchSong{SongSummary: domain.SongSummary{
		ID: "123", Hash: strings.ToUpper(hash), AlbumID: "456", Title: "歌",
	}}}
	target, ok := songShareTarget(row)
	if !ok {
		t.Fatal("有效 hash 应能构造分享目标")
	}
	if target.Kind != "song" || target.ID != hash {
		t.Fatalf("目标 = %+v", target)
	}
	if target.Query["albumId"] != "456" || target.Query["albumAudioId"] != "123" {
		t.Fatalf("query = %+v", target.Query)
	}
	// 缺 hash 或非 32 位时不可分享。
	bad := SearchRow{Song: domain.SearchSong{SongSummary: domain.SongSummary{Hash: "abc"}}}
	if _, ok := songShareTarget(bad); ok {
		t.Fatal("短 hash 不应可分享")
	}
}

func TestDoShareNoticesAndCallsDep(t *testing.T) {
	var got ShareTarget
	var gotTitle string
	s := newTestShell(ShellDeps{ShareCopy: func(target ShareTarget, title string) error {
		got, gotTitle = target, title
		return nil
	}})
	s.doShare(ShareTarget{Kind: "album", ID: "9"}, "某专辑")
	if got.Kind != "album" || got.ID != "9" || gotTitle != "某专辑" {
		t.Fatalf("依赖未收到正确目标: %+v %q", got, gotTitle)
	}
	if s.notice != "分享链接已复制" {
		t.Fatalf("成功提示 = %q", s.notice)
	}

	// 未接入时给未接入提示。
	s2 := newTestShell(ShellDeps{})
	s2.doShare(ShareTarget{Kind: "album", ID: "9"}, "")
	if !strings.Contains(s2.notice, "未接入分享服务") {
		t.Fatalf("未接入提示 = %q", s2.notice)
	}
}

func TestOpenShareFromClipboardNavigatesAlbum(t *testing.T) {
	s := newTestShell(ShellDeps{
		ReadClipboard: func() (string, error) {
			return "看这个 https://hoowhoami.github.io/EchoMusicNext/share/?id=88&type=album 很好", nil
		},
		ParseShareTarget: func(text string) (ShareTarget, bool) {
			return ShareTarget{Kind: "album", ID: "88"}, true
		},
	})
	s.openShareFromClipboard()
	if s.page != pageAlbum {
		t.Fatalf("应导航到专辑页，实际 %v", s.page)
	}
	if s.albumID != 88 {
		t.Fatalf("albumID = %d", s.albumID)
	}
}

func TestShareCurrentHelpers(t *testing.T) {
	var got ShareTarget
	s := newTestShell(ShellDeps{ShareCopy: func(target ShareTarget, title string) error {
		got = target
		return nil
	}})
	s.albumID = 12
	s.albumTitle = "专辑X"
	s.shareAlbumCurrent()
	if got.Kind != "album" || got.ID != "12" {
		t.Fatalf("专辑分享目标=%+v", got)
	}
	s.artistID = 34
	s.artistName = "歌手Y"
	s.shareArtistCurrent()
	if got.Kind != "artist" || got.ID != "34" {
		t.Fatalf("歌手分享目标=%+v", got)
	}
	s.detailRow = PlaylistRow{GlobalID: "collection_3_1_2_0", Title: "歌单Z"}
	s.sharePlaylistCurrent()
	if got.Kind != "playlist" || got.ID != "collection_3_1_2_0" {
		t.Fatalf("歌单分享目标=%+v", got)
	}
	// 无公开标识的歌单如实提示。
	s.detailRow = PlaylistRow{Title: "无标识"}
	s.notice = ""
	s.sharePlaylistCurrent()
	if !strings.Contains(s.notice, "没有可分享的公开标识") {
		t.Fatalf("无标识歌单提示=%q", s.notice)
	}
}

func TestAddSongToPlaylistMenuNoPlaylists(t *testing.T) {
	s := newTestShell(ShellDeps{
		AddPlaylistTracks: func(_ context.Context, _ uint64, _ []domain.SearchSong) error { return nil },
	})
	s.libraryState = stateLoaded
	s.openAddSongToPlaylistMenu(10, 10, domain.SearchSong{})
	if s.notice == "" {
		t.Fatal("没有自建歌单时应给提示")
	}
}

func TestAddSongToPlaylistNotice(t *testing.T) {
	var gotID atomic.Uint64
	s := newTestShell(ShellDeps{
		AddPlaylistTracks: func(_ context.Context, id uint64, _ []domain.SearchSong) error {
			gotID.Store(id)
			return nil
		},
	})
	s.addSongToPlaylist(99, "目标", domain.SearchSong{})
	deadline := time.Now().Add(2 * time.Second)
	for gotID.Load() == 0 && time.Now().Before(deadline) {
		time.Sleep(5 * time.Millisecond)
	}
	s.updateGate.frame()()
	if gotID.Load() != 99 || !strings.Contains(s.notice, "已加入") {
		t.Fatalf("加歌失败 id=%d notice=%q", gotID.Load(), s.notice)
	}
}
