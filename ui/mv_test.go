package ui

import (
	"context"
	"testing"

	"github.com/egoist/mygo/ui"
)

func TestMVUnavailableAndEmpty(t *testing.T) {
	un := newTestShell(ShellDeps{})
	un.page = pageMV
	un.loadMV()
	if un.mvState != stateUnavailable {
		t.Fatalf("缺依赖应 unavailable: %v", un.mvState)
	}
	tt := ui.NewTester(ShellView(un), 960, 720)
	tt.Frame()
	if !tt.HasText("未接入 MV 服务") {
		t.Fatal("未接入文案未渲染")
	}

	emptyUpd := make(chan func(), 8)
	empty := newTestShell(ShellDeps{
		MVCollected: func(context.Context, uint32, uint32) ([]MVRow, error) {
			return nil, nil
		},
		Update: func(fn func()) { emptyUpd <- fn },
	})
	empty.page = pageMV
	empty.loadMV()
	pumpUpdates(t, emptyUpd, func() bool { return empty.mvState == stateEmpty })
}

func TestMVLoadedRendersRows(t *testing.T) {
	updates := make(chan func(), 8)
	s := newTestShell(ShellDeps{
		MVCollected: func(context.Context, uint32, uint32) ([]MVRow, error) {
			return []MVRow{{ID: 1, Title: "收藏的MV", Artist: "歌手", Hash: "h1"}}, nil
		},
		Update: func(fn func()) { updates <- fn },
	})
	s.page = pageMV
	s.loadMV()
	pumpUpdates(t, updates, func() bool { return s.mvState == stateLoaded })
	tt := ui.NewTester(ShellView(s), 960, 720)
	tt.Frame()
	if !tt.HasText("收藏的MV") {
		t.Fatal("MV 行未渲染")
	}
}

func TestMVOpenSetsCurrent(t *testing.T) {
	updates := make(chan func(), 8)
	s := newTestShell(ShellDeps{
		MVOpenURL:    func(context.Context, string) (string, error) { return "http://cdn/v.mp4", nil },
		MVOpenPlayer: func(string) (*ui.VideoPlayer, error) { return nil, nil },
		Update:       func(fn func()) { updates <- fn },
	})
	s.page = pageMV
	s.openMV(MVRow{ID: 7, Title: "MV7", Hash: "h7"})
	pumpUpdates(t, updates, func() bool { return !s.mvBusy && s.mvCurrent != nil })
	if s.mvCurrent.ID != 7 || s.mvURL != "http://cdn/v.mp4" {
		t.Fatalf("open 后状态不符: current=%+v url=%q", s.mvCurrent, s.mvURL)
	}
	if !s.mvCollected {
		t.Fatal("从收藏列表打开应视为已收藏")
	}
}

func TestMVToggleCollect(t *testing.T) {
	updates := make(chan func(), 8)
	var collectedID uint64
	s := newTestShell(ShellDeps{
		MVCollect: func(_ context.Context, id uint64) error { collectedID = id; return nil },
		Update:    func(fn func()) { updates <- fn },
	})
	s.mvCurrent = &MVRow{ID: 9}
	s.mvCollected = false
	s.toggleMVCollect()
	pumpUpdates(t, updates, func() bool { return !s.mvBusy && s.mvCollected })
	if collectedID != 9 || !s.mvCollected {
		t.Fatalf("收藏未生效: id=%d collected=%v", collectedID, s.mvCollected)
	}
}

func TestMVListClickPlays(t *testing.T) {
	updates := make(chan func(), 16)
	s := newTestShell(ShellDeps{
		MVCollected: func(context.Context, uint32, uint32) ([]MVRow, error) {
			return []MVRow{{ID: 9, Title: "MV9", Hash: "h9"}}, nil
		},
		MVOpenURL:    func(context.Context, string) (string, error) { return "http://cdn/v.mp4", nil },
		MVOpenPlayer: func(string) (*ui.VideoPlayer, error) { return nil, nil },
		Update:       func(fn func()) { updates <- fn },
	})
	s.page = pageMV
	s.loadMV()
	pumpUpdates(t, updates, func() bool { return s.mvState == stateLoaded })
	tt := ui.NewTester(ShellView(s), 960, 720)
	tt.Frame()
	// Cloudy 封面卡整卡可点，无障碍名为 MV 标题。
	if err := tt.Click("MV9"); err != nil {
		t.Fatalf("点击 MV 卡片失败: %v", err)
	}
	pumpUpdates(t, updates, func() bool { return s.mvCurrent != nil })
	if s.mvCurrent.ID != 9 {
		t.Fatalf("应打开 MV id=9，实际 %+v", s.mvCurrent)
	}
}
