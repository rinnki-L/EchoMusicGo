package ui

// 「歌曲资料」页的帧测试：播放栏入口、事实/上榜渲染、ID 无效、三态与返回。

import (
	"context"
	"errors"
	"strings"
	"testing"

	"github.com/egoist/mygo/ui"
)

func songInfoFixture() *SongInfo {
	bpm := 72.0
	position := uint64(3)
	times := uint64(10)
	platforms := uint64(2)
	total := uint64(10)
	return &SongInfo{
		Facts: &SongInfoFacts{
			Title:            "晴天",
			AlbumTitle:       "叶惠美",
			Artists:          []string{"周杰伦"},
			PublishedAt:      "2003-07-31",
			Language:         "国语",
			Lyricist:         "徐若瑄",
			Composer:         "周杰伦",
			BPM:              &bpm,
			TempoDescription: "慢速",
		},
		Ranking: &SongInfoRanking{
			PlatformNum:   &platforms,
			PlatformTotal: &total,
			Entries: []SongInfoRankingEntry{
				{PlatformName: "占榜", Position: &position, Times: &times, LastTime: "2024-01-01"},
			},
		},
	}
}

func TestSongInfoPageRenders(t *testing.T) {
	s := newTestShell(ShellDeps{})
	s.page = pageSongInfo
	s.songInfoState = stateLoaded
	s.songInfo = songInfoFixture()
	s.nowPlaying = song("32100650", "晴天")

	tt := ui.NewTester(ShellView(s), 900, 650)
	tt.Frame()
	for _, want := range []string{"歌曲资料", "当前查看歌曲的资料", "叶惠美", "2003-07-31", "国语", "徐若瑄", "周杰伦", "72", "慢速", "上榜记录：2 / 10 个平台", "占榜 · 第 3 名 · 上榜 10 次 · 最近 2024-01-01"} {
		if !tt.HasText(want) {
			t.Fatalf("资料页缺少 %q：%q", want, tt.Texts())
		}
	}
}

func TestSongInfoEmptyRanking(t *testing.T) {
	s := newTestShell(ShellDeps{})
	s.page = pageSongInfo
	s.songInfoState = stateLoaded
	s.songInfo = &SongInfo{Ranking: &SongInfoRanking{}}
	tt := ui.NewTester(ShellView(s), 900, 600)
	tt.Frame()
	if !tt.HasText("这首歌还没有上榜记录") {
		t.Fatalf("空上榜应有说明：%q", tt.Texts())
	}
}

func TestPlayerBarOpensSongInfo(t *testing.T) {
	up := newUpdates()
	var asked uint64
	s := newTestShell(ShellDeps{
		Update: up.send,
		SongInfo: func(ctx context.Context, albumAudioID uint64) (*SongInfo, error) {
			asked = albumAudioID
			return songInfoFixture(), nil
		},
	})
	s.page = pageSearch
	s.hasPlaying = true
	s.nowPlaying = song("32100650", "晴天")

	tt := ui.NewTester(ShellView(s), 900, 650)
	tt.Frame()
	if err := tt.Click("资料"); err != nil {
		t.Fatalf("点击播放栏「资料」失败: %v", err)
	}
	tt.Frame()
	if s.page != pageSongInfo {
		t.Fatalf("应切到资料页，实际 %v", s.page)
	}
	if len(s.back) == 0 || s.back[len(s.back)-1].p != pageSearch {
		t.Fatalf("返回栈应记录来源页：%+v", s.back)
	}
	if s.songInfoState != stateLoading {
		t.Fatalf("进入后应为 loading，实际 %v", s.songInfoState)
	}
	up.flush(t, 1)
	if asked != 32100650 {
		t.Fatalf("应以 MixSongID 请求，实际 %d", asked)
	}
	tt.Frame()
	if !tt.HasText("上榜记录") {
		t.Fatal("加载完成后未渲染上榜记录")
	}
	// 返回来源页：歌曲资料页不再画页内返回，走标题栏统一的「后退」。
	if err := tt.Click("后退"); err != nil {
		t.Fatalf("点击标题栏后退失败: %v", err)
	}
	tt.Frame()
	if s.page != pageSearch {
		t.Fatalf("返回后 page=%v", s.page)
	}
}

