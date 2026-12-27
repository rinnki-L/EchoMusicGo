package services

// 追加覆盖：投屏输入分支（传输命令、未连接、未知设备、纯函数映射、发现开关、
// Close 幂等）。与 cast_test.go 同包，可访问未导出字段。

import (
	"context"
	"strings"
	"testing"
	"time"

	"probe/cast"
	"probe/domain"
	"probe/player"
)

// connectFake 建一台假 DLNA 设备并把 CastService 连上去，返回已激活的服务。
func connectFake(t *testing.T) (*CastService, *smallFakeRenderer) {
	t.Helper()
	rend, srv := fakeDeviceServer(t)
	t.Cleanup(srv.Close)
	resolve := func(ctx context.Context, song domain.SearchSong) (player.Source, error) {
		return player.Source{URL: srv.URL + "/audio.mp3"}, nil
	}
	c := NewCast(resolve)
	t.Cleanup(c.Close)
	dev, err := cast.LoadDevice(context.Background(), srv.URL+"/desc.xml")
	if err != nil {
		t.Fatalf("load device: %v", err)
	}
	const id = "uuid:test"
	c.mu.Lock()
	c.known[id] = &knownDevice{identity: id, location: srv.URL + "/desc.xml", address: "127.0.0.1", av: true, fetched: true, name: "测试音箱"}
	c.devices = map[string]*cast.Device{id: dev}
	c.mu.Unlock()
	dur := uint64(180000)
	song := domain.SearchSong{SongSummary: domain.SongSummary{ID: "1", Title: "歌", DurationMS: &dur}}
	c.Connect(id, &song)
	waitCast(t, c, func(s CastSnapshot) bool { return s.Active && s.HasMedia })
	return c, rend
}

func TestCastServiceTransportCommands(t *testing.T) {
	c, _ := connectFake(t)
	if !c.Active() || !c.HasMedia() {
		t.Fatal("expected active with media")
	}
	// Accessors exercised.
	_ = c.Playing()
	_ = c.Position()
	if c.Duration() <= 0 {
		t.Errorf("duration should be known: %v", c.Duration())
	}
	c.Pause()
	c.Play()
	c.Seek(30 * time.Second)
	c.SetVolume(0.5)
	c.Stop()
	// Give the worker a moment to drain the queue; must not panic and remain usable.
	time.Sleep(50 * time.Millisecond)
	c.Disconnect()
	waitCast(t, c, func(s CastSnapshot) bool { return !s.Active })
	if c.Playing() || c.HasMedia() || c.Position() != 0 || c.Duration() != 0 {
		t.Fatal("accessors should be zero after disconnect")
	}
}

func TestCastServiceSessionCallNotConnected(t *testing.T) {
	c := NewCast(nil)
	defer c.Close()
	c.Play() // no session yet → worker records ErrNotConnected
	time.Sleep(30 * time.Millisecond)
	if c.Snapshot().Err == "" {
		t.Fatal("expected error when playing without a session")
	}
}

func TestCastServiceConnectUnknownDevice(t *testing.T) {
	c := NewCast(nil)
	defer c.Close()
	c.Connect("missing", nil)
	deadline := time.Now().Add(time.Second)
	for time.Now().Before(deadline) {
		if c.Snapshot().Err != "" {
			return
		}
		time.Sleep(10 * time.Millisecond)
	}
	t.Fatal("expected error for unknown device")
}

func TestCastServiceRefreshStopAndClose(t *testing.T) {
	c := NewCast(nil)
	// Refresh may or may not bind sockets in the sandbox; either way it must not panic.
	c.Refresh()
	_ = c.Snapshot()
	c.StopDiscovery()
	_ = c.Snapshot()
	c.Close()
	c.Close() // idempotent
	_ = c.Snapshot()
}

