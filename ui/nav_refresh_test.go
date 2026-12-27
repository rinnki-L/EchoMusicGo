package ui

// refreshPage 在「我的主页」应同时重拉账号资料、歌单，并复位社交页签后重拉
// 当前页签（此前没有 pageProfile 分支，刷新该页什么都不做）。

import (
	"context"
	"testing"
)

func TestRefreshPageProfileReloadsAccountLibrarySocial(t *testing.T) {
	s := newTestShell(ShellDeps{
		Account: func(ctx context.Context) (*AccountInfo, error) { return &AccountInfo{Nickname: "我"}, nil },
		MyPlaylists: func(ctx context.Context) ([]PlaylistRow, error) {
			return []PlaylistRow{{CloudListID: 1, Title: "歌单"}}, nil
		},
		Social: &SocialDeps{
			Following: func(ctx context.Context) (*SocialListPage, error) { return &SocialListPage{}, nil },
		},
	})
	s.loggedIn = true
	s.page = pageProfile
	s.socialTab = socialTabFollowing
	// 预置为已加载，刷新后应重新进入 loading。
	s.accountState = stateLoaded
	s.libraryState = stateLoaded
	s.socialState[socialTabFollowing] = stateLoaded

	s.refreshPage()

	if s.accountState != stateLoading {
		t.Fatalf("刷新主页应重拉账号资料，accountState=%v", s.accountState)
	}
	if s.libraryState != stateLoading {
		t.Fatalf("刷新主页应重拉歌单，libraryState=%v", s.libraryState)
	}
	if s.socialState[socialTabFollowing] != stateLoading {
		t.Fatalf("刷新主页应复位并重拉社交当前页签，socialState=%v", s.socialState[socialTabFollowing])
	}
}
