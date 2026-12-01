package ui

// 专辑详情页 / 歌手详情页的状态机与帧测试（ui.NewTester，无窗口、无网络）。
//
// 后台回调经 deps.Update 收进测试线程执行：直接执行会让 goroutine 与测试
// 线程同时读写 Shell 字段，-race 下必报。

import (
	"context"
	"errors"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"

	"probe/domain"
)

// updates 是测试用的回调收集器：后台 goroutine 只把 fn 放进 channel，
// 由测试线程取出执行。
type updates struct{ ch chan func() }

func newUpdates() *updates { return &updates{ch: make(chan func(), 16)} }

func (u *updates) send(fn func()) { u.ch <- fn }

// flush 等 want 个回调并逐个执行；超时即失败。
func (u *updates) flush(t *testing.T, want int) {
	t.Helper()
	deadline := time.After(3 * time.Second)
	for i := 0; i < want; i++ {
		select {
		case fn := <-u.ch:
			fn()
		case <-deadline:
			t.Fatalf("只收到 %d/%d 个后台回调", i, want)
		}
	}
}

// songWith 造一条带歌手/专辑 ID 的搜索结果（ID 为空串表示缺失）。
// AlbumTitle 保持 nil，专辑名由测试按需写到 SearchRow.Album 上。
func songWith(id, title, artistID, albumID string) domain.SearchSong {
	s := song(id, title)
	s.AlbumID = albumID
	if artistID != "" {
		v, _ := strconv.ParseUint(artistID, 10, 64)
		s.Artists = []domain.ArtistRef{{ID: &v, Name: "歌手"}}
	}
	return s
}

func pageOf[T any](items []T, total uint64, page, pageSize uint32) *domain.Page[T] {
	return &domain.Page[T]{Page: &page, PageSize: &pageSize, Total: &total, Items: items}
}

func albumInfoOf(id uint64, title string) *AlbumInfo {
	return &AlbumInfo{
		ID: id, Title: title, CoverURL: "", PublishedAt: "2004-08-03",
		Publisher: "杰威尔", Artists: []domain.ArtistRef{{ID: uintPtr(9), Name: "周杰伦"}},
	}
}

func artistInfoOf(id uint64, name string) *ArtistInfo {
	fans, albums := uint64(1200), uint64(14)
	return &ArtistInfo{ID: id, Name: name, Description: "华语男歌手", Fans: &fans, AlbumCount: &albums}
}

func uintPtr(v uint64) *uint64 { return &v }

func uint32Ptr(v uint32) *uint32 { return &v }

// ---------------- 专辑详情 ----------------

func TestAlbumPageStatesAndBack(t *testing.T) {
	up := newUpdates()
	s := newTestShell(ShellDeps{
		Update:      up.send,
		AlbumDetail: func(ctx context.Context, id uint64) (*AlbumInfo, error) { return albumInfoOf(id, "叶惠美"), nil },
		AlbumSongs: func(ctx context.Context, id uint64, page, size uint32) (*domain.Page[domain.SearchSong], error) {
			if id != 7 || page != 1 || size != 0 {
				t.Errorf("请求参数 id=%d page=%d size=%d", id, page, size)
			}
			return pageOf([]domain.SearchSong{song("1", "以父之名"), song("2", "晴天")}, 2, 1, 30), nil
		},
	})
	s.navigate(pageSearch)
	s.openAlbum(7, "叶惠美")

	if s.page != pageAlbum || s.albumID != 7 || s.albumInfoState != stateLoading || s.albumSongs.state != stateLoading {
		t.Fatalf("进入专辑后 page=%v info=%v songs=%v", s.page, s.albumInfoState, s.albumSongs.state)
	}
	if len(s.back) != 1 || s.back[0].p != pageSearch {
		t.Fatalf("返回栈 = %+v, want [搜索]", s.back)
	}
	up.flush(t, 2)

	if s.albumInfoState != stateLoaded || s.albumInfo == nil || s.albumInfo.PublishedAt != "2004-08-03" {
		t.Fatalf("专辑信息未加载：state=%v info=%+v", s.albumInfoState, s.albumInfo)
	}
	if s.albumSongs.state != stateLoaded || len(s.albumSongs.rows) != 2 || s.albumSongs.rows[1].Title != "晴天" {
		t.Fatalf("曲目未加载：state=%v rows=%+v", s.albumSongs.state, s.albumSongs.rows)
	}
	if s.albumTitle != "叶惠美" {
		t.Fatalf("标题 = %q", s.albumTitle)
	}
}

