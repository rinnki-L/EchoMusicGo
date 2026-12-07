package services

// 离线歌单缓存回退测试：网络/非业务性失败 → 返回 SQLite 缓存并打「来自缓存」
// 的日志；缓存为空 → 原错误不变；业务/认证错误 → 不走缓存，原样上抛。

import (
	"bytes"
	"context"
	"log"
	"strings"
	"testing"

	"probe/apierr"
	"probe/domain"
	"probe/store"
)

// captureLog 重定向标准日志到缓冲区，供断言「回退到离线缓存」信号。
func captureLog(t *testing.T) *bytes.Buffer {
	t.Helper()
	var buf bytes.Buffer
	prev := log.Writer()
	log.SetOutput(&buf)
	t.Cleanup(func() { log.SetOutput(prev) })
	return &buf
}

func seedPlaylistCache(t *testing.T, lib *store.Library) {
	t.Helper()
	if err := lib.UpsertPlaylists([]store.PlaylistRecord{
		{ID: "2", Title: "自建", CoverURL: "http://img/c.jpg", Kind: "owned"},
		{ID: "11", Title: "收藏", CoverURL: "http://img/d.jpg", Kind: "collected"},
	}); err != nil {
		t.Fatal(err)
	}
}

func seedTrackCache(t *testing.T, lib *store.Library) {
	t.Helper()
	if err := lib.ReplacePlaylistTracks("2", []domain.SongSummary{
		{ID: "111", Hash: "abcdef0123456789abcdef0123456789", Title: "第一首", CoverURL: "http://img/c.jpg"},
		{ID: "333", Hash: "fedcba9876543210fedcba9876543210", Title: "第二首"},
	}); err != nil {
		t.Fatal(err)
	}
}

// 网络失败 + 有缓存：返回缓存内容并打回退日志。
func TestLibraryPlaylistTracksFallsBackToCacheOnTransportError(t *testing.T) {
	st := loggedInStore(t)
	lib := openLibrary(t)
	// 先用正常响应把曲目写进缓存。
	ok := &fakeClient{responses: [][]byte{[]byte(tracksJSON)}}
	if _, err := NewLibrary(st, lib, ok).PlaylistTracks(context.Background(), 2); err != nil {
		t.Fatal(err)
	}

	logs := captureLog(t)
	fail := &fakeClient{err: apierr.TransportTimeout()}
	songs, err := NewLibrary(st, lib, fail).PlaylistTracks(context.Background(), 2)
	if err != nil {
		t.Fatalf("网络失败应回退缓存，实际 err=%v", err)
	}
	if len(songs) != 2 || songs[0].ID != "111" || songs[1].ID != "333" {
		t.Fatalf("回退内容不符: %+v", songs)
	}
	if !strings.Contains(logs.String(), "回退到离线缓存") {
		t.Fatalf("缺少「来自缓存」日志: %q", logs.String())
	}
}

// 网络失败 + 缓存为空：原错误不变，不伪造空列表。
func TestLibraryPlaylistTracksTransportErrorWithoutCacheKeepsError(t *testing.T) {
	st := loggedInStore(t)
	lib := openLibrary(t)
	fail := &fakeClient{err: apierr.TransportTimeout()}
	songs, err := NewLibrary(st, lib, fail).PlaylistTracks(context.Background(), 2)
	if err == nil {
		t.Fatal("缓存为空时应返回原错误")
	}
	if e, ok := err.(*apierr.ApiError); !ok || e.Kind != apierr.KindTransport {
		t.Fatalf("应原样返回 transport 错误，实际 %v", err)
	}
	if songs != nil {
		t.Fatalf("缓存为空不应伪造曲目: %+v", songs)
	}
}

// 业务错误 + 有缓存：不走缓存，业务错误原样上抛。
func TestLibraryPlaylistTracksBusinessErrorDoesNotUseCache(t *testing.T) {
	st := loggedInStore(t)
	lib := openLibrary(t)
	seedTrackCache(t, lib)

	logs := captureLog(t)
	fail := &fakeClient{err: apierr.Business(30203)}
	songs, err := NewLibrary(st, lib, fail).PlaylistTracks(context.Background(), 2)
	if e, ok := err.(*apierr.ApiError); !ok || e.Kind != apierr.KindBusiness {
		t.Fatalf("业务错误应原样返回，实际 %v", err)
	}
	if songs != nil {
		t.Fatalf("业务错误不应返回缓存: %+v", songs)
	}
	if strings.Contains(logs.String(), "回退到离线缓存") {
		t.Fatalf("业务错误不应触发回退日志: %q", logs.String())
	}
}

