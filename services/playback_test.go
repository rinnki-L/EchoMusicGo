package services

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"probe/apierr"
	"probe/apiutil"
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
	lastSeek  time.Duration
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
func (p *fakePlayer) Seek(t time.Duration)    { p.lastSeek = t }

// effectPlayer 在 fakePlayer 上固定播放状态与位置，用来断言「切伴奏保留现场」。
type effectPlayer struct {
	fakePlayer
	pos     time.Duration
	playing bool
}

func (p *effectPlayer) Playing() bool           { return p.playing }
func (p *effectPlayer) Position() time.Duration { return p.pos }

// blockingPlaybackClient 在第 blockAt 次端点请求上阻塞，模拟取址延迟；用于
// 锁定 PlayEffect 返回后是否还会 Open 的竞态。
type blockingPlaybackClient struct {
	base    *fakeClient
	blockAt int
	mu      sync.Mutex
	calls   int
	started chan struct{}
	release chan struct{}
}

func (c *blockingPlaybackClient) RequestEndpoint(ctx context.Context, id apiutil.Identity, ep apiutil.Endpoint) ([]byte, error) {
	c.mu.Lock()
	c.calls++
	n := c.calls
	c.mu.Unlock()
	if n == c.blockAt {
		close(c.started)
		<-c.release
	}
	return c.base.RequestEndpoint(ctx, id, ep)
}

func TestPlaybackPlayEffectKeepsPositionAndUsesAccompaniment(t *testing.T) {
	st := loggedInStore(t)
	lib := openLibrary(t)
	c := &fakeClient{responses: playbackChain()}
	p := &effectPlayer{pos: 42 * time.Second, playing: true}
	s := NewPlayback(st, lib, c, p)

	if err := s.PlayEffect(context.Background(), testSong(), domain.EffectAccompaniment); err != nil {
		t.Fatal(err)
	}
	if len(p.opened) != 1 || p.playCalls != 1 {
		t.Fatalf("应重新打开并继续播放: opened=%d play=%d", len(p.opened), p.playCalls)
	}
	if p.lastSeek != 42*time.Second {
		t.Fatalf("切换伴奏未保留进度: %v", p.lastSeek)
	}
	if len(c.endpoints) != 3 {
		t.Fatalf("应走三段取址链，实际 %d", len(c.endpoints))
	}
	if q := c.endpoints[2].Params["quality"]; q != "magic_acappella" {
		t.Fatalf("伴奏取址 quality 应为 magic_acappella，实际 %q", q)
	}
	// 切换音效不是一次新的播放：不重复写历史。
	history, err := lib.RecentPlays(10)
	if err != nil {
		t.Fatal(err)
	}
	if len(history) != 0 {
		t.Fatalf("切伴奏不应写播放历史: %+v", history)
	}
}

func TestPlaybackPlayEffectPausedStaysPaused(t *testing.T) {
	st := loggedInStore(t)
	lib := openLibrary(t)
	c := &fakeClient{responses: playbackChain()}
	p := &effectPlayer{pos: 7 * time.Second, playing: false}
	s := NewPlayback(st, lib, c, p)

	if err := s.PlayEffect(context.Background(), testSong(), domain.EffectNone); err != nil {
		t.Fatal(err)
	}
	if p.playCalls != 0 {
		t.Fatalf("暂停态切音效不应自动播放，play=%d", p.playCalls)
	}
	if p.lastSeek != 7*time.Second {
		t.Fatalf("暂停态也应保留进度: %v", p.lastSeek)
	}
	if q := c.endpoints[2].Params["quality"]; q != "128" {
		t.Fatalf("原唱（EffectNone）应保留普通音质，实际 %q", q)
	}
}

func TestPlaybackPlayEffectDropsWhenQueueMoved(t *testing.T) {
	st := loggedInStore(t)
	lib := openLibrary(t)
	client := &blockingPlaybackClient{
		base: &fakeClient{responses: playbackChain()}, blockAt: 3,
		started: make(chan struct{}), release: make(chan struct{}),
	}
	p := &effectPlayer{pos: 42 * time.Second, playing: true}
	s := NewPlayback(st, lib, client, p)
	other := testSong()
	other.ID = "222"
	s.Queue().Replace([]domain.SearchSong{testSong(), other})
	s.Queue().SetIndex(0)

	errCh := make(chan error, 1)
	go func() {
		errCh <- s.PlayEffect(context.Background(), testSong(), domain.EffectAccompaniment)
	}()
	<-client.started
	s.Queue().SetIndex(1) // 自动续播/切歌：队列已换到下一首
	close(client.release)
	err := <-errCh
	var apiErr *apierr.ApiError
	if !errors.As(err, &apiErr) || apiErr.Kind != apierr.KindCancelled {
		t.Fatalf("队列已换人时应取消，实际 %v", err)
	}
	if len(p.opened) != 0 || p.playCalls != 0 {
		t.Fatalf("迟到结果不应产生播放副作用: opened=%d play=%d", len(p.opened), p.playCalls)
	}
}

