package ui

// 云盘页状态机与帧测试（ui.NewTester，无窗口、无网络）。
//
// 后台回调经 deps.Update 收进测试线程执行（见 LESSON §五）：直接执行会让
// goroutine 与测试线程同时读写 Shell 字段，-race 下必报。

import (
	"context"
	"errors"
	"strconv"
	"testing"

	"github.com/egoist/mygo/ui"

	"probe/domain"
)

func cloudTrackOf(id, hash, title string, fileID uint64) CloudTrack {
	s := song(id, title)
	albumAudioID, _ := strconv.ParseUint(id, 10, 64)
	return CloudTrack{
		Song:         s,
		FileID:       fileID,
		AlbumAudioID: albumAudioID,
		AudioID:      fileID + 1000,
		Hash:         hash,
		Name:         title + ".mp3",
	}
}

func cloudPageOf(tracks []CloudTrack, total uint64, page, pageSize uint32, quota CloudQuota) *CloudPage {
	return &CloudPage{Tracks: tracks, Page: page, PageSize: pageSize, Total: &total, Quota: quota}
}

func TestCloudPageStates(t *testing.T) {
	// 未登录：登录引导，不请求。
	anon := newTestShell(ShellDeps{})
	anon.page = pageCloud
	anon.ensureCloud()
	if anon.cloudRows.state != stateIdle {
		t.Fatalf("未登录应为 idle，实际 %v", anon.cloudRows.state)
	}
	tt := ui.NewTester(ShellView(anon), 900, 600)
	tt.Frame()
	if !tt.HasText("未登录") || !tt.HasText("扫码登录") {
		t.Fatalf("未登录应显示登录引导：%q", tt.Texts())
	}

	// loading
	loading := newTestShell(ShellDeps{})
	loading.loggedIn = true
	loading.page = pageCloud
	loading.cloudRows.reset(stateLoading)
	tt = ui.NewTester(ShellView(loading), 900, 600)
	tt.Frame()
	if !tt.HasText("云盘加载中") {
		t.Fatal("loading 态未显示「云盘加载中」")
	}

	// empty
	empty := newTestShell(ShellDeps{})
	empty.loggedIn = true
	empty.page = pageCloud
	empty.cloudRows.reset(stateEmpty)
	tt = ui.NewTester(ShellView(empty), 900, 600)
	tt.Frame()
	if !tt.HasText("云盘里还没有歌曲") || tt.HasText("暂无数据") {
		t.Fatalf("空态文案不符：%q", tt.Texts())
	}

	// error：只给简要原因。
	errored := newTestShell(ShellDeps{})
	errored.loggedIn = true
	errored.page = pageCloud
	errored.cloudRows.reset(stateError)
	errored.cloudRows.err = "网络连接失败"
	tt = ui.NewTester(ShellView(errored), 900, 600)
	tt.Frame()
	if !tt.HasText("云盘加载失败") || !tt.HasText("网络连接失败") {
		t.Fatalf("error 态未显示简要原因：%q", tt.Texts())
	}

	// unavailable：依赖未接线。
	unavail := newTestShell(ShellDeps{})
	unavail.loggedIn = true
	unavail.page = pageCloud
	unavail.ensureCloud()
	if unavail.cloudRows.state != stateUnavailable {
		t.Fatalf("nil 依赖应为 unavailable，实际 %v", unavail.cloudRows.state)
	}
	tt = ui.NewTester(ShellView(unavail), 900, 600)
	tt.Frame()
	if !tt.HasText("未接入云盘服务") {
		t.Fatal("unavailable 态未提示未接入")
	}
}

