package ui

// 「我的」页账号卡片的帧测试：三态、部分失败提示、异步加载落地。

import (
	"context"
	"errors"
	"testing"

	"github.com/egoist/mygo/ui"
)

func accountInfoFixture() *AccountInfo {
	return &AccountInfo{
		Nickname:  "听歌的人",
		Badge:     "超级会员 · 至 2028-03-04",
		Biography: "随便写点",
		Facts: []AccountFact{
			{Label: "粉丝", Value: "34"},
			{Label: "听歌时长", Value: "2 小时 15 分"},
			{Label: "", Value: ""}, // 空值应被忽略，不产生多余分隔符
		},
	}
}

func TestAccountSectionRendersInfo(t *testing.T) {
	s := newTestShell(ShellDeps{})
	s.loggedIn = true
	s.page = pageLibrary
	s.libraryState = stateEmpty
	s.accountState = stateLoaded
	s.accountInfo = accountInfoFixture()
	s.accountInfo.Failures = []string{"会员信息：网络请求失败"}

	tt := ui.NewTester(ShellView(s), 900, 600)
	tt.Frame()
	for _, want := range []string{"听歌的人", "超级会员 · 至 2028-03-04", "随便写点", "粉丝", "34", "听歌时长", "2 小时 15 分", "部分资料不可用"} {
		if !tt.HasText(want) {
			t.Fatalf("账号卡片缺少 %q：%q", want, tt.Texts())
		}
	}
	if tt.HasText("未接入账号资料服务") {
		t.Fatal("已加载时不应显示未接入")
	}
}

func TestAccountSectionStates(t *testing.T) {
	// loading
	loading := newTestShell(ShellDeps{})
	loading.loggedIn = true
	loading.page = pageLibrary
	loading.libraryState = stateEmpty
	loading.accountState = stateLoading
	tt := ui.NewTester(ShellView(loading), 900, 600)
	tt.Frame()
	if !tt.HasText("账号资料加载中") {
		t.Fatal("loading 态未显示加载中")
	}

	// error
	errored := newTestShell(ShellDeps{})
	errored.loggedIn = true
	errored.page = pageLibrary
	errored.libraryState = stateEmpty
	errored.accountState = stateError
	errored.accountErr = "网络连接失败"
	tt = ui.NewTester(ShellView(errored), 900, 600)
	tt.Frame()
	if !tt.HasText("账号资料暂时不可用：网络连接失败") {
		t.Fatal("error 态未显示简要原因")
	}

	// unavailable：依赖未接线
	unavailable := newTestShell(ShellDeps{})
	unavailable.loggedIn = true
	unavailable.page = pageLibrary
	unavailable.libraryState = stateEmpty
	unavailable.loadAccount()
	if unavailable.accountState != stateUnavailable {
		t.Fatalf("nil 依赖应为 unavailable，实际 %v", unavailable.accountState)
	}
	tt = ui.NewTester(ShellView(unavailable), 900, 600)
	tt.Frame()
	if !tt.HasText("未接入账号资料服务") {
		t.Fatal("unavailable 态未提示未接入")
	}

	// 未登录：不画账号卡片（登录引导在歌单区）
	anon := newTestShell(ShellDeps{})
	anon.page = pageLibrary
	anon.libraryState = stateEmpty
	tt = ui.NewTester(ShellView(anon), 900, 600)
	tt.Frame()
	if tt.HasText("超级会员") || tt.HasText("账号资料加载中") {
		t.Fatal("未登录不应显示账号卡片")
	}
}

func TestAccountLoadAppliesResult(t *testing.T) {
	up := newUpdates()
	s := newTestShell(ShellDeps{
		Update: up.send,
		Account: func(ctx context.Context) (*AccountInfo, error) {
			return accountInfoFixture(), nil
		},
	})
	s.loggedIn = true
	s.loadAccount()
	if s.accountState != stateLoading {
		t.Fatalf("调用后应进入 loading，实际 %v", s.accountState)
	}
	up.flush(t, 1)
	if s.accountState != stateLoaded || s.accountInfo == nil || s.accountInfo.Nickname != "听歌的人" {
		t.Fatalf("加载结果未落地: state=%v info=%+v", s.accountState, s.accountInfo)
	}
}

func TestAccountLoadFailureIsBrief(t *testing.T) {
	up := newUpdates()
	s := newTestShell(ShellDeps{
		Update: up.send,
		Account: func(ctx context.Context) (*AccountInfo, error) {
			return nil, errors.New("网络连接失败\n第二行细节")
		},
	})
	s.loggedIn = true
	s.loadAccount()
	up.flush(t, 1)
	if s.accountState != stateError || s.accountErr != "网络连接失败" {
		t.Fatalf("错误应只保留首行: state=%v err=%q", s.accountState, s.accountErr)
	}
}

func TestAccountDisplayNamePrefersProfile(t *testing.T) {
	s := newTestShell(ShellDeps{})
	s.nickname = "旧昵称"
	s.accountInfo = &AccountInfo{Nickname: "新昵称"}
	if got := s.accountDisplayName(); got != "新昵称" {
		t.Fatalf("应优先资料昵称，实际 %q", got)
	}
	s.accountInfo = nil
	if got := s.accountDisplayName(); got != "旧昵称" {
		t.Fatalf("没有资料时应退回登录昵称，实际 %q", got)
	}
}

func TestAccountFactsText(t *testing.T) {
	cases := []struct {
		name  string
		facts []AccountFact
		want  string
	}{
		{"empty", nil, ""},
		{"skips blanks", []AccountFact{{Label: "粉丝", Value: "34"}, {Label: "", Value: ""}, {Label: "昵称", Value: " "}}, "粉丝 34"},
		{"label-less", []AccountFact{{Value: "只看值"}}, "只看值"},
		{"joins", []AccountFact{{Label: "关注", Value: "1"}, {Label: "粉丝", Value: "2"}}, "关注 1  ·  粉丝 2"},
	}
	for _, c := range cases {
		if got := accountFactsText(c.facts); got != c.want {
			t.Errorf("%s: got %q, want %q", c.name, got, c.want)
		}
	}
}