func TestAlbumInfoAndSongsErrorAreIndependent(t *testing.T) {
	up := newUpdates()
	s := newTestShell(ShellDeps{
		Update: up.send,
		AlbumDetail: func(ctx context.Context, id uint64) (*AlbumInfo, error) {
			return nil, errors.New("timeout\nstack trace")
		},
		AlbumSongs: func(ctx context.Context, id uint64, page, size uint32) (*domain.Page[domain.SearchSong], error) {
			return pageOf([]domain.SearchSong{song("1", "晴天")}, 1, 1, 30), nil
		},
	})
	s.openAlbum(1, "专辑")
	up.flush(t, 2)

	if s.albumInfoState != stateError {
		t.Fatalf("info state=%v, want error", s.albumInfoState)
	}
	if strings.Contains(s.albumInfoErr, "stack trace") {
		t.Fatalf("错误文案泄露堆栈：%q", s.albumInfoErr)
	}
	if s.albumSongs.state != stateLoaded || len(s.albumSongs.rows) != 1 {
		t.Fatalf("曲目应不受信息错误影响：state=%v rows=%d", s.albumSongs.state, len(s.albumSongs.rows))
	}
}

func TestAlbumEmptyAndNilDetail(t *testing.T) {
	up := newUpdates()
	s := newTestShell(ShellDeps{
		Update: up.send,
		AlbumDetail: func(ctx context.Context, id uint64) (*AlbumInfo, error) {
			return nil, nil // 上游 Option<AlbumDetail> 的空值
		},
		AlbumSongs: func(ctx context.Context, id uint64, page, size uint32) (*domain.Page[domain.SearchSong], error) {
			return pageOf[domain.SearchSong](nil, 0, 1, 30), nil
		},
	})
	s.openAlbum(3, "空专辑")
	up.flush(t, 2)
	if s.albumInfoState != stateEmpty || s.albumSongs.state != stateEmpty {
		t.Fatalf("空态不符：info=%v songs=%v", s.albumInfoState, s.albumSongs.state)
	}
}

func TestAlbumSongsPaginationAppends(t *testing.T) {
	up := newUpdates()
	s := newTestShell(ShellDeps{
		Update: up.send,
		AlbumDetail: func(ctx context.Context, id uint64) (*AlbumInfo, error) {
			return albumInfoOf(id, "专辑"), nil
		},
		AlbumSongs: func(ctx context.Context, id uint64, page, size uint32) (*domain.Page[domain.SearchSong], error) {
			switch page {
			case 1:
				return pageOf([]domain.SearchSong{song("1", "一"), song("2", "二")}, 3, 1, 30), nil
			case 2:
				return pageOf([]domain.SearchSong{song("3", "三")}, 3, 2, 30), nil
			default:
				t.Fatalf("意外的页码 %d", page)
				return nil, nil
			}
		},
	})
	s.openAlbum(5, "专辑")
	up.flush(t, 2)
	if !s.albumSongs.hasMore() {
		t.Fatal("2/3 首时应还有下一页")
	}
	if len(s.albumSongs.rows) != 2 {
		t.Fatalf("首页 rows=%d", len(s.albumSongs.rows))
	}

	s.loadMoreAlbumSongs()
	if !s.albumSongs.more {
		t.Fatal("加载下一页时应置 more")
	}
	up.flush(t, 1)
	if len(s.albumSongs.rows) != 3 || s.albumSongs.rows[2].Title != "三" {
		t.Fatalf("加载更多应追加而不是替换：rows=%+v", s.albumSongs.rows)
	}
	if s.albumSongs.page != 2 || s.albumSongs.hasMore() {
		t.Fatalf("分页状态 page=%d hasMore=%v", s.albumSongs.page, s.albumSongs.hasMore())
	}
}

