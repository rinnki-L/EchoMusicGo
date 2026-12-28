package ui

// MV 详情/播放页的状态机测试（无窗口、无网络、无视频解码器）：
// 只驱动 Shell 的纯状态字段，验证进入、缺 ID/hash、详情回填与错误分支。

import (
	"testing"

	"github.com/egoist/mygo/ui"

	"probe/domain"
)

func mvU64(v uint64) *uint64 { return &v }

func newMvShell() *Shell {
	return NewShell(ShellDeps{Update: func(fn func()) { fn() }})
}

func TestOpenMvWithoutServices(t *testing.T) {
	s := newMvShell()
	m := domain.MvSummary{
		ID:            mvU64(9),
		Hash:          "abcdef",
		Title:         "MV名",
		ThumbnailFile: "https://i/{size}/t.jpg",
		Artists:       []domain.ArtistRef{{Name: "甲"}},
		DurationMS:    mvU64(180000),
	}
	s.openMvHit(m)
	if s.page != pageMV {
		t.Fatalf("page=%v，期望 pageMV", s.page)
	}
	if s.mvID != "9" || s.mvHash != "abcdef" || s.mvTitle != "MV名" {
		t.Fatalf("mv 摘要=%q/%q/%q", s.mvID, s.mvHash, s.mvTitle)
	}
	if len(s.mvArtists) != 1 || s.mvArtists[0] != "甲" {
		t.Fatalf("artists=%v", s.mvArtists)
	}
	// deps.MvDetail 为 nil → 未接线态，仍展示搜索摘要。
	if s.mvDetailState != stateUnavailable {
		t.Fatalf("detailState=%v，期望 unavailable", s.mvDetailState)
	}
	if len(s.back) != 1 {
		t.Fatalf("返回栈=%d，期望 1", len(s.back))
	}
	// 详情回填生效。
	s.applyMVDetail(s.mvGen, &MvDetail{
		Title:           "新名",
		CoverURL:        "https://c/cover.jpg",
		Description:     "介绍",
		Artists:         []string{"乙"},
		DurationMS:      mvU64(120000),
		PlayCount:       mvU64(5),
		CollectionCount: mvU64(2),
	}, nil)
	if s.mvDetailState != stateLoaded || s.mvTitle != "新名" || s.mvCoverURL != "https://c/cover.jpg" {
		t.Fatalf("详情回填=%+v title=%q", s.mvDetail, s.mvTitle)
	}
	if meta := s.mvMeta(); meta == "" {
		t.Fatal("mvMeta 为空")
	}
}

func TestOpenMvRequiresIdOrHash(t *testing.T) {
	s := newMvShell()
	before := s.page
	s.openMvHit(domain.MvSummary{})
	if s.page != before {
		t.Fatalf("无 ID/hash 不应切页，page=%v", s.page)
	}
	if s.notice == "" {
		t.Fatal("应给出提示")
	}
}

func TestMvPlayWithoutHash(t *testing.T) {
	s := newMvShell()
	s.showMV(domain.MvSummary{ID: mvU64(1)}, "1") // hash 为空
	s.startMVPlayback()
	if s.mvStreamState != stateError || s.mvStreamErr == "" {
		t.Fatalf("空 hash 应报错: state=%v err=%q", s.mvStreamState, s.mvStreamErr)
	}
	if s.mvPlayer != nil {
		t.Fatal("空 hash 不应创建播放器")
	}
}

func TestMvCollectWithoutId(t *testing.T) {
	s := newMvShell()
	s.showMV(domain.MvSummary{Hash: "h"}, "") // 只有 hash，没有视频 ID
	s.toggleMVCollect()
	if s.mvCollectErr == "" {
		t.Fatal("缺视频 ID 收藏应报错")
	}
}

func TestApplyMVStreamError(t *testing.T) {
	s := newMvShell()
	s.showMV(domain.MvSummary{ID: mvU64(3), Hash: "h"}, "3")
	s.startMVPlayback() // deps.MvStream nil → unavailable
	if s.mvStreamState != stateUnavailable {
		t.Fatalf("deps.MvStream nil 应为 unavailable，得到 %v", s.mvStreamState)
	}
}

// MV 详情带关联歌曲 ID 时，评论挂到该歌曲的 music 资源上。
func TestMvCommentsUseRelatedSong(t *testing.T) {
	s := newMvShell()
	s.page = pageMV
	s.mvDetailState = stateLoaded
	s.applyMVDetail(s.mvGen, &MvDetail{Title: "MV", CommentID: 55}, nil)
	if s.commentTargetID != 55 || s.commentResource != "music" {
		t.Fatalf("评论目标=%d 资源=%q，期望 55/music", s.commentTargetID, s.commentResource)
	}
}

// 切到另一支 MV 必须作废旧评论请求，迟到响应不能污染新页面。
func TestShowMVInvalidatesCommentGeneration(t *testing.T) {
	s := newMvShell()
	s.commentGen = 7
	old := s.commentGen
	s.showMV(domain.MvSummary{ID: mvU64(3), Hash: "h"}, "3")
	if s.commentGen == old {
		t.Fatal("showMV 应递增评论代数")
	}
	s.applyComments(old, []CommentRow{{Content: "旧评论"}}, "old", 1, nil)
	if len(s.comments) != 0 {
		t.Fatalf("旧代数评论不应写入新页面: %+v", s.comments)
	}
}

// 无关联歌曲时 mvPage 如实提示暂不支持评论。
func TestMvCommentsNoRelatedSong(t *testing.T) {
	s := newMvShell()
	s.page = pageMV
	s.mvDetail = &MvDetail{Title: "MV"}
	s.mvDetailState = stateLoaded
	tt := ui.NewTester(ShellView(s), 1000, 720)
	tt.Frame()
	if !tt.HasText("暂不支持评论") {
		t.Fatal("无关联歌曲应提示暂不支持评论")
	}
}
