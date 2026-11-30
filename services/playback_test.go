package services

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"probe/domain"
	"probe/player"
	"probe/store"
)

const testHash = "abcdef0123456789abcdef0123456789"

func playbackChain() [][]byte {
	return [][]byte{
		[]byte(`{"status":1,"error_code":0,"data":{"auth":"user-auth-token","valid":1}}`),
		[]byte(`{"status":1,"error_code":0,"data":{"auth":"song-auth-token","open_time":100}}`),
		[]byte(`{"status":1,"error_code":0,"data":{"hash":"` + testHash + `","url":["https://example.com/a.mp3"],"backupUrl":["https://example.com/b.mp3"],"timeLength":100,"extName":"mp3"}}`),
	}
}

func testSong() domain.SearchSong {
	return domain.SearchSong{SongSummary: domain.SongSummary{
		ID: "111", Hash: testHash, AlbumID: "222", Title: "歌",
	}}
}

func TestQueueBoundaries(t *testing.T) {
	empty := NewQueue()
	if empty.Len() != 0 || empty.Index() != -1 {
		t.Fatalf("空队列状态不符: len=%d index=%d", empty.Len(), empty.Index())
	}
	if _, ok := empty.Current(); ok {
		t.Fatal("空队列不应有当前曲目")
	}
	if _, ok := empty.Next(); ok {
		t.Fatal("空队列 Next 应返回 false")
	}
	if _, ok := empty.Prev(); ok {
		t.Fatal("空队列 Prev 应返回 false")
	}

	s1 := testSong()
	s2 := domain.SearchSong{SongSummary: domain.SongSummary{ID: "222"}}
	s3 := domain.SearchSong{SongSummary: domain.SongSummary{ID: "333"}}
	q := NewQueue(s1, s2, s3)

	if _, ok := q.Prev(); ok {
		t.Fatal("首曲 Prev 应到头")
	}
	if cur, ok := q.Current(); !ok || cur.ID != "111" {
		t.Fatalf("当前曲目不符: %+v", cur)
	}
	for _, want := range []string{"222", "333"} {
		got, ok := q.Next()
		if !ok || got.ID != want {
			t.Fatalf("Next 应为 %s，实际 %+v ok=%v", want, got, ok)
		}
	}
	if _, ok := q.Next(); ok {
		t.Fatal("末曲 Next 应到头，不环绕")
	}
	if q.Index() != 2 {
		t.Fatalf("末曲 Next 后索引不应移动，实际 %d", q.Index())
	}
	if got, ok := q.Prev(); !ok || got.ID != "222" {
		t.Fatalf("Prev 不符: %+v ok=%v", got, ok)
	}
	if !q.SetIndex(0) || q.Index() != 0 {
		t.Fatal("SetIndex 应跳回首曲")
	}
	if q.SetIndex(3) || q.SetIndex(-1) {
		t.Fatal("SetIndex 越界应返回 false")
	}
}

func TestQueueMutationAndCallback(t *testing.T) {
	q := NewQueue()
	calls := 0
	q.OnChange(func() { calls++ })

	q.Append(testSong())
	if q.Len() != 1 || q.Index() != 0 {
		t.Fatalf("空队列 Append 后应指向第一首: len=%d index=%d", q.Len(), q.Index())
	}
	q.Append(domain.SearchSong{SongSummary: domain.SongSummary{ID: "222"}})
	if q.Len() != 2 || q.Index() != 0 {
		t.Fatalf("Append 不应移动当前索引: len=%d index=%d", q.Len(), q.Index())
	}
	q.Replace([]domain.SearchSong{testSong()})
	if q.Len() != 1 || q.Index() != 0 {
		t.Fatalf("Replace 后应重置到第一首: len=%d index=%d", q.Len(), q.Index())
	}
	q.Replace(nil)
	if q.Len() != 0 || q.Index() != -1 {
		t.Fatalf("空 Replace 后索引应为 -1: len=%d index=%d", q.Len(), q.Index())
	}
	if calls == 0 {
		t.Fatal("队列变更应触发回调")
	}

	if q.Items() == nil {
		t.Fatal("Items 不应返回 nil（空队列返回空 slice）")
	}
	// Items 返回副本。
	q.Append(testSong())
	items := q.Items()
	items[0].Title = "被改过"
	if q.Items()[0].Title == "被改过" {
		t.Fatal("Items 应返回副本")
	}
}