func TestPlaybackPlayEffectDropsAfterContextCancel(t *testing.T) {
	st := loggedInStore(t)
	lib := openLibrary(t)
	client := &blockingPlaybackClient{
		base: &fakeClient{responses: playbackChain()}, blockAt: 3,
		started: make(chan struct{}), release: make(chan struct{}),
	}
	p := &effectPlayer{pos: 10 * time.Second, playing: true}
	s := NewPlayback(st, lib, client, p)
	ctx, cancel := context.WithCancel(context.Background())

	errCh := make(chan error, 1)
	go func() {
		errCh <- s.PlayEffect(ctx, testSong(), domain.EffectAccompaniment)
	}()
	<-client.started
	cancel()
	close(client.release)
	err := <-errCh
	var apiErr *apierr.ApiError
	if !errors.As(err, &apiErr) || apiErr.Kind != apierr.KindCancelled {
		t.Fatalf("ctx 已取消时应返回 cancelled，实际 %v", err)
	}
	if len(p.opened) != 0 {
		t.Fatalf("取消后不应 Open: %d", len(p.opened))
	}
}

func TestPlaybackInvalidatePendingPlayDropsEffect(t *testing.T) {
	st := loggedInStore(t)
	lib := openLibrary(t)
	client := &blockingPlaybackClient{
		base: &fakeClient{responses: playbackChain()}, blockAt: 3,
		started: make(chan struct{}), release: make(chan struct{}),
	}
	p := &effectPlayer{pos: 10 * time.Second, playing: true}
	s := NewPlayback(st, lib, client, p)

	errCh := make(chan error, 1)
	go func() {
		errCh <- s.PlayEffect(context.Background(), testSong(), domain.EffectAccompaniment)
	}()
	<-client.started
	s.InvalidatePendingPlay() // 自动续播切点
	close(client.release)
	err := <-errCh
	var apiErr *apierr.ApiError
	if !errors.As(err, &apiErr) || apiErr.Kind != apierr.KindCancelled {
		t.Fatalf("自动续播切点应作废旧效果请求，实际 %v", err)
	}
	if len(p.opened) != 0 {
		t.Fatalf("作废后不应 Open: %d", len(p.opened))
	}
}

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

