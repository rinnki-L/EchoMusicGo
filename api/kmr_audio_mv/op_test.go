package kmr_audio_mv

import (
	"context"
	"encoding/json"
	"net/http"
	"testing"

	"probe/apiutil"
)

type recordedClient struct {
	ep   apiutil.Endpoint
	id   apiutil.Identity
	raw  []byte
	err  error
	call int
}

func (c *recordedClient) RequestEndpoint(_ context.Context, id apiutil.Identity, ep apiutil.Endpoint) ([]byte, error) {
	c.call++
	c.id, c.ep = id, ep
	return c.raw, c.err
}

func TestExecuteAssembly(t *testing.T) {
	id := apiutil.Identity{MID: "mid", DFID: "dfid"}
	c := &recordedClient{raw: []byte(`{"status":1,"error_code":0,"data":[]}`)}
	if _, err := Execute(context.Background(), c, id, Query{AlbumAudioID: 123456}); err != nil {
		t.Fatal(err)
	}
	ep := c.ep
	if ep.Origin != apiutil.OriginGateway || ep.Path != "/kmr/v1/audio/mv" ||
		ep.Router != "openapi.kugou.com" || ep.Method != http.MethodPost {
		t.Fatalf("Endpoint 不符: %+v", ep)
	}
	if ep.Headers["kg-tid"] != "38" {
		t.Fatalf("kg-tid header=%q", ep.Headers["kg-tid"])
	}
	var body map[string]any
	if err := json.Unmarshal(ep.Body, &body); err != nil {
		t.Fatal(err)
	}
	if body["fields"] != "mkv,tags,h264,h265,authors" {
		t.Fatalf("fields=%v", body["fields"])
	}
	data, ok := body["data"].([]any)
	if !ok || len(data) != 1 {
		t.Fatalf("data=%v", body["data"])
	}
	first, _ := data[0].(map[string]any)
	if first["album_audio_id"] != "123456" {
		t.Fatalf("album_audio_id=%v（应为字符串）", first["album_audio_id"])
	}
}
