package services

import (
	"context"
	"errors"
	"strings"
	"testing"

	"probe/api/playlist_del"
	"probe/api/playlist_tracks_sort"
	"probe/api/playlist_update"
	"probe/apierr"
	"probe/apiutil"
	"probe/domain"
)

// fakeWriteClient 记录明文/加密两条通道的 Endpoint，按预设序列返回。
// 加密端点（del/update/sort）的成功路径在服务层用执行缝替身验证；
// 这里主要给明文端点（add/tracks_add/tracks_del/tracks）与错误透传用。
type fakeWriteClient struct {
	responses      [][]byte
	endpoints      []apiutil.Endpoint
	err            error
	cloudResponses [][]byte
	cloudEndpoints []apiutil.Endpoint
	cloudErr       error
	cloudCalls     int
}

func (f *fakeWriteClient) RequestEndpoint(_ context.Context, _ apiutil.Identity, ep apiutil.Endpoint) ([]byte, error) {
	f.endpoints = append(f.endpoints, ep)
	if f.err != nil {
		return nil, f.err
	}
	i := len(f.endpoints) - 1
	if i >= len(f.responses) {
		return nil, errors.New("unexpected extra call")
	}
	return f.responses[i], nil
}

func (f *fakeWriteClient) RequestCloud(_ context.Context, _ apiutil.Identity, ep apiutil.Endpoint) ([]byte, error) {
	f.cloudCalls++
	f.cloudEndpoints = append(f.cloudEndpoints, ep)
	if f.cloudErr != nil {
		return nil, f.cloudErr
	}
	i := f.cloudCalls - 1
	if i >= len(f.cloudResponses) {
		return nil, errors.New("unexpected extra cloud call")
	}
	return f.cloudResponses[i], nil
}

const (
	createPlaylistJSON      = `{"status":1,"error_code":0,"data":{"userid":900001,"pre_total_ver":1,"total_ver":2,"list_count":3,"info":{"listid":123,"status":1,"code":0}}}`
	addTracksJSON           = `{"status":1,"error_code":0,"data":{"userid":900001,"listid":123,"status":1,"pre_list_ver":1,"list_ver":2,"count":1,"info":[{"fileid":9001,"mixsongid":222,"code":0}],"del_fileids":[]}}`
	removeTracksJSON        = `{"status":1,"error_code":0,"data":{"userid":900001,"listid":123,"status":1,"pre_list_ver":2,"list_ver":3,"count":0}}`
	playlistWriteTracksJSON = `{"status":1,"error_code":0,"data":{"info":[
		{"mixsongid":"111","hash":"a1b2c3d4e5f60718293a4b5c6d7e8f90","name":"歌手 - 第一首.mp3","timelen":1000,
		 "album_id":"222","albuminfo":{"id":222,"name":"专辑"},"singerinfo":[{"id":1,"name":"歌手"}],
		 "cover":"http://img/{size}/c.jpg","fileid":9001,"sort":0},
		{"mixsongid":"333","hash":"fedcba9876543210fedcba9876543210","name":"第二首","timelen":2000,
		 "album_id":"222","singerinfo":[],"fileid":9002,"sort":1}
	],"count":"2","page":1,"pagesize":300,"userid":900001,"listid":123,"list_ver":979}}`
)

func assertInputError(t *testing.T, err error) {
	t.Helper()
	if err == nil {
		t.Fatal("期望参数校验失败，实际 nil")
	}
	if e, ok := err.(*apierr.ApiError); !ok || e.Kind != apierr.KindInput {
		t.Fatalf("期望 input 错误，实际 %v", err)
	}
}

func assertNoSensitiveText(t *testing.T, err error) {
	t.Helper()
	if err == nil {
		return
	}
	msg := err.Error()
	for _, bad := range []string{"token", "TOK", "http://", "https://", "key=", "signature"} {
		if strings.Contains(msg, bad) {
			t.Fatalf("错误文本泄露敏感内容 %q：%q", bad, msg)
		}
	}
}