func TestPlaybackPlayDirectSongNotQueueCurrent(t *testing.T) {
	st := loggedInStore(t)
	lib := openLibrary(t)
	c := &fakeClient{responses: playbackChain()}
	p := &fakePlayer{}
	s := NewPlayback(st, lib, c, p)
	first := testSong()
	direct := testSong()
	direct.ID = "222"
	s.Queue().Replace([]domain.SearchSong{first, direct})
	s.Queue().SetIndex(0)

	// 歌词命中直接播放：目标歌在队列里但不是当前曲，不能按队列成员资格取消。
	if err := s.Play(context.Background(), direct); err != nil {
		t.Fatalf("歌词命中直接播放不应被取消: %v", err)
	}
	if len(p.opened) != 1 || p.playCalls != 1 {
		t.Fatalf("应正常打开并播放: opened=%d play=%d", len(p.opened), p.playCalls)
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

// queueSongs 造一组 ID 明确的队列曲目，便于断言顺序与索引。
func queueSongs(ids ...string) []domain.SearchSong {
	out := make([]domain.SearchSong, 0, len(ids))
	for _, id := range ids {
		out = append(out, domain.SearchSong{SongSummary: domain.SongSummary{ID: id, Title: "歌" + id}})
	}
	return out
}

func queueIDs(q *Queue) []string {
	items := q.Items()
	out := make([]string, len(items))
	for i, item := range items {
		out[i] = item.ID
	}
	return out
}

func assertQueueIDs(t *testing.T, q *Queue, want ...string) {
	t.Helper()
	got := queueIDs(q)
	if len(got) != len(want) {
		t.Fatalf("队列顺序 %v, want %v", got, want)
	}
	for i := range want {
		if got[i] != want[i] {
			t.Fatalf("队列顺序 %v, want %v", got, want)
		}
	}
}

func TestQueueInsertAfterNextSequence(t *testing.T) {
	q := NewQueue(queueSongs("a", "b", "c")...)
	q.SetIndex(0)
	if !q.InsertAfterNext(queueSongs("x", "y")...) {
		t.Fatal("InsertAfterNext 应返回 true")
	}
	assertQueueIDs(t, q, "a", "x", "y", "b", "c")
	if q.Index() != 0 {
		t.Fatalf("插入下一首不应移动当前索引，实际 %d", q.Index())
	}
	// 一次性强制下一首只作用一次；其后按新顺序继续。
	for _, want := range []string{"x", "y", "b"} {
		got, ok := q.Next()
		if !ok || got.ID != want {
			t.Fatalf("Next 应为 %s，实际 %+v ok=%v", want, got, ok)
		}
	}
}

func TestQueueInsertAfterNextSingleLoop(t *testing.T) {
	q := NewQueue(queueSongs("a", "b")...)
	q.SetMode(PlayModeSingle)
	q.SetIndex(0)
	q.InsertAfterNext(queueSongs("x")...)
	got, ok := q.Next()
	if !ok || got.ID != "x" {
		t.Fatalf("单曲循环下「下一首播放」应强制返回插入曲，实际 %+v ok=%v", got, ok)
	}
	// 强制目标消费后回到单曲循环：Next 仍返回同一首。
	again, ok := q.Next()
	if !ok || again.ID != "x" {
		t.Fatalf("强制目标之后应恢复单曲循环，实际 %+v ok=%v", again, ok)
	}
}

func TestQueueInsertAfterNextShuffleForcedOnce(t *testing.T) {
	q := NewQueue(queueSongs("a", "b", "c", "d")...)
	q.SetMode(PlayModeShuffle)
	q.SetIndex(0)
	q.InsertAfterNext(queueSongs("x")...)
	got, ok := q.Next()
	if !ok || got.ID != "x" {
		t.Fatalf("随机模式应先播强制下一首，实际 %+v ok=%v", got, ok)
	}
	prev, ok := q.Prev()
	if !ok || prev.ID != "a" {
		t.Fatalf("Prev 应回到插曲前的当前曲，实际 %+v ok=%v", prev, ok)
	}
	next, ok := q.Next()
	if !ok || next.ID == "x" {
		t.Fatalf("强制目标消费后不应再被强制，实际 %+v ok=%v", next, ok)
	}
}

func TestQueueRemoveNonCurrentAdjustsIndex(t *testing.T) {
	q := NewQueue(queueSongs("a", "b", "c", "d")...)
	q.SetIndex(2) // c
	if !q.RemoveAt(0) {
		t.Fatal("RemoveAt 应成功")
	}
	assertQueueIDs(t, q, "b", "c", "d")
	if q.Index() != 1 || q.Detached() {
		t.Fatalf("移出当前曲之前一项后索引应跟随 c：index=%d detached=%v", q.Index(), q.Detached())
	}
	if cur, ok := q.Current(); !ok || cur.ID != "c" {
		t.Fatalf("当前曲应仍为 c，实际 %+v ok=%v", cur, ok)
	}
	if got, ok := q.Next(); !ok || got.ID != "d" {
		t.Fatalf("Next 应为 d，实际 %+v ok=%v", got, ok)
	}
	if got, ok := q.Prev(); !ok || got.ID != "c" {
		t.Fatalf("Prev 应为 c，实际 %+v ok=%v", got, ok)
	}
}

func TestQueueRemoveCurrentKeepsDetachedUntilNext(t *testing.T) {
	q := NewQueue(queueSongs("a", "b", "c", "d")...)
	q.SetIndex(1) // b
	if !q.RemoveAt(1) {
		t.Fatal("RemoveAt 应成功")
	}
	assertQueueIDs(t, q, "a", "c", "d")
	if !q.Detached() || q.Index() != 1 {
		t.Fatalf("移出当前曲后应 detached 且索引指向下一首：detached=%v index=%d", q.Detached(), q.Index())
	}
	// detached 状态下 Current 已是下一首，但 Next 只消费一次、不跳格。
	got, ok := q.Next()
	if !ok || got.ID != "c" {
		t.Fatalf("detached 后 Next 应为 c，实际 %+v ok=%v", got, ok)
	}
	if q.Detached() {
		t.Fatal("Next 消费后应恢复非 detached")
	}
	got, ok = q.Next()
	if !ok || got.ID != "d" {
		t.Fatalf("消费 detached 后 Next 应为 d，实际 %+v ok=%v", got, ok)
	}
}

func TestQueueRemoveCurrentLastStopsAutoNext(t *testing.T) {
	q := NewQueue(queueSongs("a", "b", "c")...)
	q.SetIndex(2)
	q.RemoveAt(2)
	assertQueueIDs(t, q, "a", "b")
	if !q.Detached() || q.Index() != -1 {
		t.Fatalf("移出末曲后应 detached 且 index=-1：detached=%v index=%d", q.Detached(), q.Index())
	}
	if _, ok := q.Next(); ok {
		t.Fatal("没有下一首时 Next 应返回 false")
	}
}

func TestQueueClearKeepsNoAutoNext(t *testing.T) {
	q := NewQueue(queueSongs("a", "b")...)
	q.SetIndex(1)
	q.Clear()
	if q.Len() != 0 || q.Index() != -1 || q.Detached() {
		t.Fatalf("Clear 后应空且 index=-1：len=%d index=%d detached=%v", q.Len(), q.Index(), q.Detached())
	}
	if _, ok := q.Next(); ok {
		t.Fatal("清空后 Next 应返回 false")
	}
}

func TestQueueMoveKeepsCurrentAndShuffleHistory(t *testing.T) {
	q := NewQueue(queueSongs("a", "b", "c", "d")...)
	q.SetMode(PlayModeShuffle)
	q.SetIndex(2) // c：played/history 都是 2
	if !q.Move([]int{0}, 3) {
		t.Fatal("Move 应返回 true")
	}
	assertQueueIDs(t, q, "b", "c", "a", "d")
	if q.Index() != 1 {
		t.Fatalf("当前曲应跟随 c 移到索引 1，实际 %d", q.Index())
	}
	if cur, ok := q.Current(); !ok || cur.ID != "c" {
		t.Fatalf("重排后当前曲应仍为 c，实际 %+v ok=%v", cur, ok)
	}
	if !q.Move([]int{1}, 0) {
		t.Fatal("再次 Move 应返回 true")
	}
	assertQueueIDs(t, q, "c", "b", "a", "d")
	if q.Index() != 0 {
		t.Fatalf("当前曲应跟随 c 移到索引 0，实际 %d", q.Index())
	}
}

func TestQueueRemoveForceTargetClearsOverride(t *testing.T) {
	q := NewQueue(queueSongs("a", "b", "c")...)
	q.SetIndex(0)
	q.InsertAfterNext(queueSongs("x")...)
	if !q.RemoveAt(1) {
		t.Fatal("RemoveAt 应成功")
	}
	assertQueueIDs(t, q, "a", "b", "c")
	if got, ok := q.Next(); !ok || got.ID != "b" {
		t.Fatalf("强制目标被移出后应按原顺序到 b，实际 %+v ok=%v", got, ok)
	}
}

func TestQueueInsertWhileDetachedGoesBeforeNext(t *testing.T) {
	q := NewQueue(queueSongs("a", "b", "c")...)
	q.SetIndex(1) // b
	q.RemoveAt(1)
	assertQueueIDs(t, q, "a", "c")
	if !q.Detached() || q.Index() != 1 {
		t.Fatalf("前置状态不符：detached=%v index=%d", q.Detached(), q.Index())
	}
	q.InsertAfterNext(queueSongs("x")...)
	assertQueueIDs(t, q, "a", "x", "c")
	if got, ok := q.Next(); !ok || got.ID != "x" {
		t.Fatalf("detached 中插入的下一首应先播 x，实际 %+v ok=%v", got, ok)
	}
	if q.Detached() {
		t.Fatal("插入曲开始播放后应恢复非 detached")
	}
	if got, ok := q.Next(); !ok || got.ID != "c" {
		t.Fatalf("随后应接原来的下一首 c，实际 %+v ok=%v", got, ok)
	}
}

func TestQueueEditOutOfRangeIsSafe(t *testing.T) {
	q := NewQueue(queueSongs("a", "b")...)
	q.SetIndex(0)
	if q.RemoveAt(-1) || q.RemoveAt(9) {
		t.Fatal("越界 RemoveAt 应返回 false")
	}
	if q.Move(nil, 0) || q.Move([]int{99}, 0) {
		t.Fatal("无效 Move 应返回 false")
	}
	if q.InsertAfterNext() {
		t.Fatal("空 InsertAfterNext 应返回 false")
	}
	assertQueueIDs(t, q, "a", "b")
	if q.Index() != 0 {
		t.Fatalf("越界操作不应改变索引，实际 %d", q.Index())
	}
}

// 启动恢复：上次在播放应记录为自动续播，暂停则保持暂停；队列与进度都要还原。
func TestPlaybackRestoreAutoPlayFlag(t *testing.T) {
	for _, tc := range []struct {
		name    string
		playing bool
	}{
		{"上次在播放", true},
		{"上次暂停", false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			st := loggedInStore(t)
			lib := openLibrary(t)
			song := testSong()
			if err := store.SavePlaybackState(st, store.PlaybackState{
				Items:      []domain.SongSummary{song.SongSummary},
				Index:      0,
				PositionMs: 42000,
				Playing:    tc.playing,
			}); err != nil {
				t.Fatal(err)
			}
			s := NewPlayback(st, lib, nil, &fakePlayer{})
			s.Restore()
			if got := s.RestoreAutoPlay(); got != tc.playing {
				t.Fatalf("RestoreAutoPlay = %v, want %v", got, tc.playing)
			}
			if cur, ok := s.Queue().Current(); !ok || cur.ID != song.ID {
				t.Fatalf("恢复后当前曲目不符: %+v ok=%v", cur, ok)
			}
			if s.resumePos != 42*time.Second || s.resumeSongID != song.ID {
				t.Fatalf("恢复进度未记录: pos=%v id=%q", s.resumePos, s.resumeSongID)
			}
		})
	}
}

// SaveState 应把「退出瞬间是否在播放」写盘，供下次启动决定是否自动续播。
func TestPlaybackSaveStateCapturesPlaying(t *testing.T) {
	st := loggedInStore(t)
	lib := openLibrary(t)
	p := &fakePlayer{playCalls: 1} // 模拟正在播放
	s := NewPlayback(st, lib, nil, p)
	s.Queue().Replace([]domain.SearchSong{testSong()})
	s.SaveState()

	got, found, err := store.LoadPlaybackState(st)
	if err != nil || !found {
		t.Fatalf("读取状态失败: found=%v err=%v", found, err)
	}
	if !got.Playing {
		t.Fatal("正在播放时 SaveState 应记 Playing=true")
	}

	p.playCalls = 0 // 模拟已暂停
	s.SaveState()
	got, _, err = store.LoadPlaybackState(st)
	if err != nil {
		t.Fatal(err)
	}
	if got.Playing {
		t.Fatal("暂停时 SaveState 应记 Playing=false")
	}
}

// 恢复后首次播放当前曲：应取址 + Open + Play，并把进度 Seek 回上次位置。
func TestPlaybackFirstPlayAfterRestoreSeeksAndPlays(t *testing.T) {
	st := loggedInStore(t)
	lib := openLibrary(t)
	song := testSong()
	if err := store.SavePlaybackState(st, store.PlaybackState{
		Items:      []domain.SongSummary{song.SongSummary},
		Index:      0,
		PositionMs: 42000,
		Playing:    false,
	}); err != nil {
		t.Fatal(err)
	}
	c := &fakeClient{responses: playbackChain()}
	p := &fakePlayer{}
	s := NewPlayback(st, lib, c, p)
	s.Restore()

	if err := s.Play(context.Background(), song); err != nil {
		t.Fatal(err)
	}
	if len(p.opened) != 1 || p.playCalls != 1 {
		t.Fatalf("首次播放应 Open 一次并 Play 一次: opened=%d play=%d", len(p.opened), p.playCalls)
	}
	if p.lastSeek != 42*time.Second {
		t.Fatalf("应 Seek 回上次进度 42s，实际 %v", p.lastSeek)
	}
	if s.resumeSongID != "" || s.resumePos != 0 {
		t.Fatalf("恢复进度应在首次播放后清空: id=%q pos=%v", s.resumeSongID, s.resumePos)
	}
}

// 恢复后尚未起播时，定时 SaveState 不能用 0 覆盖恢复出的进度。
func TestPlaybackSaveStatePreservesRestorePosition(t *testing.T) {
	st := loggedInStore(t)
	lib := openLibrary(t)
	song := testSong()
	if err := store.SavePlaybackState(st, store.PlaybackState{
		Items: []domain.SongSummary{song.SongSummary}, Index: 0, PositionMs: 42000,
	}); err != nil {
		t.Fatal(err)
	}
	p := &fakePlayer{} // Position() 恒为 0，模拟播放器未装载音源
	s := NewPlayback(st, lib, nil, p)
	s.Restore()
	s.SaveState() // 模拟 5 秒定时保存
	got, _, err := store.LoadPlaybackState(st)
	if err != nil {
		t.Fatal(err)
	}
	if got.PositionMs != 42000 {
		t.Fatalf("未起播时不应清零恢复进度，实际 %d", got.PositionMs)
	}
}
