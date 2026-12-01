package ui

// 发现页补充区块（为你推荐 / 风格推荐 / 编辑精选）的状态机与帧测试。
// 无窗口、无网络：后台回调经 deps.Update 收进测试线程执行（LESSON §五）。

import (
	"context"
	"errors"
	"strings"
	"testing"

	"github.com/egoist/mygo/ui"

	"probe/api/playlistcard"
	"probe/domain"
)

// ---------------- 为你推荐（home_discover） ----------------

func TestHomeRecommendationsLoadsAndPlays(t *testing.T) {
	q := newLocalQueue()
	up := newUpdates()
	var gotPageSize uint32
	s := newTestShell(ShellDeps{Queue: q, Update: up.send,
		HomeRecommendations: func(ctx context.Context, pageSize uint32) ([]domain.SearchSong, error) {
			gotPageSize = pageSize
			return []domain.SearchSong{song("1", "推荐一"), song("2", "推荐二")}, nil
		},
	})
	loadDiscover(s)

	s.loadHomeRecommendations()
	if s.homeState != stateLoading {
		t.Fatalf("state=%v, want loading", s.homeState)
	}
	up.flush(t, 1)
	if s.homeState != stateLoaded || len(s.homeRows) != 2 || s.homeRows[1].Title != "推荐二" {
		t.Fatalf("loaded: state=%v rows=%+v", s.homeState, s.homeRows)
	}
	if gotPageSize != homeRecommendPageSize {
		t.Fatalf("一批条数=%d, want %d", gotPageSize, homeRecommendPageSize)
	}

	tt := ui.NewTester(ShellView(s), 960, 1400)
	tt.Frame()
	if !tt.HasText("为你推荐") {
		t.Fatal("缺少「为你推荐」区块标题")
	}
	if err := tt.Click("推荐二  ·  歌手"); err != nil {
		t.Fatalf("点击推荐行失败: %v", err)
	}
	tt.Frame()
	if q.Len() != 2 || q.Index() != 1 || s.nowPlaying.ID != "2" {
		t.Fatalf("点推荐后 queue len=%d idx=%d now=%q", q.Len(), q.Index(), s.nowPlaying.ID)
	}
}

func TestHomeRecommendationsDropsEmptyIDs(t *testing.T) {
	up := newUpdates()
	s := newTestShell(ShellDeps{Update: up.send,
		HomeRecommendations: func(ctx context.Context, pageSize uint32) ([]domain.SearchSong, error) {
			return []domain.SearchSong{song("", "没有 ID"), song("1", "有 ID")}, nil
		},
	})
	loadDiscover(s)
	s.loadHomeRecommendations()
	up.flush(t, 1)
	if len(s.homeRows) != 1 || s.homeRows[0].Song.ID != "1" {
		t.Fatalf("空 ID 应被丢弃: %+v", s.homeRows)
	}
}

func TestHomeRecommendationsAppendDedupes(t *testing.T) {
	batch := 0
	up := newUpdates()
	s := newTestShell(ShellDeps{Update: up.send,
		HomeRecommendations: func(ctx context.Context, pageSize uint32) ([]domain.SearchSong, error) {
			batch++
			if batch == 1 {
				return []domain.SearchSong{song("1", "第一"), song("2", "第二")}, nil
			}
			if batch == 2 {
				return []domain.SearchSong{song("2", "第二"), song("3", "第三")}, nil
			}
			return []domain.SearchSong{song("2", "第二")}, nil
		},
	})
	loadDiscover(s)
	s.loadHomeRecommendations()
	up.flush(t, 1)

	// 换一批：追加而不是替换，按 ID 去重（2 已在列表里）。
	s.appendHomeRecommendations()
	if !s.homeAppending {
		t.Fatal("追加期间应标记 busy")
	}
	up.flush(t, 1)
	if s.homeAppending {
		t.Fatal("追加完成后应清除 busy")
	}
	if len(s.homeRows) != 3 || s.homeRows[2].Title != "第三" {
		t.Fatalf("追加去重后 rows=%+v", s.homeRows)
	}
	if s.homeNote != "" {
		t.Fatalf("有新歌时不应提示: %q", s.homeNote)
	}

	// 整批都是已出现过的歌：保留原列表，提示没有新歌。
	s.appendHomeRecommendations()
	up.flush(t, 1)
	if len(s.homeRows) != 3 {
		t.Fatalf("无新歌时不应改动列表: %+v", s.homeRows)
	}
	if !strings.Contains(s.homeNote, "暂时没有新的推荐") {
		t.Fatalf("无新歌提示不符: %q", s.homeNote)
	}

	// 整批刷新会清空去重集合，同一首歌可以重新出现（第四次仍返回「第二」）。
	s.loadHomeRecommendations()
	up.flush(t, 1)
	if len(s.homeRows) != 1 || s.homeRows[0].Title != "第二" {
		t.Fatalf("replace 应重置列表与去重集合: %+v", s.homeRows)
	}
}