func TestPlaylistWriteReady(t *testing.T) {
	if _, err := NewPlaylistWrite(nil, &fakeWriteClient{}).Create(context.Background(), "标题", false); err == nil {
		t.Fatal("缺存储应报错")
	}
	st := loggedInStore(t)
	if _, err := NewPlaylistWrite(st, nil).Create(context.Background(), "标题", false); err == nil {
		t.Fatal("缺客户端应报错")
	}
	// 所有方法在缺依赖时都应报错，而不是 panic/发请求。
	s := NewPlaylistWrite(st, nil)
	if _, err := s.Rename(context.Background(), 1, "x", 0, 0, playlist_update.KindOwned); err == nil {
		t.Fatal("Rename 缺客户端应报错")
	}
	if _, err := s.Delete(context.Background(), 1); err == nil {
		t.Fatal("Delete 缺客户端应报错")
	}
	if _, err := s.AddTracks(context.Background(), 1, nil); err == nil {
		t.Fatal("AddTracks 缺客户端应报错")
	}
	if _, err := s.RemoveTracks(context.Background(), 1, nil); err == nil {
		t.Fatal("RemoveTracks 缺客户端应报错")
	}
	if _, err := s.SortTracks(context.Background(), 1, 0, nil); err == nil {
		t.Fatal("SortTracks 缺客户端应报错")
	}
	if _, err := s.Tracks(context.Background(), 1); err == nil {
		t.Fatal("Tracks 缺客户端应报错")
	}
}

func TestCreatePlaylist(t *testing.T) {
	st := loggedInStore(t)
	c := &fakeWriteClient{responses: [][]byte{[]byte(createPlaylistJSON)}}
	s := NewPlaylistWrite(st, c)

	change, err := s.Create(context.Background(), "我的新歌单", true)
	if err != nil {
		t.Fatal(err)
	}
	if change.CloudListID == nil || *change.CloudListID != 123 {
		t.Fatalf("新建歌单 ID 不符: %+v", change.CloudListID)
	}
	ep := c.endpoints[0]
	if ep.Path != "/cloudlist.service/v5/add_list" || ep.Method != "POST" {
		t.Fatalf("新建端点不符: %+v", ep)
	}
}

func TestCreatePlaylistEmptyTitleRejected(t *testing.T) {
	st := loggedInStore(t)
	c := &fakeWriteClient{}
	s := NewPlaylistWrite(st, c)

	_, err := s.Create(context.Background(), "   ", false)
	assertInputError(t, err)
	if len(c.endpoints) != 0 {
		t.Fatalf("空标题不应发请求，实际 %d 次", len(c.endpoints))
	}
}

func TestCreatePlaylistTransportError(t *testing.T) {
	st := loggedInStore(t)
	c := &fakeWriteClient{err: errors.New("boom")}
	s := NewPlaylistWrite(st, c)

	_, err := s.Create(context.Background(), "标题", false)
	if e, ok := err.(*apierr.ApiError); !ok || e.Kind != apierr.KindTransport {
		t.Fatalf("期望 transport 错误，实际 %v", err)
	}
	assertNoSensitiveText(t, err)
}

func TestRenamePlaylistMapsQuery(t *testing.T) {
	st := loggedInStore(t)
	c := &fakeWriteClient{}
	s := NewPlaylistWrite(st, c)
	var got playlist_update.Query
	s.updateFn = func(_ context.Context, _ playlist_update.Client, _ apiutil.Identity, q playlist_update.Query) (*domain.LibraryPlaylistChange, error) {
		got = q
		return &domain.LibraryPlaylistChange{}, nil
	}

	if _, err := s.Rename(context.Background(), 77, "新标题", 12, -3, playlist_update.KindOwned); err != nil {
		t.Fatal(err)
	}
	if got.CloudListID != 77 || got.TotalRevision != 12 || got.SortIndex != -3 || got.Kind != playlist_update.KindOwned {
		t.Fatalf("Rename Query 映射不符: %+v", got)
	}
	if got.Title == nil || *got.Title != "新标题" {
		t.Fatalf("Rename 标题映射不符: %v", got.Title)
	}
	if got.Description != "" || got.Tags != "" || got.CoverReference != nil {
		t.Fatalf("Rename 不应带 description/tags/cover: %+v", got)
	}
}

