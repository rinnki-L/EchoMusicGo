package ui

// 社交页签并发加载的回归：单一 socialGen 时，快速切换页签会把旧页签的响应判为
// 过期丢弃，旧页签永远停在 loading（下次进入也不会重拉）。改为每页签各自 gen
// 后，切走不会作废旧页签的在途请求，它仍会正常完成。

import (
	"context"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"
)

func TestSocialRapidTabSwitchDoesNotStickLoading(t *testing.T) {
	followRelease := make(chan struct{})
	followStarted := make(chan struct{})
	s := newTestShell(ShellDeps{Social: &SocialDeps{
		Following: func(ctx context.Context) (*SocialListPage, error) {
			close(followStarted)
			<-followRelease
			return &SocialListPage{Users: []SocialUserView{{Key: "u1", UserID: 1, Nickname: "甲"}}}, nil
		},
		Fans: func(ctx context.Context) (*SocialListPage, error) {
			return &SocialListPage{Users: []SocialUserView{{Key: "u2", UserID: 2, Nickname: "乙"}}}, nil
		},
	}})
	s.loggedIn = true
	s.page = pageProfile
	s.accountState = stateEmpty
	s.libraryState = stateEmpty

	// 进入「关注」页签，其请求故意阻塞在途。
	s.socialTab = socialTabFollowing
	s.socialState[socialTabFollowing] = stateIdle
	s.loadSocialTab(socialTabFollowing)
	if s.socialState[socialTabFollowing] != stateLoading {
		t.Fatalf("关注页签应进入 loading，实际 %v", s.socialState[socialTabFollowing])
	}
	<-followStarted

	// 快速切到「粉丝」并加载，再切回「关注」（此时关注仍 loading，不会重拉）。
	s.socialTab = socialTabFans
	s.socialState[socialTabFans] = stateIdle
	s.loadSocialTab(socialTabFans)
	s.socialTab = socialTabFollowing

	// 放行关注请求：每页签各自 gen，其响应不应被判过期，应正常落到 loaded。
	close(followRelease)
	tt := ui.NewTester(ShellView(s), 1000, 900)
	deadline := time.Now().Add(2 * time.Second)
	for time.Now().Before(deadline) {
		tt.Frame() // 运行 updateGate 里排队的结果
		if s.socialState[socialTabFollowing] != stateLoading {
			break
		}
		time.Sleep(2 * time.Millisecond)
	}
	if s.socialState[socialTabFollowing] != stateLoaded {
		t.Fatalf("快速切换后关注页签应完成加载（loaded），实际 %v（旧页签卡 loading 未修）", s.socialState[socialTabFollowing])
	}
	if s.socialPages[socialTabFollowing] == nil {
		t.Fatal("关注页签加载结果为空")
	}
}