func TestSongFromSummary(t *testing.T) {
	summary := domain.SongSummary{ID: "9", Hash: "h", AlbumID: "8", Title: "标题"}
	got := SongFromSummary(summary)
	if got.ID != "9" || got.Hash != "h" || got.AlbumID != "8" || got.Title != "标题" {
		t.Fatalf("转换丢失字段: %+v", got)
	}
}

func TestQualityFromPreference(t *testing.T) {
	cases := []struct {
		quality string
		want    domain.Quality
	}{
		{"standard", domain.QualityStandard},
		{"higher", domain.QualityHigher},
		{"flac", domain.QualityFlac},
		{" FLAC ", domain.QualityFlac},
		{"", domain.QualityStandard},
		{"hi_res", domain.QualityStandard}, // 未支持的档位回落到标准，不猜会员能力
	}
	for _, tc := range cases {
		got := QualityFromPreference(store.Preferences{Quality: tc.quality})
		if got != tc.want {
			t.Errorf("quality=%q got=%v want=%v", tc.quality, got, tc.want)
		}
	}
}

type fakePlayer struct {
	opened    []player.Source
	playCalls int
	paused    bool
	stopped   bool
	volume    float64
	err       error
}

func (p *fakePlayer) Open(_ context.Context, src player.Source) error {
	if p.err != nil {
		return p.err
	}
	p.opened = append(p.opened, src)
	return nil
}
func (p *fakePlayer) Play()                   { p.playCalls++ }
func (p *fakePlayer) Pause()                  { p.paused = true }
func (p *fakePlayer) Stop()                   { p.stopped = true }
func (p *fakePlayer) Playing() bool           { return p.playCalls > 0 }
func (p *fakePlayer) SetVolume(v float64)     { p.volume = v }
func (p *fakePlayer) Position() time.Duration { return 0 }
func (p *fakePlayer) Duration() time.Duration { return 0 }

func TestPlaybackResolveUsesPreferencesAndMapsSource(t *testing.T) {
	st := loggedInStore(t)
	if err := store.SavePreferences(st, store.Preferences{Volume: 1, Quality: "higher"}); err != nil {
		t.Fatal(err)
	}
	lib := openLibrary(t)
	c := &fakeClient{responses: playbackChain()}
	s := NewPlayback(st, lib, c, nil)

	src, err := s.Resolve(context.Background(), testSong())
	if err != nil {
		t.Fatal(err)
	}
	if src.URL != "https://example.com/a.mp3" {
		t.Fatalf("主 URL 不符: %q", src.URL)
	}
	if len(src.Backup) != 1 || src.Backup[0] != "https://example.com/b.mp3" {
		t.Fatalf("备用 URL 不符: %v", src.Backup)
	}
	if len(c.endpoints) != 3 {
		t.Fatalf("应走三段取址链，实际 %d", len(c.endpoints))
	}
	if q := c.endpoints[2].Params["quality"]; q != "320" {
		t.Fatalf("偏好 higher 应请求 320，实际 %q", q)
	}
	if got := c.endpoints[1].Params["album_audio_id"]; got != "111" {
		t.Fatalf("SongID 映射不符: %q", got)
	}
}

func TestPlaybackResolveFallsBackWhenPreferencesCorrupt(t *testing.T) {
	st := loggedInStore(t)
	if err := os.WriteFile(filepath.Join(st.Dir(), store.PreferencesFile+".json"), []byte("{bad"), 0o644); err != nil {
		t.Fatal(err)
	}
	lib := openLibrary(t)
	c := &fakeClient{responses: playbackChain()}
	s := NewPlayback(st, lib, c, nil)

	if _, err := s.Resolve(context.Background(), testSong()); err != nil {
		t.Fatal(err)
	}
	if q := c.endpoints[2].Params["quality"]; q != "128" {
		t.Fatalf("坏偏好应回落到 standard(128)，实际 %q", q)
	}
}