// 认证错误（未登录/权限）+ 有缓存：不走缓存。
func TestLibraryPlaylistTracksAuthenticationErrorDoesNotUseCache(t *testing.T) {
	st := loggedInStore(t)
	lib := openLibrary(t)
	seedTrackCache(t, lib)

	fail := &fakeClient{err: apierr.Authentication(20017)}
	if _, err := NewLibrary(st, lib, fail).PlaylistTracks(context.Background(), 2); err == nil {
		t.Fatal("认证错误应原样返回")
	} else if e, ok := err.(*apierr.ApiError); !ok || e.Kind != apierr.KindAuthentication {
		t.Fatalf("应为 authentication，实际 %v", err)
	}
}

// 歌单列表：网络失败 + 有缓存 → 返回缓存歌单并打回退日志。
func TestLibraryPlaylistsFallsBackToCacheOnTransportError(t *testing.T) {
	st := loggedInStore(t)
	lib := openLibrary(t)
	ok := &fakeClient{responses: [][]byte{[]byte(playlistsJSON)}}
	if _, err := NewLibrary(st, lib, ok).Playlists(context.Background()); err != nil {
		t.Fatal(err)
	}

	logs := captureLog(t)
	fail := &fakeClient{err: apierr.New(apierr.KindHTTP, "音乐服务 HTTP 请求失败")}
	items, err := NewLibrary(st, lib, fail).Playlists(context.Background())
	if err != nil {
		t.Fatalf("网络失败应回退缓存，实际 err=%v", err)
	}
	if len(items) != 2 {
		t.Fatalf("回退歌单数=%d, want 2", len(items))
	}
	byID := map[uint64]bool{}
	titles := map[string]bool{}
	for _, it := range items {
		if it.CloudListID == nil {
			t.Fatalf("回退歌单缺少 CloudListID: %+v", it)
		}
		byID[*it.CloudListID] = true
		titles[it.Title] = true
	}
	if !byID[2] || !byID[11] || !titles["自建"] || !titles["收藏"] {
		t.Fatalf("回退歌单内容不符: %+v", items)
	}
	if !strings.Contains(logs.String(), "回退到离线缓存") {
		t.Fatalf("缺少「来自缓存」日志: %q", logs.String())
	}
}

// 歌单列表：网络失败 + 缓存为空 → 原错误不变。
func TestLibraryPlaylistsTransportErrorWithoutCacheKeepsError(t *testing.T) {
	st := loggedInStore(t)
	lib := openLibrary(t)
	fail := &fakeClient{err: apierr.TransportTimeout()}
	items, err := NewLibrary(st, lib, fail).Playlists(context.Background())
	if err == nil {
		t.Fatal("缓存为空时应返回原错误")
	}
	if e, ok := err.(*apierr.ApiError); !ok || e.Kind != apierr.KindTransport {
		t.Fatalf("应原样返回 transport 错误，实际 %v", err)
	}
	if items != nil {
		t.Fatalf("缓存为空不应伪造歌单: %+v", items)
	}
}

// 歌单列表：认证错误 + 有缓存 → 不走缓存。
func TestLibraryPlaylistsAuthenticationErrorDoesNotUseCache(t *testing.T) {
	st := loggedInStore(t)
	lib := openLibrary(t)
	seedPlaylistCache(t, lib)

	fail := &fakeClient{err: apierr.Authentication(20017)}
	if _, err := NewLibrary(st, lib, fail).Playlists(context.Background()); err == nil {
		t.Fatal("认证错误应原样返回")
	} else if e, ok := err.(*apierr.ApiError); !ok || e.Kind != apierr.KindAuthentication {
		t.Fatalf("应为 authentication，实际 %v", err)
	}
}

// cacheableNetworkError 的边界：可回退 vs 不可回退的分类。
func TestCacheableNetworkErrorClassification(t *testing.T) {
	cacheable := []string{
		apierr.KindTransport, apierr.KindHTTP, apierr.KindDecode,
		apierr.KindProvider, apierr.KindLimit, apierr.KindResourceLimit,
		apierr.KindInternal, apierr.KindNumericOverflow, apierr.KindClock,
	}
	for _, kind := range cacheable {
		if !cacheableNetworkError(apierr.New(kind, "x")) {
			t.Errorf("kind=%s 应可回退缓存", kind)
		}
	}
	notCacheable := []string{
		apierr.KindAuthentication, apierr.KindBusiness, apierr.KindInput,
		apierr.KindChallenge, apierr.KindCancelled, apierr.KindUnsupported,
		apierr.KindDeviceRegistrationDecrypt, apierr.KindDeviceRegistrationUnassigned,
	}
	for _, kind := range notCacheable {
		if cacheableNetworkError(apierr.New(kind, "x")) {
			t.Errorf("kind=%s 不应回退缓存", kind)
		}
	}
	if cacheableNetworkError(nil) {
		t.Error("nil 不应可回退")
	}
}