func TestAlbumSongsPaginationWithoutTotal(t *testing.T) {
	up := newUpdates()
	s := newTestShell(ShellDeps{
		Update: up.send,
		AlbumDetail: func(ctx context.Context, id uint64) (*AlbumInfo, error) {
			return albumInfoOf(id, "专辑"), nil
		},
		AlbumSongs: func(ctx context.Context, id uint64, page, size uint32) (*domain.Page[domain.SearchSong], error) {
			switch page {
			case 1:
				return &domain.Page[domain.SearchSong]{
					Page: &page, PageSize: uint32Ptr(2), Items: []domain.SearchSong{song("1", "一"), song("2", "二")},
				}, nil
			case 2:
				// 服务端没有更多：空页让按钮消失。
				return &domain.Page[domain.SearchSong]{Page: &page, PageSize: uint32Ptr(2)}, nil
			}
			t.Fatalf("意外的页码 %d", page)
			return nil, nil
		},
	})
	s.openAlbum(5, "专辑")
	up.flush(t, 2)
	// 没有 total 但整页装满：按 pageSize 推断还有下一页。
	if !s.albumSongs.hasMore() {
		t.Fatalf("整页且无 total 时应允许加载更多：rows=%d pageSize=%v",
			len(s.albumSongs.rows), s.albumSongs.pageSize)
	}
	s.loadMoreAlbumSongs()
	up.flush(t, 1)
	if len(s.albumSongs.rows) != 2 {
		t.Fatalf("空页不应追加：rows=%d", len(s.albumSongs.rows))
	}
	if s.albumSongs.hasMore() {
		t.Fatal("空页后应停止加载更多")
	}
}

func TestAlbumStaleResponseIgnored(t *testing.T) {
	up := newUpdates()
	s := newTestShell(ShellDeps{
		Update: up.send,
		AlbumDetail: func(ctx context.Context, id uint64) (*AlbumInfo, error) {
			return albumInfoOf(id, "专辑"), nil
		},
		AlbumSongs: func(ctx context.Context, id uint64, page, size uint32) (*domain.Page[domain.SearchSong], error) {
			return pageOf([]domain.SearchSong{song("1", "曲")}, 1, 1, 0), nil
		},
	})
	s.showAlbum(1, "旧")
	s.showAlbum(2, "新")
	up.flush(t, 4) // 两张专辑各 info+songs

	// 用旧代号投递结果：必须被丢弃。
	s.applyAlbumSongs(s.albumSongGen-1, 1, pageOf([]domain.SearchSong{song("x", "旧曲")}, 1, 1, 0), nil)
	if s.albumSongs.state != stateLoaded || len(s.albumSongs.rows) != 1 || s.albumSongs.rows[0].Title != "曲" {
		t.Fatalf("旧响应不应生效：state=%v rows=%+v", s.albumSongs.state, s.albumSongs.rows)
	}
	s.applyAlbumInfo(s.albumGen-1, albumInfoOf(1, "旧专辑"), nil)
	if s.albumInfo == nil || s.albumInfo.Title != "专辑" {
		t.Fatalf("旧专辑信息不应生效：%+v", s.albumInfo)
	}
}

// ---------------- 歌手详情 ----------------