func TestSongInfoWithoutPlayingAndBadID(t *testing.T) {
	s := newTestShell(ShellDeps{})
	tt := ui.NewTester(ShellView(s), 900, 600)
	tt.Frame()
	if err := tt.Click("资料"); err != nil {
		t.Fatalf("点击「资料」失败: %v", err)
	}
	tt.Frame()
	if s.page == pageSongInfo || s.notice == "" {
		t.Fatalf("没在播放时应给提示且不切页：page=%v notice=%q", s.page, s.notice)
	}

	// 有歌曲但 ID 不是数字（例如云盘残缺数据）：同样只提示。
	s.page = pageSearch
	s.hasPlaying = true
	s.nowPlaying = song("", "没有 ID 的歌")
	s.notice = ""
	tt.Frame()
	if err := tt.Click("资料"); err != nil {
		t.Fatalf("点击「资料」失败: %v", err)
	}
	tt.Frame()
	if s.page == pageSongInfo || s.notice == "" {
		t.Fatalf("ID 无效时应给提示且不切页：page=%v notice=%q", s.page, s.notice)
	}
}

// 从列表打开任意歌曲详情时，资料/长尾/分享/标题回退都必须跟目标歌曲走，
// 不能拿当前正在播放的别的歌。
func TestSongInfoUsesTargetSongNotNowPlaying(t *testing.T) {
	up := newUpdates()
	var qualityHash, climaxHash, imagesHash string
	var qualityAlbum, rankingID uint64
	var shared ShareTarget
	targetHash := strings.Repeat("a", 32)
	s := newTestShell(ShellDeps{
		Update: up.send,
		SongInfo: func(ctx context.Context, id uint64) (*SongInfo, error) {
			return &SongInfo{}, nil
		},
		SongQuality: func(ctx context.Context, hash string, albumID uint64) (*SongQualityView, error) {
			qualityHash, qualityAlbum = hash, albumID
			return nil, nil
		},
		SongClimax: func(ctx context.Context, hash string) (*SongClimaxView, error) {
			climaxHash = hash
			return nil, nil
		},
		SongRankingDetail: func(ctx context.Context, id uint64) (*SongRankingDetailView, error) {
			rankingID = id
			return nil, nil
		},
		ArtistImages: func(ctx context.Context, hash string, id uint64, count uint32) ([]string, error) {
			imagesHash = hash
			return nil, nil
		},
		ShareCopy: func(target ShareTarget, title string) error {
			shared = target
			return nil
		},
	})
	s.nowPlaying = song("111", "当前歌曲")
	target := song("222", "目标歌曲")
	target.Hash = targetHash
	target.AlbumID = "333"
	s.openSongInfo(target)
	up.flush(t, 1) // SongInfo 请求
	tt := ui.NewTester(ShellView(s), 900, 650)
	tt.Frame()     // 帧内触发 4 个长尾请求
	up.flush(t, 4) // quality / climax / ranking / images
	tt.Frame()

	if qualityHash != targetHash || qualityAlbum != 333 {
		t.Fatalf("音质请求 = hash %q album %d, want %q/333", qualityHash, qualityAlbum, targetHash)
	}
	if climaxHash != targetHash || imagesHash != targetHash {
		t.Fatalf("高潮/歌手图请求 hash = %q/%q, want %q", climaxHash, imagesHash, targetHash)
	}
	if rankingID != 222 {
		t.Fatalf("上榜详情请求 id = %d, want 222", rankingID)
	}
	if !tt.HasText("目标歌曲") {
		t.Fatalf("标题回退应显示目标歌曲：%q", tt.Texts())
	}
	if tt.HasText("当前歌曲") {
		t.Fatalf("资料页不应显示当前播放的别的歌：%q", tt.Texts())
	}
	if err := tt.Click("分享"); err != nil {
		t.Fatalf("点击分享失败: %v", err)
	}
	if shared.ID != targetHash || shared.Kind != "song" {
		t.Fatalf("分享目标 = %+v, want song/%s", shared, targetHash)
	}
}

func TestSongInfoStates(t *testing.T) {
	un := newTestShell(ShellDeps{})
	un.page = pageSongInfo
	un.loadSongInfo(1)
	if un.songInfoState != stateUnavailable {
		t.Fatalf("nil 依赖应为 unavailable，实际 %v", un.songInfoState)
	}
	tt := ui.NewTester(ShellView(un), 900, 600)
	tt.Frame()
	if !tt.HasText("未接入歌曲资料服务") {
		t.Fatal("unavailable 态未提示未接入")
	}

	up := newUpdates()
	errored := newTestShell(ShellDeps{
		Update: up.send,
		SongInfo: func(ctx context.Context, id uint64) (*SongInfo, error) {
			return nil, errors.New("网络请求失败")
		},
	})
	errored.page = pageSongInfo
	errored.loadSongInfo(1)
	up.flush(t, 1)
	tt = ui.NewTester(ShellView(errored), 900, 600)
	tt.Frame()
	if !tt.HasText("加载失败：网络请求失败") {
		t.Fatal("error 态未显示原因")
	}
	if !tt.HasText("刷新") {
		t.Fatal("error 态应保留刷新入口")
	}
}
