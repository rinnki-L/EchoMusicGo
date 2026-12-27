package ui

import (
	"strings"
	"testing"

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