func TestRenamePlaylistValidation(t *testing.T) {
	st := loggedInStore(t)
	c := &fakeWriteClient{}
	s := NewPlaylistWrite(st, c) // 用真 updateFn，校验发生在加密前

	_, err := s.Rename(context.Background(), 0, "标题", 1, 0, playlist_update.KindOwned)
	assertInputError(t, err)

	_, err = s.Rename(context.Background(), 77, "  ", 1, 0, playlist_update.KindOwned)
	assertInputError(t, err)

	if c.cloudCalls != 0 {
		t.Fatalf("参数校验失败不应发加密请求，实际 %d 次", c.cloudCalls)
	}
}

func TestDeletePlaylistMapsQuery(t *testing.T) {
	st := loggedInStore(t)
	c := &fakeWriteClient{}
	s := NewPlaylistWrite(st, c)
	var got uint64
	s.deleteFn = func(_ context.Context, _ playlist_del.Client, _ apiutil.Identity, q playlist_del.Query) (*domain.LibraryPlaylistChange, error) {
		got = q.CloudListID
		return &domain.LibraryPlaylistChange{}, nil
	}

	if _, err := s.Delete(context.Background(), 456); err != nil {
		t.Fatal(err)
	}
	if got != 456 {
		t.Fatalf("Delete Query 不符: %d", got)
	}
}

func TestDeletePlaylistValidation(t *testing.T) {
	st := loggedInStore(t)
	c := &fakeWriteClient{}
	s := NewPlaylistWrite(st, c)

	_, err := s.Delete(context.Background(), 0)
	assertInputError(t, err)
	if len(c.endpoints) != 0 {
		t.Fatalf("ID=0 不应发请求，实际 %d 次", len(c.endpoints))
	}
}

func TestDeletePlaylistTransportError(t *testing.T) {
	st := loggedInStore(t)
	c := &fakeWriteClient{err: errors.New("boom")}
	s := NewPlaylistWrite(st, c)

	_, err := s.Delete(context.Background(), 456)
	if e, ok := err.(*apierr.ApiError); !ok || e.Kind != apierr.KindTransport {
		t.Fatalf("期望 transport 错误，实际 %v", err)
	}
	assertNoSensitiveText(t, err)
}

func TestAddTracks(t *testing.T) {
	st := loggedInStore(t)
	c := &fakeWriteClient{responses: [][]byte{[]byte(addTracksJSON)}}
	s := NewPlaylistWrite(st, c)

	change, err := s.AddTracks(context.Background(), 123, []AddTrack{
		{Title: "第一首", Hash: "a1b2c3d4e5f60718293a4b5c6d7e8f90", AlbumID: 2, SongID: 3},
	})
	if err != nil {
		t.Fatal(err)
	}
	if change.Outcomes == nil || len(*change.Outcomes) != 1 {
		t.Fatalf("加歌结果不符: %+v", change)
	}
	if ep := c.endpoints[0]; ep.Path != "/cloudlist.service/v6/add_song" {
		t.Fatalf("加歌端点不符: %+v", ep)
	}
}

func TestAddTracksValidation(t *testing.T) {
	st := loggedInStore(t)
	c := &fakeWriteClient{}
	s := NewPlaylistWrite(st, c)

	_, err := s.AddTracks(context.Background(), 123, nil)
	assertInputError(t, err)
	_, err = s.AddTracks(context.Background(), 123, []AddTrack{{Title: "x", Hash: "bad"}})
	assertInputError(t, err)
	if len(c.endpoints) != 0 {
		t.Fatalf("参数校验失败不应发请求，实际 %d 次", len(c.endpoints))
	}
}

func TestRemoveTracks(t *testing.T) {
	st := loggedInStore(t)
	c := &fakeWriteClient{responses: [][]byte{[]byte(removeTracksJSON)}}
	s := NewPlaylistWrite(st, c)

	change, err := s.RemoveTracks(context.Background(), 123, []uint64{9001, 9002})
	if err != nil {
		t.Fatal(err)
	}
	if change.Revision == nil || *change.Revision != 3 {
		t.Fatalf("删歌结果不符: %+v", change)
	}
	if ep := c.endpoints[0]; ep.Path != "/v4/delete_songs" {
		t.Fatalf("删歌端点不符: %+v", ep)
	}
}