func TestArtistPageStatesTabsAndAlbumJump(t *testing.T) {
	up := newUpdates()
	var albumCalls int
	s := newTestShell(ShellDeps{
		Update: up.send,
		ArtistDetail: func(ctx context.Context, id uint64) (*ArtistInfo, error) {
			return artistInfoOf(id, "周杰伦"), nil
		},
		ArtistSongs: func(ctx context.Context, id uint64, page, size uint32) (*domain.Page[domain.SearchSong], error) {
			return pageOf([]domain.SearchSong{song("1", "晴天"), song("2", "夜曲")}, 2, 1, 0), nil
		},
		ArtistAlbums: func(ctx context.Context, id uint64, page, size uint32) (*domain.Page[domain.AlbumSummary], error) {
			albumCalls++
			id7 := uint64(7)
			return pageOf([]domain.AlbumSummary{
				{ID: &id7, Title: "叶惠美", PublishedAt: "2003-07-31"},
			}, 1, 1, 0), nil
		},
		AlbumDetail: func(ctx context.Context, id uint64) (*AlbumInfo, error) { return albumInfoOf(id, "叶惠美"), nil },
		AlbumSongs: func(ctx context.Context, id uint64, page, size uint32) (*domain.Page[domain.SearchSong], error) {
			return pageOf([]domain.SearchSong{song("1", "以父之名")}, 1, 1, 0), nil
		},
	})
	s.navigate(pageSearch)
	s.openArtist(9, "周杰伦")
	if s.page != pageArtist || s.artistTab != 0 || s.artistAlbums.state != stateIdle {
		t.Fatalf("进入歌手后 page=%v tab=%d albums=%v", s.page, s.artistTab, s.artistAlbums.state)
	}
	up.flush(t, 2)
	if s.artistInfoState != stateLoaded || s.artistSongs.state != stateLoaded || len(s.artistSongs.rows) != 2 {
		t.Fatalf("歌手信息/歌曲未加载：info=%v songs=%v", s.artistInfoState, s.artistSongs.state)
	}
	if s.artistName != "周杰伦" {
		t.Fatalf("名字 = %q", s.artistName)
	}
	if albumCalls != 0 {
		t.Fatalf("未切到专辑页不应请求专辑：%d", albumCalls)
	}

	// 切到「专辑」：懒加载第 1 页。
	s.artistTab = 1
	s.ensureArtistAlbums()
	up.flush(t, 1)
	if s.artistAlbums.state != stateLoaded || len(s.artistAlbums.rows) != 1 {
		t.Fatalf("专辑未加载：state=%v rows=%d", s.artistAlbums.state, len(s.artistAlbums.rows))
	}
	// 再次切到同一 Tab 不应重复请求。
	s.ensureArtistAlbums()
	if albumCalls != 1 {
		t.Fatalf("重复请求专辑：%d", albumCalls)
	}

	// 点专辑 → 专辑详情，返回栈变成 [搜索, 歌手]。
	s.openAlbum(7, "叶惠美")
	if s.page != pageAlbum || len(s.back) != 2 || s.back[1].p != pageArtist || s.back[1].id != 9 {
		t.Fatalf("进入专辑后 page=%v back=%+v", s.page, s.back)
	}
	up.flush(t, 2)
}

func TestArtistBackStackAvoidsLoop(t *testing.T) {
	// 依赖全为 nil：showAlbum/showArtist 只同步落成 unavailable，不起 goroutine。
	s := newTestShell(ShellDeps{})
	s.navigate(pageSearch)

	// 搜索 → 专辑 → 歌手 → 专辑 → 歌手……栈深受上限约束，不会无限增长。
	for i := 0; i < 30; i++ {
		s.openAlbum(uint64(100+i), "专辑")
		s.openArtist(uint64(200+i), "歌手")
	}
	if len(s.back) > maxBackEntries {
		t.Fatalf("返回栈无上限：%d", len(s.back))
	}

	// 返回：每步弹一层，最终回到搜索，且不会在专辑/歌手间死循环。
	steps := 0
	for s.page != pageSearch && steps < 100 {
		s.goBack()
		steps++
	}
	if s.page != pageSearch {
		t.Fatalf("返回 %d 步仍未回到搜索页：page=%v back=%d", steps, s.page, len(s.back))
	}
	if len(s.back) != 0 {
		t.Fatalf("回到搜索页后返回栈应清空：%d", len(s.back))
	}
}

func TestArtistSongsPaginationAppends(t *testing.T) {
	up := newUpdates()
	s := newTestShell(ShellDeps{
		Update: up.send,
		ArtistDetail: func(ctx context.Context, id uint64) (*ArtistInfo, error) {
			return artistInfoOf(id, "歌手"), nil
		},
		ArtistSongs: func(ctx context.Context, id uint64, page, size uint32) (*domain.Page[domain.SearchSong], error) {
			switch page {
			case 1:
				return pageOf([]domain.SearchSong{song("1", "一")}, 2, 1, 0), nil
			case 2:
				return pageOf([]domain.SearchSong{song("2", "二")}, 2, 2, 0), nil
			}
			return nil, nil
		},
	})
	s.openArtist(9, "歌手")
	up.flush(t, 2)
	if !s.artistSongs.hasMore() {
		t.Fatal("1/2 首时应还有下一页")
	}
	s.loadMoreArtistSongs()
	up.flush(t, 1)
	if len(s.artistSongs.rows) != 2 || s.artistSongs.rows[1].Title != "二" {
		t.Fatalf("加载更多应追加：rows=%+v", s.artistSongs.rows)
	}
}

