package album_dycover

import (
	"context"
	"strings"
	"testing"

	"probe/api"
	"probe/apiutil"
)

func TestConvertValid(t *testing.T) {
	raw := []byte(`{"status":1,"error_code":0,"data":[{"base":{"album_id":42},"dycover":{"h264_url":"https://cdn.example/a.mp4","h264_backup_url":["https://cdn.example/a.mp4","https://cdn.example/b.mp4","ftp://bad"]}}]}`)
	got, err := Convert(raw, 7)
	if err != nil {
		t.Fatal(err)
	}
	if got == nil {
		t.Fatal("应有动态封面")
	}
	if got.AlbumID != "42" {
		t.Fatalf("album_id=%s want 42（base 优先）", got.AlbumID)
	}
	if len(got.URLs) != 2 || got.URLs[0] != "https://cdn.example/a.mp4" || got.URLs[1] != "https://cdn.example/b.mp4" {
		t.Fatalf("URL 去重/过滤不对: %v", got.URLs)
	}
}

func TestConvertNoDycover(t *testing.T) {
	raw := []byte(`{"status":1,"error_code":0,"data":[{"base":{"album_id":42}}]}`)
	got, err := Convert(raw, 7)
	if err != nil || got != nil {
		t.Fatalf("无 dycover 应返回 nil,nil；得 %v,%v", got, err)
	}
}

func TestConvertNoData(t *testing.T) {
	got, err := Convert([]byte(`{"status":1,"error_code":0,"data":[]}`), 7)
	if err != nil || got != nil {
		t.Fatalf("空 data 应返回 nil,nil；得 %v,%v", got, err)
	}
}

func TestConvertBusinessStatus(t *testing.T) {
	_, err := Convert([]byte(`{"status":0,"error_code":35002,"data":[]}`), 7)
	if err == nil {
		t.Fatal("status!=1 应报错")
	}
}

func TestConvertFallsBackToQueryAlbum(t *testing.T) {
	raw := []byte(`{"status":1,"error_code":0,"data":[{"dycover":{"h264_url":"https://cdn.example/a.mp4"}}]}`)
	got, err := Convert(raw, 99)
	if err != nil || got == nil {
		t.Fatalf("应成功：%v %v", got, err)
	}
	if got.AlbumID != "99" {
		t.Fatalf("无 base.album_id 时应回退入参 99，得 %s", got.AlbumID)
	}
}

type fakeArtwork struct {
	gotParams map[string]string
	raw       []byte
}

func (f *fakeArtwork) AlbumArtwork(_ context.Context, params map[string]string) ([]byte, error) {
	f.gotParams = params
	return f.raw, nil
}

func TestExecuteBuildsParams(t *testing.T) {
	f := &fakeArtwork{raw: []byte(`{"status":1,"error_code":0,"data":[{"dycover":{"h264_url":"https://cdn.example/a.mp4"}}]}`)}
	got, err := Execute(context.Background(), f, Query{AlbumAudioID: 123, AlbumID: 45})
	if err != nil || got == nil {
		t.Fatalf("Execute: %v %v", got, err)
	}
	if f.gotParams["appid"] != "1005" || f.gotParams["clientver"] != "20489" || f.gotParams["isCdn"] != "1" || f.gotParams["query"] != "audioPlay" {
		t.Fatalf("固定参数不对: %v", f.gotParams)
	}
	if !strings.Contains(f.gotParams["data"], `"album_audio_id":123`) || !strings.Contains(f.gotParams["data"], `"album_id":45`) {
		t.Fatalf("data 参数不对: %s", f.gotParams["data"])
	}
}

func TestExecuteMissingInput(t *testing.T) {
	if _, err := Execute(context.Background(), &fakeArtwork{}, Query{}); err == nil {
		t.Fatal("缺 album_audio_id 与 album_id 应报错")
	}
}

func TestConvertDecodeError(t *testing.T) {
	if _, err := Convert([]byte("not json"), 1); err == nil {
		t.Fatal("坏 JSON 应报 decode 错误")
	}
}

type errArtwork struct{}

func (errArtwork) AlbumArtwork(context.Context, map[string]string) ([]byte, error) {
	return nil, context.DeadlineExceeded
}

func TestExecuteTransportError(t *testing.T) {
	if _, err := Execute(context.Background(), errArtwork{}, Query{AlbumID: 1}); err == nil {
		t.Fatal("artwork 传输错误应透传")
	}
}

func TestVideoURLsFiltered(t *testing.T) {
	// 非 http(s) / 无 host / 带凭据 一律丢弃。
	v := &wireVideo{
		H264URL:       strptr("ftp://x/y.mp4"),
		H264BackupURL: []string{"https://user:pw@h/x.mp4", "notaurl", "https://ok/x.mp4"},
	}
	got := videoURLs(v)
	if len(got) != 1 || got[0] != "https://ok/x.mp4" {
		t.Fatalf("应只保留合法 URL，得 %v", got)
	}
}

func strptr(s string) *string { return &s }

// 注册 Handler 联调：fakeClient 同时满足 api.Client 与 ArtworkClient。
type handlerClient struct{ fakeArtwork }

func (handlerClient) RequestEndpoint(context.Context, apiutil.Identity, apiutil.Endpoint) ([]byte, error) {
	return nil, nil
}

func TestRegisteredHandler(t *testing.T) {
	entry, ok := api.Lookup(api.OpAlbumDycover)
	if !ok {
		t.Fatal("album_dycover 未注册")
	}
	q := entry.NewQuery().(*Query)
	q.AlbumAudioID = 5
	raw := []byte(`{"status":1,"error_code":0,"data":[{"dycover":{"h264_url":"https://cdn.example/a.mp4"}}]}`)
	cl := handlerClient{fakeArtwork: fakeArtwork{raw: raw}}
	got, err := entry.Handler(context.Background(), &cl, apiutil.Identity{MID: "m", DFID: "d"}, q)
	if err != nil {
		t.Fatalf("Handler: %v", err)
	}
	if cover, ok := got.(*DynamicCover); !ok || cover == nil || len(cover.URLs) != 1 {
		t.Fatalf("Handler 返回不符: %#v", got)
	}
	// 查询类型不对时固定报错。
	if _, err := entry.Handler(context.Background(), &cl, apiutil.Identity{}, "wrong"); err == nil {
		t.Fatal("查询类型不匹配应报错")
	}
}