func TestRemoveTracksValidation(t *testing.T) {
	st := loggedInStore(t)
	c := &fakeWriteClient{}
	s := NewPlaylistWrite(st, c)

	_, err := s.RemoveTracks(context.Background(), 123, nil)
	assertInputError(t, err)
	_, err = s.RemoveTracks(context.Background(), 123, []uint64{5, 5})
	assertInputError(t, err)
	_, err = s.RemoveTracks(context.Background(), 123, []uint64{0})
	assertInputError(t, err)
	if len(c.endpoints) != 0 {
		t.Fatalf("参数校验失败不应发请求，实际 %d 次", len(c.endpoints))
	}
}

func TestSortTracksMapsPositions(t *testing.T) {
	st := loggedInStore(t)
	c := &fakeWriteClient{}
	s := NewPlaylistWrite(st, c)
	var got playlist_tracks_sort.Query
	s.sortFn = func(_ context.Context, _ playlist_tracks_sort.Client, _ apiutil.Identity, q playlist_tracks_sort.Query) (*domain.CloudTrackChange, error) {
		got = q
		return &domain.CloudTrackChange{}, nil
	}

	if _, err := s.SortTracks(context.Background(), 77, 12, []uint64{111, 222, 333}); err != nil {
		t.Fatal(err)
	}
	if got.CloudListID != 77 || got.Revision != 12 || len(got.Positions) != 3 {
		t.Fatalf("SortTracks Query 不符: %+v", got)
	}
	if got.Positions[0].FileID != 111 || got.Positions[0].Position != 0 ||
		got.Positions[2].FileID != 333 || got.Positions[2].Position != 2 {
		t.Fatalf("排序位置映射不符: %+v", got.Positions)
	}
}

func TestSortTracksValidation(t *testing.T) {
	st := loggedInStore(t)
	c := &fakeWriteClient{}
	s := NewPlaylistWrite(st, c) // 真 sortFn：空列表在加密前被拒

	_, err := s.SortTracks(context.Background(), 77, 12, nil)
	assertInputError(t, err)
	_, err = s.SortTracks(context.Background(), 0, 12, []uint64{1})
	assertInputError(t, err)
	if c.cloudCalls != 0 {
		t.Fatalf("参数校验失败不应发加密请求，实际 %d 次", c.cloudCalls)
	}
}

func TestSortTracksTransportError(t *testing.T) {
	st := loggedInStore(t)
	c := &fakeWriteClient{cloudErr: errors.New("boom")}
	s := NewPlaylistWrite(st, c) // 真 sortFn：加密阶段拿到传输错误

	_, err := s.SortTracks(context.Background(), 77, 12, []uint64{111})
	if e, ok := err.(*apierr.ApiError); !ok || e.Kind != apierr.KindTransport {
		t.Fatalf("期望 transport 错误，实际 %v", err)
	}
	assertNoSensitiveText(t, err)
}

func TestTracksReadsFileIDsAndRevision(t *testing.T) {
	st := loggedInStore(t)
	c := &fakeWriteClient{responses: [][]byte{[]byte(playlistWriteTracksJSON)}}
	s := NewPlaylistWrite(st, c)

	snap, err := s.Tracks(context.Background(), 123)
	if err != nil {
		t.Fatal(err)
	}
	if len(snap.Tracks) != 2 || snap.Revision != 979 {
		t.Fatalf("曲目快照不符: %+v", snap)
	}
	if snap.Tracks[0].FileID != 9001 || snap.Tracks[1].FileID != 9002 {
		t.Fatalf("file_id 不符: %+v", snap.Tracks)
	}
	if snap.Tracks[0].Song.ID != "111" || snap.Tracks[0].Song.Title != "第一首" {
		t.Fatalf("曲目映射不符: %+v", snap.Tracks[0].Song)
	}
}

func TestTracksValidationAndErrors(t *testing.T) {
	st := loggedInStore(t)
	c := &fakeWriteClient{}
	s := NewPlaylistWrite(st, c)

	if _, err := s.Tracks(context.Background(), 0); err == nil {
		t.Fatal("cloudListID=0 应报错")
	}
	if len(c.endpoints) != 0 {
		t.Fatalf("ID=0 不应发请求，实际 %d 次", len(c.endpoints))
	}

	bad := &fakeWriteClient{responses: [][]byte{[]byte(`{"status":0,"error_code":31000,"data":{}}`)}}
	if _, err := NewPlaylistWrite(st, bad).Tracks(context.Background(), 123); err == nil {
		t.Fatal("业务失败应报错")
	}
}