func TestCloudLoadPlayAndLoadMore(t *testing.T) {
	up := newUpdates()
	quota := CloudQuota{UsedBytes: 2_000_000_000, TotalBytes: 10_000_000_000, FileCount: 3}
	var played []CloudTrack
	s := newTestShell(ShellDeps{
		Update: up.send,
		Login: LoginDeps{
			CurrentUser: func() (string, bool) { return "tester", true },
		},
		CloudList: func(ctx context.Context, page, pageSize uint32) (*CloudPage, error) {
			if pageSize != 0 {
				t.Errorf("CloudList 应传 pageSize=0 由服务层归一化，实际 %d", pageSize)
			}
			if page == 1 {
				return cloudPageOf([]CloudTrack{
					cloudTrackOf("38232532", "HASH1", "第一首", 101),
					cloudTrackOf("38232533", "HASH2", "第二首", 102),
				}, 3, 1, 30, quota), nil
			}
			return cloudPageOf([]CloudTrack{
				cloudTrackOf("38232534", "HASH3", "第三首", 103),
			}, 3, 2, 30, quota), nil
		},
		PlayCloud: func(ctx context.Context, track CloudTrack) error {
			played = append(played, track)
			return nil
		},
	})
	s.navigate(pageCloud)

	tt := ui.NewTester(ShellView(s), 960, 640)
	tt.Frame()
	up.flush(t, 1) // 首屏加载
	tt.Frame()

	if s.cloudRows.state != stateLoaded || len(s.cloudRows.rows) != 2 {
		t.Fatalf("首屏未加载：state=%v rows=%d", s.cloudRows.state, len(s.cloudRows.rows))
	}
	if !tt.HasText("1. 第一首  ·  歌手") || !tt.HasText("2. 第二首  ·  歌手") {
		t.Fatalf("文件行未渲染：%q", tt.Texts())
	}
	// 配额：已用 1.9 GB / 9.3 GB · 3 个文件。
	if !tt.HasText("已用 1.9 GB / 9.3 GB · 3 个文件") {
		t.Fatalf("配额行不符：%q", tt.Texts())
	}

	// 点行播放：走 PlayCloud，不进 playback 队列。
	if err := tt.Click("1. 第一首  ·  歌手"); err != nil {
		t.Fatalf("点击行失败: %v", err)
	}
	up.flush(t, 2) // 立即重绘 + PlayCloud 结果的 applyPlay
	if len(played) != 1 || played[0].Hash != "HASH1" || played[0].FileID != 101 {
		t.Fatalf("PlayCloud 未按预期调用：%+v", played)
	}
	if !s.cloudPlaying || s.nowPlaying.ID != "38232532" {
		t.Fatalf("云盘播放状态未更新：cloudPlaying=%v now=%q", s.cloudPlaying, s.nowPlaying.ID)
	}
	if s.queue.Len() != 0 {
		t.Fatalf("云盘播放不应塞进 playback 队列，实际 len=%d", s.queue.Len())
	}

	// 加载更多：追加第 3 首。
	if !tt.HasText("加载更多") {
		t.Fatalf("应渲染「加载更多」：%q", tt.Texts())
	}
	if err := tt.Click("加载更多"); err != nil {
		t.Fatalf("点击加载更多失败: %v", err)
	}
	up.flush(t, 1)
	tt.Frame()
	if len(s.cloudRows.rows) != 3 || !tt.HasText("3. 第三首  ·  歌手") {
		t.Fatalf("追加后 rows=%d texts=%q", len(s.cloudRows.rows), tt.Texts())
	}
	if tt.HasText("加载更多") {
		t.Fatal("已到末尾仍显示「加载更多」")
	}
}

func TestCloudLoadErrorAndEmpty(t *testing.T) {
	// 端点报错：stateError，文案含简要原因。
	up := newUpdates()
	s := newTestShell(ShellDeps{
		Update: up.send,
		Login:  LoginDeps{CurrentUser: func() (string, bool) { return "tester", true }},
		CloudList: func(ctx context.Context, page, pageSize uint32) (*CloudPage, error) {
			return nil, errors.New("超时\n堆栈不该显示")
		},
	})
	s.navigate(pageCloud)
	tt := ui.NewTester(ShellView(s), 960, 640)
	tt.Frame()
	up.flush(t, 1)
	tt.Frame()
	if s.cloudRows.state != stateError {
		t.Fatalf("应为 error，实际 %v", s.cloudRows.state)
	}
	if !tt.HasText("云盘加载失败") || tt.HasText("堆栈不该显示") {
		t.Fatalf("错误文案应只含首行原因：%q", tt.Texts())
	}

	// 空页：stateEmpty。
	up2 := newUpdates()
	s2 := newTestShell(ShellDeps{
		Update: up2.send,
		Login:  LoginDeps{CurrentUser: func() (string, bool) { return "tester", true }},
		CloudList: func(ctx context.Context, page, pageSize uint32) (*CloudPage, error) {
			return cloudPageOf(nil, 0, 1, 30, CloudQuota{}), nil
		},
	})
	s2.navigate(pageCloud)
	tt = ui.NewTester(ShellView(s2), 960, 640)
	tt.Frame()
	up2.flush(t, 1)
	tt.Frame()
	if s2.cloudRows.state != stateEmpty {
		t.Fatalf("空页应为 empty，实际 %v", s2.cloudRows.state)
	}
	if !tt.HasText("云盘里还没有歌曲") {
		t.Fatalf("空态文案不符：%q", tt.Texts())
	}
}

