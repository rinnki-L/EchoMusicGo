package ui

import (
	"context"
	"errors"
	"testing"

	"github.com/egoist/mygo/ui"
)

func assetInfoFixture() *AssetInfo {
	active, paid := true, true
	grade := uint32(15)
	rank := uint64(12)
	return &AssetInfo{
		Memberships:     []AssetMembership{{Business: "concept", Product: "svip", Active: &active, Paid: &paid}},
		PurchasedSongs:  []AssetSong{{Title: "晴天", Artists: "周杰伦"}},
		PurchasedAlbums: []AssetAlbum{{Title: "叶惠美", Artists: "周杰伦"}},
		Grade:           &AssetGrade{Grade: &grade},
		Rank:            &AssetRank{Rank: &rank, Entries: []AssetRankEntry{{Nickname: "第一名"}}},
		Failures:        []string{"听歌等级榜：网络请求失败"},
	}
}

func assetShell(state searchState, info *AssetInfo) *Shell {
	s := newTestShell(ShellDeps{})
	s.loggedIn = true
	s.page = pageLibrary
	s.libraryState = stateEmpty
	s.assetState = state
	s.assetInfo = info
	return s
}

func TestAssetSectionRendersInfo(t *testing.T) {
	tt := ui.NewTester(ShellView(assetShell(stateLoaded, assetInfoFixture())), 900, 600)
	tt.Frame()
	for _, want := range []string{
		"会员与资产", "concept · svip（生效 · 付费）",
		"已购单曲 1 首：晴天", "已购专辑 1 张：叶惠美",
		"Lv.15", "第 12 名", "榜首 第一名", "部分数据不可用",
	} {
		if !tt.HasText(want) {
			t.Fatalf("资产区块缺少 %q：%q", want, tt.Texts())
		}
	}
	if tt.HasText("未接入会员资产服务") {
		t.Fatal("已加载时不应显示未接入")
	}
}

func TestAssetSectionEmptySubblocks(t *testing.T) {
	tt := ui.NewTester(ShellView(assetShell(stateLoaded, &AssetInfo{})), 900, 600)
	tt.Frame()
	for _, want := range []string{"会员：暂无会员权益", "已购：暂无已购单曲或专辑", "等级：暂无等级信息"} {
		if !tt.HasText(want) {
			t.Fatalf("空态缺少 %q：%q", want, tt.Texts())
		}
	}
}

func TestAssetSectionStates(t *testing.T) {
	cases := []struct {
		name  string
		state searchState
		err   string
		want  string
	}{
		{"loading", stateLoading, "", "会员资产加载中"},
		{"error", stateError, "网络连接失败", "会员资产暂时不可用：网络连接失败"},
		{"empty", stateEmpty, "", "暂无可显示的会员资产"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			s := assetShell(tc.state, nil)
			s.assetErr = tc.err
			tt := ui.NewTester(ShellView(s), 900, 600)
			tt.Frame()
			if !tt.HasText(tc.want) {
				t.Fatalf("%s 态缺少 %q：%q", tc.name, tc.want, tt.Texts())
			}
		})
	}

	// unavailable：依赖未接线
	s := newTestShell(ShellDeps{})
	s.loggedIn = true
	s.page = pageLibrary
	s.libraryState = stateEmpty
	s.loadAsset()
	if s.assetState != stateUnavailable {
		t.Fatalf("nil 依赖应为 unavailable，实际 %v", s.assetState)
	}
	tt := ui.NewTester(ShellView(s), 900, 600)
	tt.Frame()
	if !tt.HasText("未接入会员资产服务") {
		t.Fatal("unavailable 态未提示未接入")
	}

	// 未登录：不画资产区块
	anon := newTestShell(ShellDeps{})
	anon.page = pageLibrary
	anon.libraryState = stateEmpty
	tt = ui.NewTester(ShellView(anon), 900, 600)
	tt.Frame()
	if tt.HasText("会员与资产") || tt.HasText("会员资产加载中") {
		t.Fatal("未登录不应显示资产区块")
	}
}

func TestAssetLoadAppliesAndInvalidates(t *testing.T) {
	up := newUpdates()
	s := newTestShell(ShellDeps{
		Update: up.send,
		Asset: func(ctx context.Context) (*AssetInfo, error) {
			return assetInfoFixture(), nil
		},
	})
	s.loggedIn = true
	s.loadAsset()
	if s.assetState != stateLoading {
		t.Fatalf("调用后应进入 loading，实际 %v", s.assetState)
	}
	// 在结果落地前再发一次请求，旧代号应被作废。
	s.loadAsset()
	up.flush(t, 2)
	if s.assetState != stateLoaded || s.assetInfo == nil || len(s.assetInfo.Memberships) != 1 {
		t.Fatalf("加载结果未落地: state=%v info=%+v", s.assetState, s.assetInfo)
	}

	failing := newTestShell(ShellDeps{
		Update: up.send,
		Asset: func(ctx context.Context) (*AssetInfo, error) {
			return nil, errors.New("网络连接失败\n第二行细节")
		},
	})
	failing.loggedIn = true
	failing.loadAsset()
	up.flush(t, 1)
	if failing.assetState != stateError || failing.assetErr != "网络连接失败" {
		t.Fatalf("错误应只保留首行: state=%v err=%q", failing.assetState, failing.assetErr)
	}
}

func TestAssetMembershipState(t *testing.T) {
	yes, no := true, false
	cases := []struct {
		name string
		m    AssetMembership
		want string
	}{
		{"all unknown", AssetMembership{}, ""},
		{"active", AssetMembership{Active: &yes}, "生效"},
		{"paid", AssetMembership{Paid: &no}, "非付费"},
		{"both", AssetMembership{Active: &no, Paid: &yes}, "未生效 · 付费"},
	}
	for _, tc := range cases {
		if got := membershipState(tc.m); got != tc.want {
			t.Errorf("%s: got %q, want %q", tc.name, got, tc.want)
		}
	}
}

func TestAssetFormatters(t *testing.T) {
	cases := []struct {
		seconds uint64
		want    string
	}{
		{0, "0 分"}, {59, "0 分"}, {60, "1 分"}, {3600, "1 小时 0 分"}, {7260, "2 小时 1 分"},
	}
	for _, tc := range cases {
		if got := formatAssetDuration(tc.seconds); got != tc.want {
			t.Errorf("duration(%d) = %q, want %q", tc.seconds, got, tc.want)
		}
	}
	if got := formatAssetPercent(0.5); got != "50" {
		t.Fatalf("percent = %q", got)
	}
	if got := formatAssetPercent(1.2); got != "100" {
		t.Fatalf("percent 应封顶 100，实际 %q", got)
	}
}
