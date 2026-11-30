package album_dycover

import (
	"context"
	"encoding/json"
	"strconv"
	"strings"
	"testing"

	"probe/apiutil"
)

type fakeClient struct {
	raw       []byte
	endpoints []apiutil.Endpoint
	modes     []apiutil.RequestMode
}

func (f *fakeClient) RequestEndpointMode(_ context.Context, _ apiutil.Identity, ep apiutil.Endpoint, mode apiutil.RequestMode) ([]byte, error) {
	f.endpoints = append(f.endpoints, ep)
	f.modes = append(f.modes, mode)
	return f.raw, nil
}

func TestExecuteAssemblesAlbumCoverRequest(t *testing.T) {
	c := &fakeClient{raw: []byte(`{"status":1,"error_code":0,"data":[{"dycover":{"h264_url":"https://a.example/x"}}]}`)}
	got, err := Execute(context.Background(), c, apiutil.Identity{}, Query{AlbumAudioID: 123})
	if err != nil {
		t.Fatal(err)
	}
	if got == nil || got.AlbumID != "0" || len(got.URLs) != 1 {
		t.Fatalf("convert=%+v", got)
	}
	if len(c.endpoints) != 1 {
		t.Fatalf("请求次数=%d", len(c.endpoints))
	}
	if c.modes[0] != apiutil.ModeDiscovery {
		t.Fatalf("mode=%+v，期望 ModeDiscovery", c.modes[0])
	}
	ep := c.endpoints[0]
	if ep.Origin != apiutil.OriginAlbumCover || ep.Path != "/v2/album/audio" || ep.Method != "GET" {
		t.Fatalf("endpoint=%+v", ep)
	}
	if ep.Params["appid"] != "1005" || ep.Params["clientver"] != "20489" ||
		ep.Params["isCdn"] != "1" || ep.Params["query"] != "audioPlay" {
		t.Fatalf("params=%v", ep.Params)
	}
	if ep.Params["data"] != `[{"album_audio_id":123}]` {
		t.Fatalf("data=%q", ep.Params["data"])
	}
	// 签名必须在加入 signature 之前按上游 album_cover 规则计算。
	signature := ep.Params["signature"]
	if signature == "" {
		t.Fatal("缺 signature")
	}
	unsigned := map[string]string{}
	for k, v := range ep.Params {
		if k != "signature" {
			unsigned[k] = v
		}
	}
	if want := apiutil.AlbumCoverSignature(unsigned); signature != want {
		t.Fatalf("signature=%s，期望 %s", signature, want)
	}
	if ep.Headers["dfid"] != "-" || ep.Headers["mid"] != "undefined" {
		t.Fatalf("headers=%v", ep.Headers)
	}
	if _, err := strconv.ParseInt(ep.Headers["clienttime"], 10, 64); err != nil {
		t.Fatalf("clienttime 不是 unix 秒: %q", ep.Headers["clienttime"])
	}
}

func TestExecuteIncludesAlbumIDAscendingOrder(t *testing.T) {
	c := &fakeClient{raw: []byte(`{"status":1,"error_code":0,"data":[]}`)}
	if _, err := Execute(context.Background(), c, apiutil.Identity{}, Query{AlbumAudioID: 9, AlbumID: 4}); err != nil {
		t.Fatal(err)
	}
	var data []map[string]uint64
	if err := json.Unmarshal([]byte(c.endpoints[0].Params["data"]), &data); err != nil {
		t.Fatalf("data 不是合法 JSON: %v", err)
	}
	if len(data) != 1 || data[0]["album_audio_id"] != 9 || data[0]["album_id"] != 4 {
		t.Fatalf("data=%v", data)
	}
	if c.endpoints[0].Params["data"] != `[{"album_audio_id":9,"album_id":4}]` {
		t.Fatalf("data=%q", c.endpoints[0].Params["data"])
	}
}

func TestExecuteRejectsEmptyResourcesWithoutRequest(t *testing.T) {
	c := &fakeClient{}
	_, err := Execute(context.Background(), c, apiutil.Identity{}, Query{})
	if err == nil {
		t.Fatal("两个 ID 都为 0 应报输入错误")
	}
	if len(c.endpoints) != 0 {
		t.Fatalf("校验失败不应发请求，实际 %d 次", len(c.endpoints))
	}
	if strings.Contains(err.Error(), "http") || strings.Contains(err.Error(), "signature") {
		t.Fatalf("错误文本泄露 URL/签名: %q", err)
	}
}
