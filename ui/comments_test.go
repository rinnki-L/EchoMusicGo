package ui

import (
	"context"
	"strings"
	"testing"

	"github.com/egoist/mygo/ui"

	"probe/domain"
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

	empty := songInfoShell(ShellDeps{Comments: func(context.Context, string, string, string, uint32, uint32) ([]CommentRow, string, uint64, error) {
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
		SendComment: func(_ context.Context, resource, _ string, mixSongID uint64, name, content string, _ []CommentImage) error {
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

func TestCommentsLikesAndQuote(t *testing.T) {
	s := songInfoShell(ShellDeps{})
	s.loggedIn = true
	s.commentState = stateLoaded
	s.commentsResourceID = "999"
	likes := uint64(5)
	s.comments = []CommentRow{{
		ID: "c1", ThreadID: "t1", UserName: "甲", Content: "正文内容",
		Likes: &likes, ParentContent: "原评论",
	}}
	tt := ui.NewTester(ShellView(s), 960, 720)
	tt.Frame()
	for _, want := range []string{"甲", "正文内容", "赞 5", "回复：原评论"} {
		if !tt.HasText(want) {
			t.Errorf("评论行缺少 %q", want)
		}
	}
}

func TestCommentsPagination(t *testing.T) {
	updates := make(chan func(), 16)
	s := songInfoShell(ShellDeps{
		Comments: func(_ context.Context, _, _, _ string, page, _ uint32) ([]CommentRow, string, uint64, error) {
			if page == 1 {
				return []CommentRow{{ID: "c1", Content: "第一条"}, {ID: "c2", Content: "第二条"}}, "999", 3, nil
			}
			return []CommentRow{{ID: "c3", Content: "第三条"}}, "999", 3, nil
		},
		Update: func(fn func()) { updates <- fn },
	})
	s.commentState = stateLoading
	s.loadComments(777, "HASH")
	pumpUpdates(t, updates, func() bool { return s.commentState == stateLoaded && len(s.comments) == 2 })
	if !s.commentHasMore {
		t.Fatal("total=3、首批 2 条，应还有更多")
	}
	tt := ui.NewTester(ShellView(s), 960, 720)
	tt.Frame()
	if !tt.HasText("加载更多评论") {
		t.Fatal("应显示「加载更多评论」")
	}
	if err := tt.Click("加载更多评论"); err != nil {
		t.Fatalf("点击加载更多失败: %v", err)
	}
	pumpUpdates(t, updates, func() bool { return len(s.comments) == 3 })
	if s.commentHasMore {
		t.Fatal("全部加载后不应再显示更多")
	}
}

func TestCommentAttachClearedWhenTargetChanges(t *testing.T) {
	s := newTestShell(ShellDeps{})
	s.commentAttach = []CommentImage{{URL: "https://cmtimgbssdl.kugou.com/old.png"}}
	gen := s.commentAttachGen
	s.loadComments(11, "")
	if len(s.commentAttach) != 0 {
		t.Fatalf("切换评论目标应清空旧配图: %+v", s.commentAttach)
	}
	if s.commentAttachGen == gen {
		t.Fatal("切换评论目标应作废旧配图代际")
	}

	up := newUpdates()
	started := make(chan struct{})
	release := make(chan struct{})
	s2 := newTestShell(ShellDeps{
		Update: up.send,
		UploadCommentImage: func(context.Context, string) (*CommentImage, error) {
			close(started)
			<-release
			return &CommentImage{URL: "https://cmtimgbssdl.kugou.com/late.png"}, nil
		},
	})
	s2.commentResource = "music"
	s2.commentTargetID = 1
	s2.uploadCommentImage("/tmp/comment.png")
	<-started
	s2.setCommentTarget("music", 2)
	close(release)
	up.flush(t, 1)
	if len(s2.commentAttach) != 0 {
		t.Fatalf("旧目标的迟到上传不应落入新目标: %+v", s2.commentAttach)
	}
	if s2.commentAttachBusy {
		t.Fatal("切换目标后不应残留上传中状态")
	}
}

func TestShowMVClearsCommentAttach(t *testing.T) {
	s := newTestShell(ShellDeps{})
	s.setCommentTarget("music", 1)
	s.commentAttach = []CommentImage{{URL: "https://cmtimgbssdl.kugou.com/old.png"}}
	s.showMV(domain.MvSummary{}, "1")
	if len(s.commentAttach) != 0 {
		t.Fatalf("进入 MV 页应清空旧评论配图: %+v", s.commentAttach)
	}
}

func TestCommentSendSurvivesRefreshWhileBusy(t *testing.T) {
	up := newUpdates()
	started := make(chan struct{})
	release := make(chan struct{})
	s := newTestShell(ShellDeps{
		Update: up.send,
		SendComment: func(context.Context, string, string, uint64, string, string, []CommentImage) error {
			close(started)
			<-release
			return nil
		},
	})
	s.nowPlaying = song("1", "晴天")
	s.hasPlaying = true
	s.commentResource = "music"
	s.commentTargetID = 1
	s.commentInput = "发送中的评论"
	s.submitComment()
	<-started
	s.loadCommentPage() // 点击刷新/排序：只递增读代际，不应作废写请求
	close(release)
	pumpUpdates(t, up.ch, func() bool { return !s.commentBusy })
	if s.commentBusy {
		t.Fatal("刷新后发送回调应清理忙碌态")
	}
	if s.commentInput != "" {
		t.Fatalf("发送成功后应清空输入: %q", s.commentInput)
	}
	if !strings.Contains(s.notice, "评论已提交") {
		t.Fatalf("发送成功提示不符: %q", s.notice)
	}
}

func TestCommentSendLateResultDroppedAfterTargetChange(t *testing.T) {
	up := newUpdates()
	started := make(chan struct{})
	release := make(chan struct{})
	s := newTestShell(ShellDeps{
		Update: up.send,
		SendComment: func(context.Context, string, string, uint64, string, string, []CommentImage) error {
			close(started)
			<-release
			return nil
		},
	})
	s.nowPlaying = song("1", "晴天")
	s.hasPlaying = true
	s.commentResource = "music"
	s.commentTargetID = 1
	s.commentInput = "旧目标评论"
	s.submitComment()
	<-started
	s.setCommentTarget("music", 2)
	close(release)
	up.flush(t, 1)
	if s.commentInput != "旧目标评论" {
		t.Fatalf("旧目标发送回调不应清空新目标输入: %q", s.commentInput)
	}
	if s.commentBusy {
		t.Fatal("切换目标后不应残留旧发送忙碌态")
	}
}

func TestCommentImageUploadAndSend(t *testing.T) {
	updates := make(chan func(), 16)
	var gotImages []CommentImage
	var gotContent string
	s := songInfoShell(ShellDeps{
		Update:               func(fn func()) { updates <- fn },
		PickCommentImageFile: func() (string, error) { return "/tmp/comment.png", nil },
		UploadCommentImage: func(_ context.Context, path string) (*CommentImage, error) {
			width, height := uint32(24), uint32(12)
			return &CommentImage{URL: "https://cmtimgbssdl.kugou.com/a.png", Width: &width, Height: &height}, nil
		},
		SendComment: func(_ context.Context, _ string, _ string, _ uint64, _ string, content string, images []CommentImage) error {
			gotContent, gotImages = content, images
			return nil
		},
	})
	s.loggedIn = true
	s.pickCommentImage()
	pumpUpdates(t, updates, func() bool { return len(s.commentAttach) == 1 && !s.commentAttachBusy })
	if s.commentAttach[0].URL != "https://cmtimgbssdl.kugou.com/a.png" {
		t.Fatalf("attach=%+v", s.commentAttach)
	}
	s.submitComment()
	pumpUpdates(t, updates, func() bool { return !s.commentBusy })
	// 成功发送后 commentAttach 会被清空，只校验回调收到的快照。
	if gotContent != "" || len(gotImages) != 1 || gotImages[0].URL != "https://cmtimgbssdl.kugou.com/a.png" {
		t.Fatalf("sent content=%q images=%+v", gotContent, gotImages)
	}
	if len(s.commentAttach) != 0 {
		t.Fatalf("发送成功后应清空配图: %+v", s.commentAttach)
	}
}
