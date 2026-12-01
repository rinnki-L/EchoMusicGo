package services

import (
	"context"
	"errors"
	"strings"
	"testing"

	"probe/apiutil"
	"probe/domain"
)

// fakeClient 记录每次请求的 Endpoint，按预设响应序列返回（playback 三段链用）。
type fakeClient struct {
	responses [][]byte
	endpoints []apiutil.Endpoint
	err       error
}

func (f *fakeClient) RequestEndpoint(_ context.Context, _ apiutil.Identity, ep apiutil.Endpoint) ([]byte, error) {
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

func TestAnonymousIdentity(t *testing.T) {
	id := AnonymousIdentity()
	if len(id.MID) != 32 || !isHex(id.MID) {
		t.Fatalf("匿名身份 MID 必须是 32 位 hex，实际 %q", id.MID)
	}
	if id.DFID == "" || id.DFID == "-" {
		t.Fatalf("匿名身份 DFID 必须非空且非哨兵 '-'，实际 %q", id.DFID)
	}
	if id.UserID != 0 || id.Token != "" || id.T1 != "" {
		t.Fatal("匿名身份必须为未登录态")
	}
}

func isHex(s string) bool {
	for _, c := range s {
		if !((c >= '0' && c <= '9') || (c >= 'a' && c <= 'f') || (c >= 'A' && c <= 'F')) {
			return false
		}
	}
	return true
}

func TestSearchFunc(t *testing.T) {
	// mock 上游原始响应（信封+wire 字段），search.Execute 内部 Convert 成 tagged 结构。
	raw := []byte(`{"status":1,"error_code":0,"data":{"page":1,"pagesize":30,"total":1,"lists":[{"MixSongID":"123","FileHash":"abc","SongName":"测试歌曲","AlbumID":"456","Singers":[{"id":1,"name":"歌手"}],"Duration":100}]}}`)
	c := &fakeClient{responses: [][]byte{raw}}
	songs, err := SearchFunc(c, AnonymousIdentity())(context.Background(), "测试")
	if err != nil {
		t.Fatalf("SearchFunc 失败: %v", err)
	}
	if len(songs) != 1 || songs[0].Title != "测试歌曲" || songs[0].ID != "123" {
		t.Fatalf("搜索结果不符: %+v", songs)
	}
	// 断言请求装配：搜索歌曲路径、分页参数、userid=0。
	if len(c.endpoints) != 1 {
		t.Fatalf("应只发一次请求，实际 %d", len(c.endpoints))
	}
	ep := c.endpoints[0]
	if ep.Path != "/v2/search/song" {
		t.Errorf("搜索路径不符: %q", ep.Path)
	}
	if ep.Params["pagesize"] != "30" || ep.Params["page"] != "1" {
		t.Errorf("分页参数不符: %v", ep.Params)
	}
	if ep.Params["userid"] != "0" {
		t.Errorf("匿名 userid 应为 \"0\": %v", ep.Params)
	}
}

func TestSearchFunc_EmptyResult(t *testing.T) {
	raw := []byte(`{"status":1,"error_code":0,"data":{"page":1,"pagesize":30,"total":0,"lists":[]}}`)
	c := &fakeClient{responses: [][]byte{raw}}
	songs, err := SearchFunc(c, AnonymousIdentity())(context.Background(), "不存在")
	if err != nil {
		t.Fatalf("空结果不应报错: %v", err)
	}
	if len(songs) != 0 {
		t.Fatalf("应为空结果，实际 %d 条", len(songs))
	}
}

func TestSearchFunc_TransportError(t *testing.T) {
	c := &fakeClient{err: errors.New("网络错误")}
	_, err := SearchFunc(c, AnonymousIdentity())(context.Background(), "测试")
	if err == nil {
		t.Fatal("传输错误应透传")
	}
}

func TestResolveFunc_InvalidInput(t *testing.T) {
	c := &fakeClient{}
	cases := []domain.SearchSong{
		{ID: "not-a-number", Hash: strings.Repeat("a", 32), AlbumID: "1"},
		{ID: "1", Hash: "tooshort", AlbumID: "1"},
		{ID: "1", Hash: strings.Repeat("a", 32), AlbumID: "not-a-number"},
	}
	for _, s := range cases {
		_, err := ResolveFunc(c, AnonymousIdentity())(context.Background(), s)
		if err == nil {
			t.Fatalf("无效输入应报错: %+v", s)
		}
	}
	if len(c.endpoints) != 0 {
		t.Fatalf("入参校验失败不应发请求，实际发了 %d 次", len(c.endpoints))
	}
}

func TestResolveFunc_FullChain(t *testing.T) {
	const hash = "abcdef0123456789abcdef0123456789"
	// 三段响应：user_verify → song_auth → tracker
	c := &fakeClient{responses: [][]byte{
		[]byte(`{"status":1,"error_code":0,"data":{"auth":"user-auth-token","valid":1}}`),
		[]byte(`{"status":1,"error_code":0,"data":{"auth":"song-auth-token","open_time":100}}`),
		[]byte(`{"status":1,"error_code":0,"data":{"hash":"` + hash + `","url":["https://example.com/a.mp3"],"backupUrl":["https://example.com/b.mp3"],"timeLength":100,"extName":"mp3"}}`),
	}}
	s := domain.SearchSong{ID: "111", Hash: hash, AlbumID: "222"}
	src, err := ResolveFunc(c, AnonymousIdentity())(context.Background(), s)
	if err != nil {
		t.Fatalf("ResolveFunc 失败: %v", err)
	}
	if src.URL != "https://example.com/a.mp3" {
		t.Fatalf("主 URL 不符: %q", src.URL)
	}
	if len(src.Backup) != 1 || src.Backup[0] != "https://example.com/b.mp3" {
		t.Fatalf("备用 URL 不符: %v", src.Backup)
	}
	// 断言三段请求的装配：字段映射正确（SongID←MixSongID、AlbumID、Hash）。
	if len(c.endpoints) != 3 {
		t.Fatalf("应发三次请求（取址链），实际 %d", len(c.endpoints))
	}
	if ep := c.endpoints[0]; ep.Path != "/v1/user_verify" || ep.Params["module_id"] != "51" {
		t.Errorf("第 1 段请求不符: path=%q params=%v", ep.Path, ep.Params)
	}
	if ep := c.endpoints[1]; ep.Path != "/v1/authorization" || ep.Params["album_audio_id"] != "111" ||
		ep.Params["hash"] != hash || ep.Params["authorization"] != "user-auth-token" {
		t.Errorf("第 2 段请求字段映射不符: %v", ep.Params)
	}
	if ep := c.endpoints[2]; ep.Path != "/tracker/v5/url" {
		t.Errorf("第 3 段请求路径不符: %q", ep.Path)
	}
	// 错误文本不得泄露凭证（02 模板 §5）。
	if err != nil && strings.Contains(err.Error(), "user-auth-token") {
		t.Error("错误文本泄露了授权 token")
	}
}

func TestResolveFunc_EmptyURLs(t *testing.T) {
	const hash = "abcdef0123456789abcdef0123456789"
	c := &fakeClient{responses: [][]byte{
		[]byte(`{"status":1,"error_code":0,"data":{"auth":"user-auth-token","valid":1}}`),
		[]byte(`{"status":1,"error_code":0,"data":{"auth":"song-auth-token","open_time":100}}`),
		[]byte(`{"status":1,"error_code":0,"data":{"hash":"` + hash + `","url":[],"backupUrl":[]}}`),
	}}
	s := domain.SearchSong{ID: "111", Hash: hash, AlbumID: "222"}
	_, err := ResolveFunc(c, AnonymousIdentity())(context.Background(), s)
	if err == nil || !strings.Contains(err.Error(), "没有可用 URL") {
		t.Fatalf("空 URL 应报错，实际: %v", err)
	}
}

func TestSearchPageFunc_FirstPageHasMore(t *testing.T) {
	// total=3、page=1、size=2 → 还有更多。
	raw := []byte(`{"status":1,"error_code":0,"data":{"page":1,"pagesize":2,"total":3,"lists":[{"MixSongID":"1","FileHash":"a","SongName":"甲","Singers":[{"id":1,"name":"歌手"}]},{"MixSongID":"2","FileHash":"b","SongName":"乙","Singers":[{"id":2,"name":"歌手"}]}]}}`)
	c := &fakeClient{responses: [][]byte{raw}}
	songs, hasMore, err := SearchPageFunc(c, AnonymousIdentity())(context.Background(), "测试", 1, 2)
	if err != nil {
		t.Fatalf("SearchPageFunc 失败: %v", err)
	}
	if len(songs) != 2 || !hasMore {
		t.Fatalf("songs=%d hasMore=%v，期望 2/true", len(songs), hasMore)
	}
	ep := c.endpoints[0]
	if ep.Params["page"] != "1" || ep.Params["pagesize"] != "2" {
		t.Errorf("分页参数不符: %v", ep.Params)
	}
}

func TestSearchPageFunc_LastPageNoMore(t *testing.T) {
	// total=3、page=2、size=2 → 已到末页。
	raw := []byte(`{"status":1,"error_code":0,"data":{"page":2,"pagesize":2,"total":3,"lists":[{"MixSongID":"3","FileHash":"c","SongName":"丙","Singers":[{"id":3,"name":"歌手"}]}]}}`)
	c := &fakeClient{responses: [][]byte{raw}}
	songs, hasMore, err := SearchPageFunc(c, AnonymousIdentity())(context.Background(), "测试", 2, 2)
	if err != nil {
		t.Fatalf("SearchPageFunc 失败: %v", err)
	}
	if len(songs) != 1 || hasMore {
		t.Fatalf("songs=%d hasMore=%v，期望 1/false", len(songs), hasMore)
	}
}
