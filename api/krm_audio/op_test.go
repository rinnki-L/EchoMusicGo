package krm_audio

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

func TestExecuteChunksBy50(t *testing.T) {
	c := &fakeClient{raw: []byte(`{"status":1,"error_code":0,"data":[]}`)}
	ids := make([]uint64, 51)
	for i := range ids {
		ids[i] = uint64(i + 1)
	}
	if _, err := Execute(context.Background(), c, apiutil.Identity{}, Query{AlbumAudioIDs: ids}); err != nil {
		t.Fatal(err)
	}
	if len(c.endpoints) != 2 {
		t.Fatalf("请求次数=%d，期望 2", len(c.endpoints))
	}
	wantLengths := []int{50, 1}
	for i, ep := range c.endpoints {
		if ep.Origin != apiutil.OriginGateway || ep.Path != "/kmr/v2/audio" ||
			ep.Router != "openapi.kugou.com" || ep.Method != "POST" || ep.Headers["kg-tid"] != "238" {
			t.Fatalf("endpoint=%+v", ep)
		}
		var body struct {
			Data   []map[string]uint64 `json:"data"`
			Fields string              `json:"fields"`
		}
		if err := json.Unmarshal(ep.Body, &body); err != nil {
			t.Fatal(err)
		}
		if len(body.Data) != wantLengths[i] {
			t.Errorf("chunk %d 数量=%d，期望 %d", i, len(body.Data), wantLengths[i])
		}
		if body.Fields != "album_info,base,authors.base,extra" {
			t.Errorf("fields=%q", body.Fields)
		}
	}
}

func TestExecuteValidation(t *testing.T) {
	c := &fakeClient{}
	cases := [][]uint64{
		nil,
		{0},
		{1, 1},
		make([]uint64, 101),
	}
	for _, ids := range cases {
		if _, err := Execute(context.Background(), c, apiutil.Identity{}, Query{AlbumAudioIDs: ids}); err == nil {
			t.Errorf("ids=%v 应报错", ids)
		}
	}
	if len(c.endpoints) != 0 {
		t.Fatalf("校验失败不应发请求，实际 %d", len(c.endpoints))
	}
}