func TestHomeRecommendationsAppendErrorKeepsRows(t *testing.T) {
	batch := 0
	up := newUpdates()
	s := newTestShell(ShellDeps{Update: up.send,
		HomeRecommendations: func(ctx context.Context, pageSize uint32) ([]domain.SearchSong, error) {
			batch++
			if batch == 1 {
				return []domain.SearchSong{song("1", "第一")}, nil
			}
			return nil, errors.New("connection reset\nstack trace")
		},
	})
	loadDiscover(s)
	s.loadHomeRecommendations()
	up.flush(t, 1)

	s.appendHomeRecommendations()
	up.flush(t, 1)
	if len(s.homeRows) != 1 {
		t.Fatalf("追加失败不应清空已有行: %+v", s.homeRows)
	}
	if !strings.Contains(s.homeNote, "换一批失败") || strings.Contains(s.homeNote, "stack") {
		t.Fatalf("追加失败提示不符: %q", s.homeNote)
	}
}

func TestHomeRecommendationsEmptyAndUnavailable(t *testing.T) {
	up := newUpdates()
	s := newTestShell(ShellDeps{Update: up.send,
		HomeRecommendations: func(ctx context.Context, pageSize uint32) ([]domain.SearchSong, error) {
			return nil, nil
		},
	})
	loadDiscover(s)
	s.loadHomeRecommendations()
	up.flush(t, 1)
	if s.homeState != stateEmpty {
		t.Fatalf("state=%v, want empty", s.homeState)
	}
	tt := ui.NewTester(ShellView(s), 960, 1400)
	tt.Frame()
	if !tt.HasText("暂时没有推荐歌曲") {
		t.Fatal("空态未渲染原因与下一步")
	}

	s = newTestShell(ShellDeps{})
	loadDiscover(s)
	s.loadHomeRecommendations()
	if s.homeState != stateUnavailable {
		t.Fatalf("state=%v, want unavailable", s.homeState)
	}
	tt = ui.NewTester(ShellView(s), 960, 1400)
	tt.Frame()
	if !tt.HasText("未接入为你推荐服务") {
		t.Fatal("未接入时未渲染原因")
	}
}

// ---------------- 风格推荐（everyday_style_recommend） ----------------

func stylePageOf(songs ...domain.SearchSong) *StylePage {
	return &StylePage{
		Songs: songs,
		Groups: []StyleTagGroupRow{
			{Name: "流派", Tags: []StyleTagRow{
				{ID: "1", Name: "摇滚", Selected: true},
				{ID: "2", Name: "流行"},
			}},
			{Name: "心情", Tags: []StyleTagRow{{ID: "3", Name: "开心"}}},
		},
	}
}

func TestStyleRecommendationsDefaultsAndToggle(t *testing.T) {
	var calls [][]string
	up := newUpdates()
	s := newTestShell(ShellDeps{Update: up.send,
		StyleRecommendations: func(ctx context.Context, tagIDs []string) (*StylePage, error) {
			calls = append(calls, append([]string(nil), tagIDs...))
			return stylePageOf(song("31", "风格一")), nil
		},
	})
	loadDiscover(s)

	// 首次进入：空标签，选择态取服务端 default。
	s.loadStyleRecommendations(s.styleTagIDs())
	up.flush(t, 1)
	if s.styleState != stateLoaded || len(s.styleRows) != 1 {
		t.Fatalf("loaded: state=%v rows=%+v", s.styleState, s.styleRows)
	}
	if ids := s.styleTagIDs(); len(ids) != 1 || ids[0] != "1" {
		t.Fatalf("默认选择应为 [1]，实际 %v", ids)
	}
	if len(calls) != 1 || len(calls[0]) != 0 {
		t.Fatalf("首次请求应无标签: %v", calls)
	}

	tt := ui.NewTester(ShellView(s), 960, 1600)
	tt.Frame()
	if !tt.HasText("风格推荐") {
		t.Fatal("缺少「风格推荐」区块标题")
	}
	if !tt.HasText("流派") || !tt.HasText("摇滚") || !tt.HasText("开心") {
		t.Fatal("标签分组未渲染")
	}

	// 点「流行」→ 多选累积并按分组顺序重拉。
	if err := tt.Click("流行"); err != nil {
		t.Fatalf("点击标签失败: %v", err)
	}
	tt.Frame()
	up.flush(t, 1)
	if len(calls) != 2 {
		t.Fatalf("改标签应重拉，实际请求 %d 次: %v", len(calls), calls)
	}
	if got := calls[1]; len(got) != 2 || got[0] != "1" || got[1] != "2" {
		t.Fatalf("重拉标签=%v, want [1 2]", got)
	}
	// 选择态在重拉后保留（服务端 default 不再覆盖）。
	if ids := s.styleTagIDs(); len(ids) != 2 || ids[0] != "1" || ids[1] != "2" {
		t.Fatalf("选择态未保留: %v", ids)
	}
}