func TestPlaybackResolveEmptyURLs(t *testing.T) {
	st := loggedInStore(t)
	lib := openLibrary(t)
	c := &fakeClient{responses: [][]byte{
		[]byte(`{"status":1,"error_code":0,"data":{"auth":"u","valid":1}}`),
		[]byte(`{"status":1,"error_code":0,"data":{"auth":"s","open_time":100}}`),
		[]byte(`{"status":1,"error_code":0,"data":{"hash":"` + testHash + `","url":[],"backupUrl":[]}}`),
	}}
	s := NewPlayback(st, lib, c, nil)
	_, err := s.Resolve(context.Background(), testSong())
	if err == nil || !strings.Contains(err.Error(), "没有可用 URL") {
		t.Fatalf("空 URL 应报错，实际 %v", err)
	}
}

func TestPlaybackInvalidSongDoesNotRequest(t *testing.T) {
	st := loggedInStore(t)
	lib := openLibrary(t)
	c := &fakeClient{}
	s := NewPlayback(st, lib, c, nil)
	_, err := s.Resolve(context.Background(), domain.SearchSong{SongSummary: domain.SongSummary{
		ID: "not-a-number", Hash: testHash, AlbumID: "1",
	}})
	if err == nil {
		t.Fatal("非法歌曲 ID 应报错")
	}
	if len(c.endpoints) != 0 {
		t.Fatalf("入参校验失败不应发请求，实际 %d", len(c.endpoints))
	}
}

func TestPlaybackPlayRecordsHistory(t *testing.T) {
	st := loggedInStore(t)
	lib := openLibrary(t)
	c := &fakeClient{responses: playbackChain()}
	p := &fakePlayer{}
	s := NewPlayback(st, lib, c, p)
	s.SetClock(func() time.Time { return time.Unix(1_700_000_000, 0) })

	if err := s.Play(context.Background(), testSong()); err != nil {
		t.Fatal(err)
	}
	if len(p.opened) != 1 || p.playCalls != 1 {
		t.Fatalf("播放器调用不符: opened=%d play=%d", len(p.opened), p.playCalls)
	}
	history, err := lib.RecentPlays(10)
	if err != nil {
		t.Fatal(err)
	}
	if len(history) != 1 || history[0].SongID != "111" || history[0].Source != "playback" {
		t.Fatalf("播放历史不符: %+v", history)
	}
	if !history[0].PlayedAt.Equal(time.Unix(1_700_000_000, 0)) {
		t.Fatalf("播放时间不符: %v", history[0].PlayedAt)
	}
}

func TestPlaybackPlayOpenFailureSkipsHistory(t *testing.T) {
	st := loggedInStore(t)
	lib := openLibrary(t)
	c := &fakeClient{responses: playbackChain()}
	p := &fakePlayer{err: errors.New("打开失败")}
	s := NewPlayback(st, lib, c, p)

	if err := s.Play(context.Background(), testSong()); err == nil {
		t.Fatal("打开失败应返回错误")
	}
	history, err := lib.RecentPlays(10)
	if err != nil {
		t.Fatal(err)
	}
	if len(history) != 0 {
		t.Fatalf("打开失败不应写历史: %+v", history)
	}
}

func TestPlaybackPlayCurrentAndEmptyQueue(t *testing.T) {
	st := loggedInStore(t)
	lib := openLibrary(t)
	c := &fakeClient{responses: playbackChain()}
	p := &fakePlayer{}
	s := NewPlayback(st, lib, c, p)

	if err := s.PlayCurrent(context.Background()); err == nil {
		t.Fatal("空队列 PlayCurrent 应报错")
	}
	s.Queue().Replace([]domain.SearchSong{testSong()})
	if err := s.PlayCurrent(context.Background()); err != nil {
		t.Fatal(err)
	}
	if len(p.opened) != 1 {
		t.Fatalf("PlayCurrent 应打开一次，实际 %d", len(p.opened))
	}
}

func TestPlaybackRecordPlayRequiresLibrary(t *testing.T) {
	st := openStore(t)
	s := NewPlayback(st, nil, &fakeClient{}, nil)
	if err := s.RecordPlay("111"); err == nil {
		t.Fatal("缺资料库应报错")
	}
}