func TestArtistUnavailableDeps(t *testing.T) {
	s := newTestShell(ShellDeps{})
	s.openArtist(9, "歌手")
	if s.artistInfoState != stateUnavailable || s.artistSongs.state != stateUnavailable {
		t.Fatalf("缺依赖应显示未接入：info=%v songs=%v", s.artistInfoState, s.artistSongs.state)
	}
	s.artistTab = 1
	s.ensureArtistAlbums()
	if s.artistAlbums.state != stateUnavailable {
		t.Fatalf("专辑缺依赖：%v", s.artistAlbums.state)
	}
}

// ---------------- 入口与返回 ----------------

func TestSearchRowInlineLinksAndPlay(t *testing.T) {
	up := newUpdates()
	s := newTestShell(ShellDeps{
		Update:      up.send,
		AlbumDetail: func(ctx context.Context, id uint64) (*AlbumInfo, error) { return albumInfoOf(id, "叶惠美"), nil },
		AlbumSongs: func(ctx context.Context, id uint64, page, size uint32) (*domain.Page[domain.SearchSong], error) {
			return pageOf[domain.SearchSong](nil, 0, 1, 0), nil
		},
		ArtistDetail: func(ctx context.Context, id uint64) (*ArtistInfo, error) {
			return artistInfoOf(id, "周杰伦"), nil
		},
		ArtistSongs: func(ctx context.Context, id uint64, page, size uint32) (*domain.Page[domain.SearchSong], error) {
			return pageOf[domain.SearchSong](nil, 0, 1, 0), nil
		},
	})
	s.page = pageSearch
	s.results = mapRows([]domain.SearchSong{songWith("1", "晴天", "9", "7")})
	s.searchState = stateLoaded

	tt := ui.NewTester(ShellView(s), 960, 640)
	tt.Frame()

	// 点歌手名 → 歌手详情。
	if err := tt.Click("歌手"); err != nil {
		t.Fatalf("点击行内歌手名失败: %v", err)
	}
	if s.page != pageArtist || s.artistID != 9 {
		t.Fatalf("点歌手名后 page=%v id=%d", s.page, s.artistID)
	}
	up.flush(t, 2)
	tt.Frame()

	// 返回搜索页。
	if err := tt.Click(s.backLabel()); err != nil {
		t.Fatalf("点击返回失败: %v", err)
	}
	tt.Frame()
	if s.page != pageSearch {
		t.Fatalf("返回后 page=%v", s.page)
	}
	tt.Frame()

	// 点标题：标题不是链接，整行播放。
	if err := tt.Click("晴天"); err != nil {
		t.Fatalf("点击标题失败: %v", err)
	}
	if s.page != pageSearch {
		t.Fatalf("点标题不应切页：page=%v", s.page)
	}
	if s.queue.Len() != 1 || s.nowPlaying.ID != "1" {
		t.Fatalf("点标题应播放整行：len=%d now=%q", s.queue.Len(), s.nowPlaying.ID)
	}
}

func TestSearchAlbumLinkOpensAlbum(t *testing.T) {
	up := newUpdates()
	s := newTestShell(ShellDeps{
		Update:      up.send,
		AlbumDetail: func(ctx context.Context, id uint64) (*AlbumInfo, error) { return albumInfoOf(id, "叶惠美"), nil },
		AlbumSongs: func(ctx context.Context, id uint64, page, size uint32) (*domain.Page[domain.SearchSong], error) {
			return pageOf[domain.SearchSong](nil, 0, 1, 0), nil
		},
	})
	s.page = pageSearch
	row := rowOfSong(songWith("1", "晴天", "9", "7"))
	row.Album = "叶惠美"
	s.results = []SearchRow{row}
	s.searchState = stateLoaded

	tt := ui.NewTester(ShellView(s), 960, 640)
	tt.Frame()
	if err := tt.Click("叶惠美"); err != nil {
		t.Fatalf("点击行内专辑名失败: %v", err)
	}
	if s.page != pageAlbum || s.albumID != 7 || s.albumTitle != "叶惠美" {
		t.Fatalf("点专辑名后 page=%v id=%d title=%q", s.page, s.albumID, s.albumTitle)
	}
	up.flush(t, 2)
}