func TestStyleRecommendationsEmptyKeepsFilters(t *testing.T) {
	up := newUpdates()
	s := newTestShell(ShellDeps{Update: up.send,
		StyleRecommendations: func(ctx context.Context, tagIDs []string) (*StylePage, error) {
			return stylePageOf(), nil // 分组在、歌曲空
		},
	})
	loadDiscover(s)
	s.loadStyleRecommendations(nil)
	up.flush(t, 1)
	if s.styleState != stateEmpty {
		t.Fatalf("state=%v, want empty", s.styleState)
	}
	if len(s.styleGroups) == 0 {
		t.Fatal("空结果也应保留标签分组")
	}
	tt := ui.NewTester(ShellView(s), 960, 1600)
	tt.Frame()
	if !tt.HasText("这个偏好组合暂时没有推荐") {
		t.Fatal("空态未渲染原因与下一步")
	}
	if !tt.HasText("摇滚") {
		t.Fatal("空态下筛选行应保留")
	}
}

func TestStyleRecommendationsErrorAndUnavailable(t *testing.T) {
	up := newUpdates()
	s := newTestShell(ShellDeps{Update: up.send,
		StyleRecommendations: func(ctx context.Context, tagIDs []string) (*StylePage, error) {
			return nil, errors.New("timeout\nstack")
		},
	})
	loadDiscover(s)
	s.loadStyleRecommendations(nil)
	up.flush(t, 1)
	if s.styleState != stateError || strings.Contains(s.styleErr, "stack") {
		t.Fatalf("错误态不符: state=%v err=%q", s.styleState, s.styleErr)
	}

	s = newTestShell(ShellDeps{})
	loadDiscover(s)
	s.loadStyleRecommendations(nil)
	if s.styleState != stateUnavailable {
		t.Fatalf("state=%v, want unavailable", s.styleState)
	}
	tt := ui.NewTester(ShellView(s), 960, 1600)
	tt.Frame()
	if !tt.HasText("未接入风格推荐服务") {
		t.Fatal("未接入时未渲染原因")
	}
}

// ---------------- 编辑精选（top_ip） ----------------

func editorCardOf(id, title string) playlistcard.PlaylistCard {
	return playlistcard.PlaylistCard{ID: id, Title: title, Creator: "编辑"}
}

func TestEditorPlaylistsLoadsAndOpens(t *testing.T) {
	up := newUpdates()
	var opened string
	s := newTestShell(ShellDeps{Update: up.send,
		EditorPlaylists: func(ctx context.Context) ([]playlistcard.PlaylistCard, error) {
			return []playlistcard.PlaylistCard{editorCardOf("g-9", "编辑精选一")}, nil
		},
		PublicPlaylistTracks: func(ctx context.Context, cardID string) ([]domain.SearchSong, error) {
			opened = cardID
			return []domain.SearchSong{song("1", "精选曲目")}, nil
		},
	})
	loadDiscover(s)
	s.loadEditorPlaylists()
	up.flush(t, 1)
	if s.editorState != stateLoaded || len(s.editorCards) != 1 {
		t.Fatalf("loaded: state=%v cards=%+v", s.editorState, s.editorCards)
	}

	tt := ui.NewTester(ShellView(s), 960, 1600)
	tt.Frame()
	if !tt.HasText("编辑精选") || !tt.HasText("编辑精选一") {
		t.Fatal("编辑精选区块未渲染")
	}
	if err := tt.Click("编辑精选一"); err != nil {
		t.Fatalf("点击编辑精选卡失败: %v", err)
	}
	tt.Frame()
	if s.page != pageTracks || s.tracksKind != "歌单" {
		t.Fatalf("应进入歌单曲目页: page=%v kind=%q", s.page, s.tracksKind)
	}
	up.flush(t, 1)
	if opened != "g-9" {
		t.Fatalf("公开歌单曲目请求 ID=%q, want g-9", opened)
	}
	if len(s.tracksRows) != 1 || s.tracksRows[0].Title != "精选曲目" {
		t.Fatalf("曲目未加载: %+v", s.tracksRows)
	}
}