func TestCastNilReceivers(t *testing.T) {
	var c *CastService
	if c.Active() || c.HasMedia() || c.Playing() || c.Position() != 0 || c.Duration() != 0 {
		t.Fatal("nil receiver accessors should be zero")
	}
	if s := c.Snapshot(); s.Volume != -1 {
		t.Fatalf("nil snapshot volume=%v want -1", s.Volume)
	}
	c.Refresh()
	c.StopDiscovery()
	c.Disconnect()
	c.Play()
	c.Pause()
	c.Stop()
	c.Seek(time.Second)
	c.SetVolume(0.5)
	c.Close()
}

func TestCastPureHelpers(t *testing.T) {
	if _, ok := toCastSource(player.Source{}); ok {
		t.Error("empty source should not be usable")
	}
	src, ok := toCastSource(player.Source{Backup: []string{"http://backup/a.mp3"}})
	if !ok || src.URL != "http://backup/a.mp3" {
		t.Errorf("backup fallback failed: %+v ok=%v", src, ok)
	}
	dur := uint64(61000)
	album := "专辑"
	m := mediaFromSong(domain.SearchSong{SongSummary: domain.SongSummary{
		Title: "标题", AlbumTitle: &album, DurationMS: &dur,
		Artists: []domain.ArtistRef{{Name: "甲"}, {Name: "乙"}},
	}})
	if m.Title != "标题" || m.Album != "专辑" || m.Duration != 61*time.Second || m.Artist != "甲、乙" {
		t.Errorf("mediaFromSong=%+v", m)
	}
	if briefCastErr(nil) != "" || briefCastErr(context.Canceled) == "" {
		t.Error("briefCastErr unexpected")
	}
	if got := briefCastErr(errWithURL); containsStr(got, "http") {
		t.Errorf("briefCastErr leaked URL: %q", got)
	}
	if hostOf("http://192.168.1.3:8080/x") != "192.168.1.3" {
		t.Errorf("hostOf wrong")
	}
	if hostOf("%zz") != "" {
		t.Errorf("hostOf bad url should be empty")
	}
	d := &cast.Device{FriendlyName: "名称", Manufacturer: "厂", ModelName: "型"}
	if deviceDetail(d) == "" {
		t.Error("deviceDetail empty")
	}
	k := &knownDevice{location: "http://10.0.0.5:123/desc.xml"}
	if k.displayName() != "10.0.0.5" {
		t.Errorf("displayName fallback=%q", k.displayName())
	}
	if (&knownDevice{name: "命名设备"}).displayName() != "命名设备" {
		t.Error("displayName should prefer name")
	}
	if got := briefCastErr(errStr(strings.Repeat("x", 200))); len(got) > 120 {
		t.Errorf("briefCastErr should truncate: len=%d", len(got))
	}
	var nilC *CastService
	nilC.Connect("x", nil) // nil receiver guard

	// resolve error surfaces from PlaySong.
	bad := NewCast(func(ctx context.Context, s domain.SearchSong) (player.Source, error) {
		return player.Source{}, context.DeadlineExceeded
	})
	defer bad.Close()
	if err := bad.PlaySong(context.Background(), domain.SearchSong{}); err == nil {
		t.Error("PlaySong should return resolve error")
	}
}

var errWithURL = errStr("cast: 失败 http://secret/path?tok=1")

type errStr string

func (e errStr) Error() string { return string(e) }

func containsStr(s, sub string) bool {
	for i := 0; i+len(sub) <= len(s); i++ {
		if s[i:i+len(sub)] == sub {
			return true
		}
	}
	return false
}

