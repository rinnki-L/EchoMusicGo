package ui

import (
	"context"
	"sync/atomic"
	"testing"
	"time"

	"probe/domain"
)

// resetAccountScopedCaches 必须把每个账号数据页的行和状态都清掉，而不是只
// 改状态让旧行被新一轮请求暂时盖住。
func TestResetAccountScopedCachesClearsRows(t *testing.T) {
	s := newTestShell(ShellDeps{})
	s.favTracks = mapRows([]domain.SearchSong{purchasedSong("1", "旧收藏")})
	s.favState = stateLoaded
	s.favSingers = []FollowUserRow{{Nickname: "旧关注"}}
	s.favFollowState = stateLoaded
	s.favVideos = []FavoriteVideoRow{{Title: "旧视频"}}
	s.favVideoState = stateLoaded
	s.purchased.purSongRows = mapRows([]domain.SearchSong{purchasedSong("2", "旧已购")})
	s.purchased.purSongState = stateLoaded
	s.purchased.purAlbumRows = []domain.AlbumSummary{{Title: "旧专辑"}}
	s.purchased.purAlbumState = stateLoaded
	s.socialState[socialTabFollowing] = stateLoaded
	s.socialPages[socialTabFollowing] = &SocialListPage{Users: []SocialUserView{{Nickname: "旧社交"}}}
	s.socialBlacklist = &SocialBlacklistPage{Items: []SocialBlacklistItem{{Name: "旧黑名单"}}}
	s.socialChatOpen = true
	s.fmTracks = []FMTrack{{Song: purchasedSong("3", "旧FM")}}
	s.fmIndex = 1
	s.fmState = stateLoaded
	s.discoveryStarted = true
	s.daily = mapRows([]domain.SearchSong{purchasedSong("4", "旧每日推荐")})
	s.dailyState = stateLoaded
	s.dailyDays = []DailyHistoryDay{{Title: "昨天"}}
	s.dailyDayLabel = "昨天"

	s.resetAccountScopedCaches()
	if s.favState != stateIdle || s.favTracks != nil ||
		s.favFollowState != stateIdle || s.favSingers != nil || s.favUsers != nil ||
		s.favVideoState != stateIdle || s.favVideos != nil {
		t.Fatalf("收藏类缓存未清空: fav=%v tracks=%d follow=%v singers=%d video=%v videos=%d",
			s.favState, len(s.favTracks), s.favFollowState, len(s.favSingers), s.favVideoState, len(s.favVideos))
	}
	if s.purchased.purSongState != stateIdle || s.purchased.purSongRows != nil ||
		s.purchased.purAlbumState != stateIdle || s.purchased.purAlbumRows != nil {
		t.Fatalf("已购缓存未清空: song=%v songs=%d album=%v albums=%d",
			s.purchased.purSongState, len(s.purchased.purSongRows),
			s.purchased.purAlbumState, len(s.purchased.purAlbumRows))
	}
	if s.socialState[socialTabFollowing] != stateIdle || s.socialPages[socialTabFollowing] != nil ||
		s.socialBlacklist != nil || s.socialChatOpen {
		t.Fatalf("社交缓存未清空: state=%v page=%v blacklist=%v chat=%v",
			s.socialState[socialTabFollowing], s.socialPages[socialTabFollowing], s.socialBlacklist, s.socialChatOpen)
	}
	if s.fmState != stateIdle || s.fmTracks != nil || s.fmIndex != 0 {
		t.Fatalf("私人 FM 缓存未清空: state=%v tracks=%d index=%d", s.fmState, len(s.fmTracks), s.fmIndex)
	}
	if s.discoveryStarted || s.daily != nil || s.dailyState != stateEmpty ||
		s.dailyDays != nil || s.dailyDayLabel != "" {
		t.Fatalf("每日推荐/发现缓存未清空: started=%v daily=%d state=%v days=%d label=%q",
			s.discoveryStarted, len(s.daily), s.dailyState, len(s.dailyDays), s.dailyDayLabel)
	}
}

