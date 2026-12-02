package ui

// 少量状态迁移 helper 的单测：评论回复/删除确认开关、登录遮罩关闭、
// 未接入登录服务时的退出分支。都是纯状态变更，不依赖网络/窗口。

import "testing"

func TestCommentReplyDeleteToggles(t *testing.T) {
	s := newTestShell(ShellDeps{})
	s.beginReply(CommentRow{ID: "c1", ThreadID: "t1", UserName: "小明", Content: "你好"})
	if !s.commentReplyActive || s.commentReplyTarget.ID != "c1" {
		t.Fatalf("beginReply 未进入回复态：active=%v target=%q", s.commentReplyActive, s.commentReplyTarget.ID)
	}
	s.cancelReply()
	if s.commentReplyActive {
		t.Fatal("cancelReply 未退出回复态")
	}
	s.requestDelete("c2")
	if s.commentDeleteID != "c2" {
		t.Fatalf("requestDelete 未设置待删 ID：%q", s.commentDeleteID)
	}
	s.cancelDelete()
	if s.commentDeleteID != "" {
		t.Fatal("cancelDelete 未清空待删 ID")
	}
}

func TestCloseLoginAndLogoutUnavailable(t *testing.T) {
	s := newTestShell(ShellDeps{})
	s.loginOpen = true
	s.loginStatus = "等待扫码"
	s.loginStop = make(chan struct{})
	s.closeLogin()
	if s.loginOpen || s.loginStatus != "" || s.loginStop != nil {
		t.Fatalf("closeLogin 未复位：open=%v status=%q stop=%v", s.loginOpen, s.loginStatus, s.loginStop)
	}

	// 未接入登录服务时退出：只提示，不改状态。
	s2 := newTestShell(ShellDeps{})
	s2.logout()
	if s2.notice == "" {
		t.Fatal("未接入登录服务时退出应给出提示")
	}
}
