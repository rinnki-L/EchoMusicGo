package ui

// 搜索框默认词（search_default）的帧测试：推荐搜索区、点击即搜、三态。

import (
	"context"
	"errors"
	"testing"

	"github.com/egoist/mygo/ui"

	"probe/domain"
)

func TestSearchDefaultWordsRenderAndClick(t *testing.T) {
	up := newUpdates()
	var keywords []string
	s := newTestShell(ShellDeps{
		Update: up.send,
		DefaultSearch: func(ctx context.Context) (*DefaultSearchWords, error) {
			return &DefaultSearchWords{Main: "周杰伦", Words: []string{"周杰伦", "晴天"}}, nil
		},
		Search: func(ctx context.Context, keyword string) ([]domain.SearchSong, error) {
			keywords = append(keywords, keyword)
			return []domain.SearchSong{song("1", "晴天")}, nil
		},
	})
	s.navigate(pageSearch)
	tt := ui.NewTester(ShellView(s), 900, 600)
	tt.Frame()
	up.flush(t, 1)
	tt.Frame()

	if !tt.HasText("推荐搜索") || !tt.HasText("周杰伦") || !tt.HasText("晴天") {
		t.Fatalf("推荐搜索区未渲染：%q", tt.Texts())
	}
	if s.searchDefaultMain != "周杰伦" {
		t.Fatalf("默认主词未落地：%q", s.searchDefaultMain)
	}

	if err := tt.Click("晴天"); err != nil {
		t.Fatalf("点击推荐词失败: %v", err)
	}
	tt.Frame()
	up.flush(t, 1)
	tt.Frame()
	if len(keywords) != 1 || keywords[0] != "晴天" {
		t.Fatalf("点推荐词应直接搜索：%v", keywords)
	}
	if s.query != "晴天" || s.searchState != stateLoaded {
		t.Fatalf("搜索状态不符：query=%q state=%v", s.query, s.searchState)
	}
}

func TestSearchDefaultWordsStates(t *testing.T) {
	// empty：服务端没给词（Update 收进测试线程，避免与 View 并发读状态）
	upEmpty := newUpdates()
	empty := newTestShell(ShellDeps{
		Update: upEmpty.send,
		DefaultSearch: func(ctx context.Context) (*DefaultSearchWords, error) {
			return &DefaultSearchWords{}, nil
		},
	})
	empty.navigate(pageSearch)
	tt := ui.NewTester(ShellView(empty), 900, 600)
	tt.Frame()
	flushUntil(t, upEmpty, func() bool { return empty.searchDefaultState == stateEmpty })
	tt.Frame()
	if !tt.HasText("服务端没有推荐搜索词") {
		t.Fatalf("空态文案缺失：%q", tt.Texts())
	}

	// error：只留一句原因，不影响搜索框
	up := newUpdates()
	errored := newTestShell(ShellDeps{
		Update: up.send,
		DefaultSearch: func(ctx context.Context) (*DefaultSearchWords, error) {
			return nil, errors.New("网络请求失败")
		},
	})
	errored.navigate(pageSearch)
	tt = ui.NewTester(ShellView(errored), 900, 600)
	tt.Frame()
	up.flush(t, 1)
	tt.Frame()
	if !tt.HasText("推荐搜索暂时不可用：网络请求失败") {
		t.Fatalf("error 态未显示原因：%q", tt.Texts())
	}
	if !tt.HasText("搜索歌曲") {
		t.Fatal("推荐词失败不应影响搜索按钮")
	}

	// unavailable：依赖未接线
	un := newTestShell(ShellDeps{})
	un.navigate(pageSearch)
	tt = ui.NewTester(ShellView(un), 900, 600)
	tt.Frame()
	if !tt.HasText("未接入推荐搜索服务") {
		t.Fatalf("unavailable 态未提示未接入：%q", tt.Texts())
	}
}
