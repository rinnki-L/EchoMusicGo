package ui

import (
	"context"
	"strings"
	"testing"

	"github.com/egoist/mygo/ui"
)

func songInfoShell(deps ShellDeps) *Shell {
	s := newTestShell(deps)
	s.page = pageSongInfo
	s.songInfoSongID = 777
	s.songInfoState = stateLoaded
	s.songInfo = &SongInfo{}
	return s
}

func TestCommentsUnavailableAndEmpty(t *testing.T) {
	un := songInfoShell(ShellDeps{})
	un.commentState = stateUnavailable
	un.commentErr = "未接入评论服务"
	tt := ui.NewTester(ShellView(un), 960, 720)
	tt.Frame()
	if !tt.HasText("未接入评论服务") {
		t.Fatal("未接入文案未渲染")
	}

	empty := songInfoShell(ShellDeps{Comments: func(context.Context, string, string, uint32, uint32) ([]CommentRow, string, uint64, error) {
		return nil, "999", 0, nil
	}})
	empty.commentState = stateEmpty
	tt2 := ui.NewTester(ShellView(empty), 960, 720)
	tt2.Frame()
	if !tt2.HasText("还没有评论") {
		t.Fatal("空态文案未渲染")
	}
}

func TestCommentsLoadedRenders(t *testing.T) {
	s := songInfoShell(ShellDeps{
		DeleteComment: func(context.Context, string, string, string, string) error { return nil },
	})
	s.loggedIn = true
	s.commentState = stateLoaded
	s.commentsResourceID = "999"
	replyCount := uint64(2)
	s.comments = []CommentRow{
		{ID: "c1", ThreadID: "t1", UserName: "我", Content: "我的评论", Mine: true, ReplyCount: &replyCount},
		{ID: "c2", ThreadID: "t2", UserName: "别人", Content: "别人的评论", Mine: false},
	}
	tt := ui.NewTester(ShellView(s), 960, 720)
	tt.Frame()
	if !tt.HasText("我的评论") || !tt.HasText("别人的评论") {
		t.Fatal("评论行未渲染")
	}
	if !tt.HasText("删除") {
		t.Fatal("自己的评论应显示删除入口")
	}
}

func TestSubmitComment(t *testing.T) {
	updates := make(chan func(), 8)
	var gotContent, gotName, gotResource string
	var gotMix uint64
	s := songInfoShell(ShellDeps{
		SendComment: func(_ context.Context, resource, _ string, mixSongID uint64, name, content string) error {
			gotResource, gotMix, gotName, gotContent = resource, mixSongID, name, content
			return nil
		},
		Update: func(fn func()) { updates <- fn },
	})
	s.loggedIn = true
	s.commentInput = "  不错  "
	s.submitComment()
	pumpUpdates(t, updates, func() bool { return !s.commentBusy })
	if gotResource != "music" || gotMix != 777 || gotContent != "不错" {
		t.Fatalf("发送参数不符: resource=%q mix=%d content=%q name=%q", gotResource, gotMix, gotContent, gotName)
	}
	if s.commentInput != "" {
		t.Fatalf("发送后应清空输入: %q", s.commentInput)
	}
	if !strings.Contains(s.notice, "评论已提交") {
		t.Fatalf("notice=%q", s.notice)
	}
}

func TestReplySubmit(t *testing.T) {
	updates := make(chan func(), 8)
	var gotID, gotThread, gotParent, gotContent string
	s := songInfoShell(ShellDeps{
		ReplyComment: func(_ context.Context, _ string, id, threadID, parentID, _, _, _, content string) error {
			gotID, gotThread, gotParent, gotContent = id, threadID, parentID, content
			return nil
		},
		Update: func(fn func()) { updates <- fn },
	})
	s.loggedIn = true
	s.commentsResourceID = "999"
	s.commentReplyTarget = CommentRow{ID: "c1", ThreadID: "t1", UserName: "小明"}
	s.commentReplyActive = true
	s.commentReplyInput = "回复内容"
	s.submitReply()
	pumpUpdates(t, updates, func() bool { return !s.commentBusy })
	if gotID != "999" || gotThread != "t1" || gotParent != "c1" || gotContent != "回复内容" {
		t.Fatalf("回复参数不符: id=%q tid=%q pid=%q content=%q", gotID, gotThread, gotParent, gotContent)
	}
}

func TestDeleteConfirm(t *testing.T) {
	updates := make(chan func(), 8)
	var gotResID, gotCommentID, gotThread string
	s := songInfoShell(ShellDeps{
		DeleteComment: func(_ context.Context, _ string, id, commentID, threadID string) error {
			gotResID, gotCommentID, gotThread = id, commentID, threadID
			return nil
		},
		Update: func(fn func()) { updates <- fn },
	})
	s.loggedIn = true
	s.commentState = stateLoaded
	s.commentsResourceID = "999"
	s.comments = []CommentRow{{ID: "c1", ThreadID: "t1", Mine: true}}
	s.requestDelete("c1")
	if s.commentDeleteID != "c1" {
		t.Fatal("应进入删除二次确认")
	}
	s.confirmDelete()
	pumpUpdates(t, updates, func() bool { return !s.commentBusy })
	if gotResID != "999" || gotCommentID != "c1" || gotThread != "t1" {
		t.Fatalf("删除参数不符: id=%q cid=%q tid=%q", gotResID, gotCommentID, gotThread)
	}
}