func TestSearchAlbumLinkIgnoresInvalidID(t *testing.T) {
	s := newTestShell(ShellDeps{})
	s.page = pageSearch
	row := rowOfSong(songWith("1", "晴天", "", "not-a-number"))
	row.Album = "叶惠美"
	s.results = []SearchRow{row}
	s.searchState = stateLoaded

	tt := ui.NewTester(ShellView(s), 960, 640)
	tt.Frame()
	if err := tt.Click("叶惠美"); err != nil {
		t.Fatalf("点击专辑名失败: %v", err)
	}
	if s.page != pageSearch {
		t.Fatalf("非法专辑 ID 不应切页：page=%v", s.page)
	}
	if s.queue.Len() != 1 {
		t.Fatalf("非法 ID 的专辑名点击应退化为整行播放：len=%d", s.queue.Len())
	}
}

func TestAlbumArtistLinkOpensArtist(t *testing.T) {
	up := newUpdates()
	s := newTestShell(ShellDeps{
		Update: up.send,
		AlbumDetail: func(ctx context.Context, id uint64) (*AlbumInfo, error) {
			return albumInfoOf(id, "叶惠美"), nil
		},
		AlbumSongs: func(ctx context.Context, id uint64, page, size uint32) (*domain.Page[domain.SearchSong], error) {
			return pageOf([]domain.SearchSong{song("1", "晴天")}, 1, 1, 0), nil
		},
		ArtistDetail: func(ctx context.Context, id uint64) (*ArtistInfo, error) {
			return artistInfoOf(id, "周杰伦"), nil
		},
		ArtistSongs: func(ctx context.Context, id uint64, page, size uint32) (*domain.Page[domain.SearchSong], error) {
			return pageOf([]domain.SearchSong{song("1", "晴天")}, 1, 1, 0), nil
		},
	})
	s.navigate(pageSearch)
	s.openAlbum(7, "叶惠美")
	up.flush(t, 2)

	tt := ui.NewTester(ShellView(s), 960, 640)
	tt.Frame()
	if err := tt.Click("周杰伦"); err != nil {
		t.Fatalf("点击专辑页歌手名失败: %v", err)
	}
	if s.page != pageArtist || s.artistID != 9 {
		t.Fatalf("page=%v id=%d", s.page, s.artistID)
	}
	if len(s.back) != 2 || s.back[1].p != pageAlbum || s.back[1].id != 7 {
		t.Fatalf("返回栈 = %+v", s.back)
	}
	up.flush(t, 2)
}

func TestNavActiveForAlbumAndArtistPages(t *testing.T) {
	s := newTestShell(ShellDeps{})
	s.page = pageAlbum
	if !s.navActive(pageSearch) {
		t.Fatal("专辑详情应高亮「搜索」")
	}
	if s.navActive(pageDiscover) || s.navActive(pageLibrary) {
		t.Fatal("专辑详情不应高亮其它项")
	}
	s.page = pageArtist
	if !s.navActive(pageSearch) {
		t.Fatal("歌手详情应高亮「搜索」")
	}
}

func TestOpenAlbumArtistRejectsZeroID(t *testing.T) {
	s := newTestShell(ShellDeps{})
	s.page = pageSearch
	s.openAlbum(0, "没有 ID")
	if s.page != pageSearch || !strings.Contains(s.notice, "专辑") {
		t.Fatalf("零 ID 不应切页：page=%v notice=%q", s.page, s.notice)
	}
	s.notice = ""
	s.openArtist(0, "没有 ID")
	if s.page != pageSearch || !strings.Contains(s.notice, "歌手") {
		t.Fatalf("零 ID 不应切页：page=%v notice=%q", s.page, s.notice)
	}
}

// ---------------- 帧测试（三态 + 交互） ----------------

