package kmr_audio_mv

import (
	"context"
	"encoding/json"
	"testing"

	"probe/apiutil"
)

type fakeClient struct {
	raw       []byte
	endpoints []apiutil.Endpoint
}

func (f *fakeClient) RequestEndpoint(_ context.Context, _ apiutil.Identity, ep apiutil.Endpoint) ([]byte, error) {
	f.endpoints = append(f.endpoints, ep)
	return f.raw, nil
}

func TestExecuteEndpoint(t *testing.T) {
	c := &fakeClient{raw: []byte(`{"status":1,"error_code":0,"data":[]}`)}
	if _, err := Execute(context.Background(), c, apiutil.Identity{}, Query{AlbumAudioID: 42}); err != nil {
		t.Fatal(err)
	}
	ep := c.endpoints[0]
	if ep.Origin != apiutil.OriginGateway || ep.Path != "/kmr/v1/audio/mv" ||
		ep.Router != "openapi.kugou.com" || ep.Method != "POST" || ep.Headers["kg-tid"] != "38" {
		t.Fatalf("endpoint=%+v", ep)
	}
	var body struct {
		Data   []map[string]string `json:"data"`
		Fields string              `json:"fields"`
	}
	if err := json.Unmarshal(ep.Body, &body); err != nil {
		t.Fatal(err)
	}
	if len(body.Data) != 1 || body.Data[0]["album_audio_id"] != "42" ||
		body.Fields != "mkv,tags,h264,h265,authors" {
		t.Fatalf("body=%+v", body)
	}
}

func TestExecuteRejectsZero(t *testing.T) {
	c := &fakeClient{}
	if _, err := Execute(context.Background(), c, apiutil.Identity{}, Query{}); err == nil {
		t.Fatal("album_audio_id=0 应报错")
	}
	if len(c.endpoints) != 0 {
		t.Fatal("校验失败不应发请求")
	}
}