// 切换账号后，上一个账号的关注/收藏视频/已购内容必须全部作废；当前停在
// 已购页时要立刻按新身份重新拉取。
func TestSwitchAccountClearsAccountScopedCaches(t *testing.T) {
	var current atomic.Uint64
	current.Store(1)
	var songFetches, albumFetches atomic.Int32
	s := newTestShell(ShellDeps{
		Login: LoginDeps{
			CurrentUser: func() (string, bool) {
				if current.Load() == 1 {
					return "用户1", true
				}
				return "用户2", true
			},
		},
		SwitchAccount: func(id uint64) error {
			current.Store(id)
			return nil
		},
		PurchasedSongs: func(ctx context.Context, page, pageSize uint32) (*domain.Page[domain.SearchSong], error) {
			songFetches.Add(1)
			return &domain.Page[domain.SearchSong]{}, nil
		},
		PurchasedAlbums: func(ctx context.Context, page, pageSize uint32) (*domain.Page[domain.AlbumSummary], error) {
			albumFetches.Add(1)
			return &domain.Page[domain.AlbumSummary]{}, nil
		},
	})
	s.loggedIn = true
	s.nickname = "用户1"
	s.page = pagePurchased

	// 旧账号留下的账号数据缓存。
	s.favTracks = mapRows([]domain.SearchSong{purchasedSong("1", "旧收藏")})
	s.favState = stateLoaded
	s.favSingers = []FollowUserRow{{Nickname: "旧关注"}}
	s.favFollowState = stateLoaded
	s.favVideos = []FavoriteVideoRow{{Title: "旧视频"}}
	s.favVideoState = stateLoaded
	s.purchased.purSongRows = mapRows([]domain.SearchSong{purchasedSong("2", "旧已购")})
	s.purchased.purSongState = stateLoaded
	s.purchased.purAlbumRows = []domain.AlbumSummary{{Title: "旧专辑"}}
	s.purchased.purAlbumState = stateLoaded
	s.socialState[socialTabFans] = stateLoaded
	s.socialPages[socialTabFans] = &SocialListPage{Users: []SocialUserView{{Nickname: "旧粉丝"}}}
	s.fmTracks = []FMTrack{{Song: purchasedSong("3", "旧FM")}}
	s.fmState = stateLoaded

	s.switchAccount(2)
	deadline := time.Now().Add(2 * time.Second)
	for {
		s.updateGate.frame()()
		if !s.accountsBusy && songFetches.Load() > 0 && albumFetches.Load() > 0 {
			break
		}
		if time.Now().After(deadline) {
			t.Fatalf("切换账号未完成：busy=%v songs=%d albums=%d", s.accountsBusy, songFetches.Load(), albumFetches.Load())
		}
		time.Sleep(5 * time.Millisecond)
	}
	if s.nickname != "用户2" {
		t.Fatalf("昵称未按新身份刷新：%q", s.nickname)
	}
	if s.favState != stateIdle || s.favTracks != nil {
		t.Fatalf("收藏歌曲缓存未清空：state=%v rows=%d", s.favState, len(s.favTracks))
	}
	if s.favFollowState != stateIdle || len(s.favSingers) != 0 {
		t.Fatalf("关注缓存未清空：state=%v rows=%d", s.favFollowState, len(s.favSingers))
	}
	if s.favVideoState != stateIdle || len(s.favVideos) != 0 {
		t.Fatalf("收藏视频缓存未清空：state=%v rows=%d", s.favVideoState, len(s.favVideos))
	}
	if s.purchased.purSongState == stateIdle && s.purchased.purSongRows != nil {
		t.Fatal("已购单曲旧行未清空")
	}
	if s.purchased.purAlbumState == stateIdle && s.purchased.purAlbumRows != nil {
		t.Fatal("已购专辑旧行未清空")
	}
	if s.socialState[socialTabFans] != stateIdle || s.socialPages[socialTabFans] != nil {
		t.Fatalf("切换账号后社交缓存未清空：state=%v page=%v", s.socialState[socialTabFans], s.socialPages[socialTabFans])
	}
	if s.fmState != stateIdle || s.fmTracks != nil {
		t.Fatalf("切换账号后 FM 缓存未清空：state=%v tracks=%d", s.fmState, len(s.fmTracks))
	}
	if songFetches.Load() == 0 || albumFetches.Load() == 0 {
		t.Fatalf("切换后应重新拉取已购内容：songs=%d albums=%d", songFetches.Load(), albumFetches.Load())
	}
}