func TestAlbumPageRendersThreeStates(t *testing.T) {
	s := newTestShell(ShellDeps{})
	s.page = pageSearch
	s.openAlbum(7, "叶惠美")
	// 无依赖时 openAlbum 直接进 unavailable；这里手动摆成加载态验证渲染。
	s.albumInfoState = stateLoading
	s.albumSongs.reset(stateLoading)

	tt := ui.NewTester(ShellView(s), 960, 640)
	tt.Frame()
	if !tt.HasText("叶惠美") || !tt.HasText("专辑信息加载中…") || !tt.HasText("曲目加载中…") {
		t.Fatalf("加载态未渲染：%q", tt.Texts())
	}
	if !tt.HasText("返回搜索") {
		t.Fatal("缺少返回入口")
	}

	s.applyAlbumInfo(s.albumGen, nil, errors.New("timeout"))
	s.applyAlbumSongs(s.albumSongGen, 1, nil, errors.New("timeout"))
	tt.Frame()
	if !tt.HasText("专辑信息加载失败") || !tt.HasText("曲目加载失败") {
		t.Fatalf("错误态未渲染：%q", tt.Texts())
	}
	if tt.HasText("待接入") {
		t.Fatal("不应再出现「待接入」")
	}

	s.showAlbum(8, "空专辑")
	s.applyAlbumInfo(s.albumGen, nil, nil)
	s.applyAlbumSongs(s.albumSongGen, 1, nil, nil)
	tt.Frame()
	if !tt.HasText("没有找到这张专辑的详情") || !tt.HasText("没有返回曲目") {
		t.Fatalf("空态未渲染：%q", tt.Texts())
	}
}

func TestAlbumPageLoadMoreButton(t *testing.T) {
	up := newUpdates()
	s := newTestShell(ShellDeps{
		Update: up.send,
		AlbumDetail: func(ctx context.Context, id uint64) (*AlbumInfo, error) {
			return albumInfoOf(id, "专辑"), nil
		},
		AlbumSongs: func(ctx context.Context, id uint64, page, size uint32) (*domain.Page[domain.SearchSong], error) {
			if page == 1 {
				return pageOf([]domain.SearchSong{song("1", "一"), song("2", "二")}, 3, 1, 0), nil
			}
			return pageOf([]domain.SearchSong{song("3", "三")}, 3, 2, 0), nil
		},
	})
	s.openAlbum(5, "专辑")
	up.flush(t, 2)

	tt := ui.NewTester(ShellView(s), 960, 640)
	tt.Frame()
	if !tt.HasText("加载更多") {
		t.Fatalf("应渲染「加载更多」：%q", tt.Texts())
	}
	if err := tt.Click("加载更多"); err != nil {
		t.Fatalf("点击加载更多失败: %v", err)
	}
	up.flush(t, 1)
	tt.Frame()
	if len(s.albumSongs.rows) != 3 || !tt.HasText("3. 三") {
		t.Fatalf("追加后 rows=%d texts=%q", len(s.albumSongs.rows), tt.Texts())
	}
	if tt.HasText("加载更多") {
		t.Fatal("已到末尾仍显示「加载更多」")
	}
}

func TestArtistPageRendersStatesAndTabs(t *testing.T) {
	s := newTestShell(ShellDeps{})
	s.page = pageSearch
	s.openArtist(9, "周杰伦")
	s.artistInfoState = stateLoading
	s.artistSongs.reset(stateLoading)

	tt := ui.NewTester(ShellView(s), 960, 640)
	tt.Frame()
	if !tt.HasText("周杰伦") || !tt.HasText("歌手信息加载中…") || !tt.HasText("歌曲加载中…") {
		t.Fatalf("加载态未渲染：%q", tt.Texts())
	}
	if !tt.HasText("热门歌曲") || !tt.HasText("专辑") {
		t.Fatal("缺少两个 Tab")
	}

	s.applyArtistInfo(s.artistGen, artistInfoOf(9, "周杰伦"), nil)
	s.applyArtistSongs(s.artistSongGen, 1, pageOf([]domain.SearchSong{song("1", "晴天")}, 1, 1, 0), nil)
	tt.Frame()
	if !tt.HasText("粉丝 1200") || !tt.HasText("专辑 14") || !tt.HasText("华语男歌手") {
		t.Fatalf("歌手元数据未渲染：%q", tt.Texts())
	}
	if !tt.HasText("1. 晴天") {
		t.Fatal("歌曲列表未渲染")
	}

	// 切到「专辑」Tab：无依赖时显示未接入，不空白。
	if err := tt.Click("专辑"); err != nil {
		t.Fatalf("点击专辑 Tab 失败: %v", err)
	}
	tt.Frame()
	if !tt.HasText("未接入歌手专辑服务") {
		t.Fatalf("专辑 Tab 未渲染：%q", tt.Texts())
	}
}

