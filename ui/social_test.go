package ui

// 社交关系界面（「我的主页」社交区 / 用户主页浮层 / 私信抽屉）的帧测试。
// 直接注入已加载状态，聚焦渲染与空/未接入态；异步加载与动作在 services 层
// 另有单测，这里用 nil / 已加载两种依赖面覆盖。

import (
	"testing"

	"github.com/egoist/mygo/ui"
)

func socialBoolPtr(v bool) *bool    { return &v }
func socialU64Ptr(v uint64) *uint64 { return &v }

func socialShellLoaded() *Shell {
	s := newTestShell(ShellDeps{Social: &SocialDeps{}})
	s.loggedIn = true
	s.nickname = "我"
	s.page = pageProfile
	s.accountState = stateEmpty
	s.libraryState = stateEmpty
	s.recentState = stateIdle
	s.socialTab = socialTabFollowing
	s.socialPages[socialTabFollowing] = &SocialListPage{
		Total: socialU64Ptr(2),
		Users: []SocialUserView{
			{Key: "user:1", UserID: 1, Nickname: "张三", Description: "同学", Badges: []string{"歌手"}, Following: socialBoolPtr(true)},
			{Key: "user:2", UserID: 2, Nickname: "李四", Mutual: socialBoolPtr(true)},
		},
	}
	s.socialState[socialTabFollowing] = stateLoaded
	return s
}

func TestSocialSectionRendersUsers(t *testing.T) {
	s := socialShellLoaded()
	tt := ui.NewTester(ShellView(s), 1000, 900)
	tt.Frame()
	for _, want := range []string{"社交关系", "关注", "粉丝", "好友", "访客", "黑名单", "张三", "同学", "歌手", "已关注", "李四", "互相关注", "共 2 人"} {
		if !tt.HasText(want) {
			t.Fatalf("社交区缺少 %q：%q", want, tt.Texts())
		}
	}
}

func TestSocialSectionEmptyAndUnavailable(t *testing.T) {
	// 空态
	s := socialShellLoaded()
	s.socialPages[socialTabFollowing] = nil
	s.socialState[socialTabFollowing] = stateEmpty
	tt := ui.NewTester(ShellView(s), 1000, 900)
	tt.Frame()
	if !tt.HasText("还没有关注任何人") {
		t.Fatalf("空态文案缺失：%q", tt.Texts())
	}

	// 未接入（Social=nil）
	u := newTestShell(ShellDeps{})
	u.loggedIn = true
	u.nickname = "我"
	u.page = pageProfile
	u.accountState = stateEmpty
	u.libraryState = stateEmpty
	tt = ui.NewTester(ShellView(u), 1000, 900)
	tt.Frame()
	if !tt.HasText("未接入社交服务") {
		t.Fatalf("未接入文案缺失：%q", tt.Texts())
	}
}

func TestSocialUserOverlay(t *testing.T) {
	s := socialShellLoaded()
	s.socialUser = &SocialUserView{Key: "user:1", UserID: 1, Nickname: "张三", Description: "同学", Grade: socialU32Ptr(5), Following: socialBoolPtr(false)}
	tt := ui.NewTester(ShellView(s), 1000, 900)
	tt.Frame()
	for _, want := range []string{"用户主页", "张三", "同学", "等级 5", "用户 ID 1", "关注", "私信"} {
		if !tt.HasText(want) {
			t.Fatalf("用户主页缺少 %q：%q", want, tt.Texts())
		}
	}
}

func TestSocialChatDrawer(t *testing.T) {
	s := socialShellLoaded()
	s.socialChatOpen = true
	s.socialChatState = stateLoaded
	s.socialHistory = &SocialHistoryView{Messages: []SocialMessageView{
		{SenderName: "张三", Text: "你好呀"},
		{SenderName: "我", Text: "在的"},
	}}
	tt := ui.NewTester(ShellView(s), 1000, 900)
	tt.Frame()
	for _, want := range []string{"私信", "张三", "你好呀", "在的", "发送"} {
		if !tt.HasText(want) {
			t.Fatalf("私信抽屉缺少 %q：%q", want, tt.Texts())
		}
	}
}

func TestSocialHelpers(t *testing.T) {
	if socialFollowLabel(SocialUserView{UserID: 1, Following: socialBoolPtr(true)}) != "已关注" {
		t.Fatal("已关注 label")
	}
	if socialFollowLabel(SocialUserView{UserID: 1}) != "关注" {
		t.Fatal("关注 label")
	}
	artist := socialU64Ptr(9)
	if socialFollowLabel(SocialUserView{UserID: 0, ArtistID: artist}) != "歌手" {
		t.Fatal("歌手 label")
	}
	if socialUserSubtitle(SocialUserView{VisitedAtSeconds: socialU64Ptr(1)}) != "最近来访" {
		t.Fatal("访客副标题")
	}
	if socialUserSubtitle(SocialUserView{Mutual: socialBoolPtr(true)}) != "互相关注" {
		t.Fatal("互关副标题")
	}
	if socialIDText(SocialUserView{UserID: 7}) != "7" {
		t.Fatal("user id")
	}
	if socialIDText(SocialUserView{ArtistID: artist}) != "歌手 9" {
		t.Fatal("artist id")
	}
	if got := (&SocialListPage{VisitorCount: socialU64Ptr(3)}).Summary(); got != "共 3 人访问过你" {
		t.Fatalf("summary=%q", got)
	}
}

func TestSocialTabLabels(t *testing.T) {
	if len(socialTabLabels) != socialTabCount {
		t.Fatalf("tab labels=%d want %d", len(socialTabLabels), socialTabCount)
	}
}

func socialU32Ptr(v uint32) *uint32 { return &v }