func TestEditorPlaylistsEmptyAndUnavailable(t *testing.T) {
	up := newUpdates()
	s := newTestShell(ShellDeps{Update: up.send,
		EditorPlaylists: func(ctx context.Context) ([]playlistcard.PlaylistCard, error) {
			return nil, nil
		},
	})
	loadDiscover(s)
	s.loadEditorPlaylists()
	up.flush(t, 1)
	if s.editorState != stateEmpty {
		t.Fatalf("state=%v, want empty", s.editorState)
	}
	tt := ui.NewTester(ShellView(s), 960, 1600)
	tt.Frame()
	if !tt.HasText("编辑精选为空") {
		t.Fatal("空态未渲染原因与下一步")
	}

	s = newTestShell(ShellDeps{})
	loadDiscover(s)
	s.loadEditorPlaylists()
	if s.editorState != stateUnavailable {
		t.Fatalf("state=%v, want unavailable", s.editorState)
	}
	tt = ui.NewTester(ShellView(s), 960, 1600)
	tt.Frame()
	if !tt.HasText("未接入编辑精选服务") {
		t.Fatal("未接入时未渲染原因")
	}
}

// 三个新区块互不影响：一个失败，另一个照常显示。
func TestExtraDiscoveryBlocksFailIndependently(t *testing.T) {
	up := newUpdates()
	s := newTestShell(ShellDeps{Update: up.send,
		HomeRecommendations: func(ctx context.Context, pageSize uint32) ([]domain.SearchSong, error) {
			return nil, errors.New("boom")
		},
		StyleRecommendations: func(ctx context.Context, tagIDs []string) (*StylePage, error) {
			return stylePageOf(song("31", "风格一")), nil
		},
		EditorPlaylists: func(ctx context.Context) ([]playlistcard.PlaylistCard, error) {
			return []playlistcard.PlaylistCard{editorCardOf("g-9", "编辑精选一")}, nil
		},
	})
	loadDiscover(s)
	s.loadHomeRecommendations()
	s.loadStyleRecommendations(nil)
	s.loadEditorPlaylists()
	up.flush(t, 3)

	if s.homeState != stateError || s.styleState != stateLoaded || s.editorState != stateLoaded {
		t.Fatalf("三态互相影响: home=%v style=%v editor=%v",
			s.homeState, s.styleState, s.editorState)
	}
	tt := ui.NewTester(ShellView(s), 960, 1600)
	tt.Frame()
	if !tt.HasText("加载失败") {
		t.Fatal("为你推荐错误态未渲染")
	}
	if !tt.HasText("风格一") || !tt.HasText("编辑精选一") {
		t.Fatal("其它区块应照常渲染")
	}
}

// 「刷新」覆盖新增的三个区块。
func TestDiscoverRefreshReloadsExtraBlocks(t *testing.T) {
	up := newUpdates()
	var home, style, editor int
	s := newTestShell(ShellDeps{Update: up.send,
		HomeRecommendations: func(ctx context.Context, pageSize uint32) ([]domain.SearchSong, error) {
			home++
			return []domain.SearchSong{song("1", "推荐")}, nil
		},
		StyleRecommendations: func(ctx context.Context, tagIDs []string) (*StylePage, error) {
			style++
			return stylePageOf(song("31", "风格一")), nil
		},
		EditorPlaylists: func(ctx context.Context) ([]playlistcard.PlaylistCard, error) {
			editor++
			return []playlistcard.PlaylistCard{editorCardOf("g-9", "编辑精选一")}, nil
		},
	})
	loadDiscover(s)

	tt := ui.NewTester(ShellView(s), 960, 1600)
	tt.Frame()
	if err := tt.Click("刷新"); err != nil {
		t.Fatalf("点击刷新失败: %v", err)
	}
	up.flush(t, 3)
	if home != 1 || style != 1 || editor != 1 {
		t.Fatalf("刷新未覆盖新增区块: home=%d style=%d editor=%d", home, style, editor)
	}
}