func TestArtistPageClickAlbumRow(t *testing.T) {
	up := newUpdates()
	s := newTestShell(ShellDeps{
		Update: up.send,
		ArtistDetail: func(ctx context.Context, id uint64) (*ArtistInfo, error) {
			return artistInfoOf(id, "周杰伦"), nil
		},
		ArtistSongs: func(ctx context.Context, id uint64, page, size uint32) (*domain.Page[domain.SearchSong], error) {
			return pageOf[domain.SearchSong](nil, 0, 1, 0), nil
		},
		ArtistAlbums: func(ctx context.Context, id uint64, page, size uint32) (*domain.Page[domain.AlbumSummary], error) {
			id7 := uint64(7)
			return pageOf([]domain.AlbumSummary{{ID: &id7, Title: "叶惠美", PublishedAt: "2003-07-31"}}, 1, 1, 0), nil
		},
		AlbumDetail: func(ctx context.Context, id uint64) (*AlbumInfo, error) { return albumInfoOf(id, "叶惠美"), nil },
		AlbumSongs: func(ctx context.Context, id uint64, page, size uint32) (*domain.Page[domain.SearchSong], error) {
			return pageOf([]domain.SearchSong{song("1", "以父之名")}, 1, 1, 0), nil
		},
	})
	s.page = pageSearch
	s.openArtist(9, "周杰伦")
	up.flush(t, 2)
	s.artistTab = 1
	s.ensureArtistAlbums()
	up.flush(t, 1)

	tt := ui.NewTester(ShellView(s), 960, 640)
	tt.Frame()
	if !tt.HasText("2003") {
		t.Fatalf("专辑行应显示年份：%q", tt.Texts())
	}
	if err := tt.Click("叶惠美"); err != nil {
		t.Fatalf("点击专辑行失败: %v", err)
	}
	if s.page != pageAlbum || s.albumID != 7 {
		t.Fatalf("page=%v id=%d", s.page, s.albumID)
	}
	up.flush(t, 2)
	tt.Frame()

	// 返回歌手页（按 ID 重开），再返回搜索页。
	if err := tt.Click(s.backLabel()); err != nil {
		t.Fatalf("点击返回失败: %v", err)
	}
	tt.Frame()
	if s.page != pageArtist || s.artistID != 9 {
		t.Fatalf("返回后 page=%v id=%d", s.page, s.artistID)
	}
	up.flush(t, 2)
	tt.Frame()
	if err := tt.Click(s.backLabel()); err != nil {
		t.Fatalf("点击返回搜索失败: %v", err)
	}
	if s.page != pageSearch {
		t.Fatalf("最终 page=%v", s.page)
	}
}

// 歌手「专辑」Tab 现在渲染为 ContentCard 网格：带「共 N 张」总数行、每张专辑
// 卡显示标题与年份（对照上游 ArtistDetailPage.qml 的 artistAlbumGrid）。
func TestArtistAlbumsGridRendersCards(t *testing.T) {
	up := newUpdates()
	id7, id8 := uint64(7), uint64(8)
	s := newTestShell(ShellDeps{
		Update: up.send,
		ArtistDetail: func(ctx context.Context, id uint64) (*ArtistInfo, error) {
			return artistInfoOf(id, "周杰伦"), nil
		},
		ArtistSongs: func(ctx context.Context, id uint64, page, size uint32) (*domain.Page[domain.SearchSong], error) {
			return pageOf[domain.SearchSong](nil, 0, 1, 0), nil
		},
		ArtistAlbums: func(ctx context.Context, id uint64, page, size uint32) (*domain.Page[domain.AlbumSummary], error) {
			return pageOf([]domain.AlbumSummary{
				{ID: &id7, Title: "叶惠美", PublishedAt: "2003-07-31"},
				{ID: &id8, Title: "范特西", PublishedAt: "2001-09-14"},
			}, 2, 1, 0), nil
		},
	})
	s.page = pageSearch
	s.openArtist(9, "周杰伦")
	up.flush(t, 2)
	s.artistTab = 1
	s.ensureArtistAlbums()
	up.flush(t, 1)

	tt := ui.NewTester(ShellView(s), 960, 720)
	tt.Frame()
	if !tt.HasText("共 2 张") {
		t.Fatalf("专辑网格缺少「共 2 张」：%q", tt.Texts())
	}
	for _, want := range []string{"叶惠美", "范特西", "2003", "2001"} {
		if !tt.HasText(want) {
			t.Fatalf("专辑网格缺少 %q：%q", want, tt.Texts())
		}
	}
}
