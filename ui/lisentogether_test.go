package ui

// 一起听页的帧测试：未登录引导、未接入、发现列表三态、房间内队列/聊天/成员。

import (
	"context"
	"errors"
	"testing"

	"github.com/egoist/mygo/ui"

	"probe/domain"
)

func u64p(v uint64) *uint64 { return &v }

func TestListenTogetherLoggedOutGuidance(t *testing.T) {
	s := newTestShell(ShellDeps{})
	s.loggedIn = false
	s.page = pageListenTogether
	s.ensureListenTogether()
	if s.ltRooms != nil || s.ltRoomsState != stateIdle {
		t.Fatalf("未登录应清空: rooms=%v state=%v", s.ltRooms, s.ltRoomsState)
	}
	tt := ui.NewTester(ShellView(s), 1000, 700)
	tt.Frame()
	if !tt.HasText("扫码登录") {
		t.Fatalf("缺少登录引导：%q", tt.Texts())
	}
}

func TestListenTogetherUnavailable(t *testing.T) {
	s := newTestShell(ShellDeps{})
	s.loggedIn = true
	s.page = pageListenTogether
	s.ensureListenTogether()
	if s.ltRoomsState != stateUnavailable {
		t.Fatalf("deps 为 nil 应 unavailable: %v", s.ltRoomsState)
	}
	tt := ui.NewTester(ShellView(s), 1000, 700)
	tt.Frame()
	if !tt.HasText("未接入一起听服务") {
		t.Fatalf("缺少未接入提示：%q", tt.Texts())
	}
}

func TestApplyListenRoomsStates(t *testing.T) {
	s := newTestShell(ShellDeps{})
	s.ltRoomsGen = 7
	s.applyListenRooms(7, &LTDiscoverView{}, nil)
	if s.ltRoomsState != stateEmpty {
		t.Fatalf("空列表应 empty: %v", s.ltRoomsState)
	}
	s.applyListenRooms(7, &LTDiscoverView{Items: []LTRoomCard{{ID: "r1"}}}, nil)
	if s.ltRoomsState != stateLoaded || len(s.ltRooms.Items) != 1 {
		t.Fatalf("有项应 loaded: %v", s.ltRoomsState)
	}
	s.applyListenRooms(7, nil, errors.New("boom"))
	if s.ltRoomsState != stateError || s.ltRoomsErr == "" {
		t.Fatalf("错误应 error: %v %q", s.ltRoomsState, s.ltRoomsErr)
	}
	// 过期 gen 不覆盖。
	s.ltRoomsState = stateLoaded
	s.applyListenRooms(6, nil, errors.New("stale"))
	if s.ltRoomsState != stateLoaded {
		t.Fatalf("过期 gen 不应覆盖: %v", s.ltRoomsState)
	}
}

func TestListenTogetherRoomsRender(t *testing.T) {
	s := newTestShell(ShellDeps{})
	s.loggedIn = true
	s.page = pageListenTogether
	s.ltRoomsState = stateLoaded
	s.ltRooms = &LTDiscoverView{Items: []LTRoomCard{{ID: "r1", Name: "房间A", OwnerName: "甲", MemberCount: u64p(3)}}}
	tt := ui.NewTester(ShellView(s), 1000, 700)
	tt.Frame()
	for _, want := range []string{"房间A", "加入", "房主 甲", "3 人"} {
		if !tt.HasText(want) {
			t.Fatalf("发现页缺少 %q：%q", want, tt.Texts())
		}
	}
}

func TestListenTogetherRoomSections(t *testing.T) {
	s := newTestShell(ShellDeps{})
	s.loggedIn = true
	s.page = pageListenTogether
	s.ltRoomID = "r1"
	s.ltRoomState = stateLoaded
	s.ltRoom = &LTRoomView{
		ID: "r1", Name: "我的房", OwnerName: "甲", IsOwner: true, ChatEnabled: true,
		MemberCount: u64p(2),
		Queue:       []domain.SearchSong{song("1", "队列曲")},
		Members:     []LTMember{{ID: "u2", Name: "成员乙"}},
		Chat:        []LTChatMessageView{{AuthorName: "甲", Text: "你好呀"}},
	}
	s.ltNowPlaying = &LTNowPlaying{Title: "正在播放", SongID: "S"}

	// 队列页签
	s.ltRoomTab = 0
	tt := ui.NewTester(ShellView(s), 1000, 700)
	tt.Frame()
	if !tt.HasText("我的房") || !tt.HasText("队列曲") || !tt.HasText("正在听：正在播放") {
		t.Fatalf("队列页缺少：%q", tt.Texts())
	}

	// 聊天页签
	s.ltRoomTab = 1
	tt = ui.NewTester(ShellView(s), 1000, 700)
	tt.Frame()
	if !tt.HasText("甲: 你好呀") {
		t.Fatalf("聊天页缺少消息：%q", tt.Texts())
	}

	// 成员页签
	s.ltRoomTab = 2
	tt = ui.NewTester(ShellView(s), 1000, 700)
	tt.Frame()
	if !tt.HasText("成员乙") {
		t.Fatalf("成员页缺少成员：%q", tt.Texts())
	}
}

func TestLeaveListenRoomResets(t *testing.T) {
	s := newTestShell(ShellDeps{Update: func(fn func()) { fn() }})
	s.loggedIn = true
	s.ltRoomID = "r1"
	s.ltRoom = &LTRoomView{ID: "r1"}
	s.deps.ListenTogetherLeave = func(_ context.Context, _ string) error { return nil }
	s.leaveListenRoom(false)
	if s.ltRoomID != "" || s.ltRoom != nil || s.ltRoomState != stateIdle {
		t.Fatalf("离开应重置: id=%q room=%v state=%v", s.ltRoomID, s.ltRoom, s.ltRoomState)
	}
}

func TestSendListenChatGuarded(t *testing.T) {
	s := newTestShell(ShellDeps{Update: func(fn func()) { fn() }})
	s.ltRoom = nil
	s.ltChatInput = "hi"
	s.sendListenChat() // 无房间 → 直接返回，不 panic
	if s.ltChatInput != "hi" {
		t.Fatalf("应在无房间时保留输入: %q", s.ltChatInput)
	}
}