func TestCloudDeleteNeedsConfirmation(t *testing.T) {
	up := newUpdates()
	var deletedFile, deletedAlbum uint64
	deleted := false
	s := newTestShell(ShellDeps{
		Update: up.send,
		Login:  LoginDeps{CurrentUser: func() (string, bool) { return "tester", true }},
		CloudList: func(ctx context.Context, page, pageSize uint32) (*CloudPage, error) {
			return cloudPageOf([]CloudTrack{cloudTrackOf("38232532", "HASH1", "第一首", 101)}, 1, 1, 30, CloudQuota{}), nil
		},
		DeleteCloud: func(ctx context.Context, fileID, albumAudioID uint64) error {
			deletedFile, deletedAlbum = fileID, albumAudioID
			deleted = true
			return nil
		},
	})
	s.navigate(pageCloud)
	tt := ui.NewTester(ShellView(s), 960, 640)
	tt.Frame()
	up.flush(t, 1)
	tt.Frame()

	// 点一次「删除」只进入二次确认，不真正删除。
	if err := tt.Click("删除"); err != nil {
		t.Fatalf("点击删除失败: %v", err)
	}
	up.flush(t, 1) // requestDeleteCloudTrack 立即重绘
	tt.Frame()
	if s.cloudDeleteConfirm != 101 {
		t.Fatalf("点删除应进入确认态（fileID=101），实际 %d", s.cloudDeleteConfirm)
	}
	if deleted {
		t.Fatal("二次确认前不应真正删除")
	}
	if !tt.HasText("确认删除") || !tt.HasText("取消") {
		t.Fatalf("二次确认应显示确认/取消：%q", tt.Texts())
	}

	// 确认删除 → 调用 DeleteCloud 并重载列表。
	if err := tt.Click("确认删除"); err != nil {
		t.Fatalf("点击确认删除失败: %v", err)
	}
	up.flush(t, 3) // 立即重绘 + 删除回调 + 删除成功后的首屏重载
	if !deleted || deletedFile != 101 || deletedAlbum != 38232532 {
		t.Fatalf("删除参数不符：deleted=%v file=%d album=%d", deleted, deletedFile, deletedAlbum)
	}
	if s.notice != "已删除云盘文件" {
		t.Fatalf("删除成功提示不符：%q", s.notice)
	}
}

// 进入云盘播放必须清空旧队列：否则这一首播完时 main.go 的 SetNext 会从旧队列
// （如刚听过的歌单）取下一首并用 playback 三段链错误续播。语义：云盘单曲播完即停。
func TestCloudPlayClearsQueueNoAutoNext(t *testing.T) {
	up := newUpdates()
	s := newTestShell(ShellDeps{
		Update:    up.send,
		Login:     LoginDeps{CurrentUser: func() (string, bool) { return "tester", true }},
		PlayCloud: func(ctx context.Context, track CloudTrack) error { return nil },
	})
	// 先在队列里放两首（模拟刚从歌单播放），再清掉这次 Replace 的回调。
	s.queue.Replace([]domain.SearchSong{song("p1", "歌单一"), song("p2", "歌单二")})
	up.flush(t, 1)
	if s.queue.Len() != 2 {
		t.Fatalf("前置队列应为 2，实际 %d", s.queue.Len())
	}

	rows := []CloudTrack{cloudTrackOf("38232532", "HASH1", "云盘一", 101)}
	s.playCloudRows(rows, 0)
	up.flush(t, 3) // 清空队列的 OnChange + 立即重绘 + applyPlay

	if s.queue.Len() != 0 {
		t.Fatalf("进入云盘播放后队列应清空，实际 len=%d", s.queue.Len())
	}
	if _, ok := s.queue.Next(); ok {
		t.Fatal("云盘播放后 SetNext 不应能从旧队列取到下一首")
	}
	if s.nowPlaying.ID != "38232532" {
		t.Fatalf("nowPlaying 应为云盘曲目，实际 %q", s.nowPlaying.ID)
	}
}

// 断言云盘取址走的是 PlayCloud（而非 playback 队列），且失败只提示不崩。
func TestCloudPlayFailureShowsError(t *testing.T) {
	up := newUpdates()
	s := newTestShell(ShellDeps{
		Update: up.send,
		Login:  LoginDeps{CurrentUser: func() (string, bool) { return "tester", true }},
		PlayCloud: func(ctx context.Context, track CloudTrack) error {
			return errors.New("取址失败")
		},
	})
	s.page = pageCloud
	rows := []CloudTrack{cloudTrackOf("38232532", "HASH1", "第一首", 101)}
	// 直接调用播放路径（不经 Tester 点击），断言失败进入 playErr。
	s.playCloudRows(rows, 0)
	up.flush(t, 2) // 立即重绘 + applyPlay 结果
	if s.playErr == "" {
		t.Fatal("取址失败应给出播放错误提示")
	}
}
