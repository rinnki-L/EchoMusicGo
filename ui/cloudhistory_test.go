package ui

// 云端播放历史页签的帧测试：页签切换、行渲染、加载更多、未登录/未接入。

import (
	"context"
	"errors"
	"sync/atomic"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"
)

func cloudItem(id, title string, plays uint64, at time.Time) CloudHistoryItem {
	count := plays
	return CloudHistoryItem{
		Song:      song(id, title),
		PlayCount: &count,
		PlayedAt:  at,
	}
}

func TestRecentCloudTabRendersRows(t *testing.T) {
	s := newTestShell(ShellDeps{})
	s.loggedIn = true
	s.page = pageRecent
	s.recentTab = 1
	s.cloudHistoryState = stateLoaded
	s.cloudHistoryRows = []CloudHistoryItem{
		cloudItem("1", "晴天", 5, time.Now().Add(-90*time.Minute)),
	}
	tt := ui.NewTester(ShellView(s), 900, 600)
	tt.Frame()
	if !tt.HasText("晴天  ·  歌手  ·  播放 5 次 · 1 小时前") {
		t.Fatalf("云端行文案不符：%q", tt.Texts())
	}
	// 云端页签不提供「清空历史」（那是本机 SQLite 的操作）。
	if tt.HasText("清空历史") {
		t.Fatal("云端页签不应显示清空历史")
	}
}

func TestRecentCloudTabAnonAndUnavailable(t *testing.T) {
	anon := newTestShell(ShellDeps{})
	anon.page = pageRecent
	anon.recentTab = 1
	tt := ui.NewTester(ShellView(anon), 900, 600)
	tt.Frame()
	if !tt.HasText("云端播放历史需要酷狗账号") || !tt.HasText("扫码登录") {
		t.Fatalf("未登录应显示登录引导：%q", tt.Texts())
	}

	un := newTestShell(ShellDeps{})
	un.loggedIn = true
	un.page = pageRecent
	un.recentTab = 1
	un.loadCloudHistory("", false)
	if un.cloudHistoryState != stateUnavailable {
		t.Fatalf("nil 依赖应为 unavailable，实际 %v", un.cloudHistoryState)
	}
	tt = ui.NewTester(ShellView(un), 900, 600)
	tt.Frame()
	if !tt.HasText("未接入云端播放历史服务") {
		t.Fatal("unavailable 态未提示未接入")
	}
}

func TestRecentCloudTabLoadsAndMore(t *testing.T) {
	up := newUpdates()
	var calls int32
	s := newTestShell(ShellDeps{
		Update: up.send,
		CloudHistory: func(ctx context.Context, cursor string) (*CloudHistoryPage, error) {
			n := atomic.AddInt32(&calls, 1)
			if n == 1 {
				if cursor != "" {
					t.Errorf("首页游标应为空，实际 %q", cursor)
				}
				return &CloudHistoryPage{
					Items:   []CloudHistoryItem{cloudItem("1", "晴天", 5, time.Now())},
					Cursor:  "C1",
					HasMore: true,
				}, nil
			}
			if cursor != "C1" {
				t.Errorf("加载更多应带上一页游标，实际 %q", cursor)
			}
			return &CloudHistoryPage{
				Items:   []CloudHistoryItem{cloudItem("2", "七里香", 2, time.Now())},
				Cursor:  "C2",
				HasMore: false,
			}, nil
		},
	})
	s.loggedIn = true
	s.page = pageRecent
	s.recentTab = 1

	tt := ui.NewTester(ShellView(s), 900, 600)
	tt.Frame() // 首帧 ensureCloudHistory → 发起请求
	up.flush(t, 1)
	tt.Frame()
	if !tt.HasText("晴天") || !tt.HasText("加载更多") {
		t.Fatalf("首屏渲染不符：%q", tt.Texts())
	}

	if err := tt.Click("加载更多"); err != nil {
		t.Fatalf("点击加载更多失败: %v", err)
	}
	tt.Frame()
	up.flush(t, 1)
	tt.Frame()
	if len(s.cloudHistoryRows) != 2 || !tt.HasText("七里香") {
		t.Fatalf("加载更多未追加：rows=%d", len(s.cloudHistoryRows))
	}
	if tt.HasText("加载更多") {
		t.Fatal("没有更多时应收起按钮")
	}
	if atomic.LoadInt32(&calls) != 2 {
		t.Fatalf("应请求两页，实际 %d", calls)
	}
}

func TestRecentCloudTabError(t *testing.T) {
	up := newUpdates()
	s := newTestShell(ShellDeps{
		Update: up.send,
		CloudHistory: func(ctx context.Context, cursor string) (*CloudHistoryPage, error) {
			return nil, errors.New("网络请求失败")
		},
	})
	s.loggedIn = true
	s.page = pageRecent
	s.recentTab = 1
	tt := ui.NewTester(ShellView(s), 900, 600)
	tt.Frame()
	up.flush(t, 1)
	tt.Frame()
	if !tt.HasText("加载失败：网络请求失败") {
		t.Fatalf("error 态未显示原因：%q", tt.Texts())
	}
}

func TestRecentTabSwitchResetsClearConfirm(t *testing.T) {
	s := newTestShell(ShellDeps{})
	s.loggedIn = true
	s.page = pageRecent
	s.recentTab = 0
	s.recentState = stateLoaded
	s.recentClearConfirm = true
	s.recentRows = []RecentPlayRow{recentRow("1", "晴天", time.Now(), true)}
	tt := ui.NewTester(ShellView(s), 900, 600)
	tt.Frame()
	if !tt.HasText("确认清空") {
		t.Fatal("本机页签应可进入清空确认")
	}
	if err := tt.Click("云端"); err != nil {
		t.Fatalf("切换云端页签失败: %v", err)
	}
	tt.Frame()
	if s.recentTab != 1 {
		t.Fatalf("页签应切到云端，实际 %d", s.recentTab)
	}
	if tt.HasText("确认清空") {
		t.Fatal("云端页签不应显示清空确认")
	}
}
