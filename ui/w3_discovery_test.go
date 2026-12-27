package ui

import (
	"errors"
	"testing"

	"probe/domain"
)

func TestFreeListenApplyPages(t *testing.T) {
	q := newLocalQueue()
	s := newTestShell(ShellDeps{Queue: q})
	s.freeListenGen = 1

	// 第一页 2 首、还有下一页。
	s.applyFreeListen(1, 1, &FreeListenResult{
		Songs: []domain.SearchSong{song("1", "甲"), song("2", "乙")}, CardTitle: "AI 精选", HasMore: true,
	}, nil)
	if s.freeListenState != stateLoaded || len(s.freeListenRows) != 2 || !s.freeListenHasMore {
		t.Fatalf("page1: state=%v rows=%d hasMore=%v", s.freeListenState, len(s.freeListenRows), s.freeListenHasMore)
	}
	if s.freeListenTitle != "AI 精选" || s.freeListenPageNum != 1 {
		t.Fatalf("page1 meta: title=%q page=%d", s.freeListenTitle, s.freeListenPageNum)
	}

	// 第二页 1 首、到底。
	s.applyFreeListen(1, 2, &FreeListenResult{
		Songs: []domain.SearchSong{song("3", "丙")}, HasMore: false,
	}, nil)
	if len(s.freeListenRows) != 3 || s.freeListenHasMore || s.freeListenPageNum != 2 {
		t.Fatalf("page2: rows=%d hasMore=%v page=%d", len(s.freeListenRows), s.freeListenHasMore, s.freeListenPageNum)
	}

	// 结果接队列可播放。
	s.playRows(s.freeListenRows, 2)
	if q.Len() != 3 || q.Index() != 2 || s.nowPlaying.ID != "3" {
		t.Fatalf("play: len=%d idx=%d now=%q", q.Len(), q.Index(), s.nowPlaying.ID)
	}
}

func TestFreeListenErrorAndEmpty(t *testing.T) {
	s := newTestShell(ShellDeps{})
	s.freeListenGen = 5
	s.applyFreeListen(5, 1, nil, errors.New("boom"))
	if s.freeListenState != stateError || s.freeListenErr == "" {
		t.Fatalf("error state=%v err=%q", s.freeListenState, s.freeListenErr)
	}
	s.applyFreeListen(5, 1, &FreeListenResult{}, nil)
	if s.freeListenState != stateEmpty {
		t.Fatalf("empty state=%v", s.freeListenState)
	}
	// 迟到响应被代号丢弃。
	s.freeListenState = stateIdle
	s.applyFreeListen(4, 1, &FreeListenResult{Songs: []domain.SearchSong{song("9", "旧")}}, nil)
	if s.freeListenState != stateIdle {
		t.Fatalf("stale gen should be dropped, state=%v", s.freeListenState)
	}
}

func TestEnsureFreeListenUnavailable(t *testing.T) {
	s := newTestShell(ShellDeps{})
	s.ensureFreeListen()
	if s.freeListenState != stateUnavailable {
		t.Fatalf("nil dep should be unavailable, got %v", s.freeListenState)
	}
}

func TestDiscoveryCardsApplyAndOpen(t *testing.T) {
	s := newTestShell(ShellDeps{})
	s.discoveryCardsGen = 1

	card := DiscoveryCardView{
		Title: "热门", Description: "榜单",
		Songs: []domain.SearchSong{song("1", "甲"), song("2", "乙")},
		Groups: []DiscoveryGroupView{
			{Title: "摇滚", SongCount: 2, Songs: []domain.SearchSong{song("1", "甲")}},
		},
	}
	s.applyDiscoveryCards(1, []DiscoveryCardView{card}, nil)
	if s.discoveryCardsState != stateLoaded || len(s.discoveryCards) != 1 {
		t.Fatalf("apply: state=%v n=%d", s.discoveryCardsState, len(s.discoveryCards))
	}

	s.page = pageHome
	s.openCardList(s.discoveryCards[0])
	if s.page != pageTracks || s.tracksState != stateLoaded || len(s.tracksRows) != 2 || s.tracksTitle != "热门" {
		t.Fatalf("open card list: page=%v state=%v rows=%d title=%q", s.page, s.tracksState, len(s.tracksRows), s.tracksTitle)
	}

	s.openCardGroupList(s.discoveryCards[0], 0)
	if len(s.tracksRows) != 1 || s.tracksTitle != "摇滚" {
		t.Fatalf("open group: rows=%d title=%q", len(s.tracksRows), s.tracksTitle)
	}

	// 空卡不进列表，给提示。
	s.notice = ""
	s.openCardList(DiscoveryCardView{Title: "空"})
	if s.notice == "" {
		t.Fatal("empty card should give notice")
	}
}

func TestDiscoveryCardsErrorAndEmpty(t *testing.T) {
	s := newTestShell(ShellDeps{})
	s.discoveryCardsGen = 3
	s.applyDiscoveryCards(3, nil, errors.New("x"))
	if s.discoveryCardsState != stateError || s.discoveryCardsErr == "" {
		t.Fatalf("error: state=%v err=%q", s.discoveryCardsState, s.discoveryCardsErr)
	}
	s.applyDiscoveryCards(3, nil, nil)
	if s.discoveryCardsState != stateEmpty {
		t.Fatalf("empty: state=%v", s.discoveryCardsState)
	}
}