func TestCastFetchDeviceAndEnsure(t *testing.T) {
	_, srv := fakeDeviceServer(t)
	t.Cleanup(srv.Close)
	c := NewCast(nil)
	t.Cleanup(c.Close)

	// fetchDevice success path populates the cached description.
	k := &knownDevice{identity: "uuid:test", location: srv.URL + "/desc.xml"}
	c.mu.Lock()
	c.known["uuid:test"] = k
	c.order = []string{"uuid:test"}
	c.mu.Unlock()
	c.fetchDevice(k, srv.URL+"/desc.xml")
	if !k.av || k.name == "" {
		t.Fatalf("fetchDevice did not confirm AVTransport: %+v", k)
	}
	if d := c.ensureDevice(k); d == nil {
		t.Fatal("ensureDevice should return cached device")
	}

	// fetchDevice error path marks failure; the device stays hidden from Snapshot.
	bad := &knownDevice{identity: "y"}
	c.fetchDevice(bad, "http://127.0.0.1:1/none")
	if !bad.failed {
		t.Fatal("bad fetch should be marked failed")
	}

	// ensureDevice fresh (not pre-cached) fetch path.
	k2 := &knownDevice{identity: "uuid:test2", location: srv.URL + "/desc.xml"}
	if d := c.ensureDevice(k2); d == nil {
		t.Fatal("ensureDevice fresh fetch failed")
	}
}

func TestCastSetOnEndedAndFire(t *testing.T) {
	c := NewCast(nil)
	defer c.Close()
	done := make(chan struct{})
	c.SetOnEnded(func() { close(done) })
	// fireEnded 异步派发：回调在独立 goroutine 里跑，等待其完成再断言。
	c.fireEnded()
	select {
	case <-done:
	case <-time.After(time.Second):
		t.Fatal("fireEnded 应异步触发 onEnded")
	}
	// enqueue after Close must not panic (hits the closed branch).
	c.Close()
	c.Play()
	c.Seek(time.Second)
	if err := c.PlaySong(context.Background(), domain.SearchSong{}); err == nil {
		t.Fatal("PlaySong with nil resolve should error")
	}
}

func TestCastConnectBadDeviceAndLoadNotConnected(t *testing.T) {
	c := NewCast(func(ctx context.Context, s domain.SearchSong) (player.Source, error) {
		return player.Source{URL: "http://127.0.0.1:1/a.mp3"}, nil
	})
	defer c.Close()
	c.mu.Lock()
	c.known["bad"] = &knownDevice{identity: "bad", location: "http://127.0.0.1:1/x"}
	c.order = []string{"bad"}
	c.mu.Unlock()
	c.Connect("bad", nil)
	waitCast(t, c, func(s CastSnapshot) bool { return s.Err != "" })
	// Loading without a live session must return ErrNotConnected.
	if err := c.PlaySong(context.Background(), domain.SearchSong{}); err == nil {
		t.Fatal("PlaySong without session should error")
	}
}

func TestCastConnectNoSong(t *testing.T) {
	_, srv := fakeDeviceServer(t)
	t.Cleanup(srv.Close)
	c := NewCast(nil)
	t.Cleanup(c.Close)
	dev, err := cast.LoadDevice(context.Background(), srv.URL+"/desc.xml")
	if err != nil {
		t.Fatalf("load device: %v", err)
	}
	c.mu.Lock()
	c.known["id"] = &knownDevice{identity: "id", location: srv.URL + "/desc.xml", address: "127.0.0.1", av: true, fetched: true, name: "D"}
	c.devices = map[string]*cast.Device{"id": dev}
	c.mu.Unlock()
	c.Connect("id", nil)
	snap := waitCast(t, c, func(s CastSnapshot) bool { return s.Active })
	if snap.HasMedia {
		t.Fatal("no song loaded should leave HasMedia false")
	}
}

func TestCastReconcileCandidates(t *testing.T) {
	c := NewCast(nil)
	defer c.Close()
	c.reconcile([]cast.Candidate{
		{Identity: "uuid:z", Location: "http://127.0.0.1:1/x", ST: "urn:...", Server: "srv"},
		{Identity: "uuid:z", Location: "http://127.0.0.1:1/x"}, // duplicate identity
	})
	c.mu.Lock()
	_, ok := c.known["uuid:z"]
	n := len(c.order)
	c.mu.Unlock()
	if !ok || n != 1 {
		t.Fatalf("reconcile did not register candidate once: ok=%v order=%d", ok, n)
	}
}
