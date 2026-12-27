package video_detail

import (
	"context"
	"crypto/md5"
	"encoding/hex"
	"encoding/json"
	"net/http"
	"testing"
	"time"

	"probe/apiutil"
)

type clearClient struct {
	ep   apiutil.Endpoint
	id   apiutil.Identity
	raw  []byte
	err  error
	call int
}

func (c *clearClient) RequestClearDefaults(_ context.Context, id apiutil.Identity, ep apiutil.Endpoint) ([]byte, error) {
	c.call++
	c.id, c.ep = id, ep
	return c.raw, c.err
}

func TestExecuteAssembly(t *testing.T) {
	nowSeconds = func() uint64 { return 1700000000 }
	t.Cleanup(func() { nowSeconds = func() uint64 { return uint64(time.Now().Unix()) } })

	id := apiutil.Identity{UserID: 7, Token: "tok", MID: "mid123", DFID: "dfid456"}
	c := &clearClient{raw: []byte(`{"status":1,"error_code":0,"data":[]}`)}
	if _, err := Execute(context.Background(), c, id, Query{ID: "88"}); err != nil {
		t.Fatal(err)
	}
	ep := c.ep
	if ep.Origin != apiutil.OriginGateway || ep.Path != "/v1/video" ||
		ep.Router != "kmr.service.kugou.com" || ep.Method != http.MethodPost {
		t.Fatalf("Endpoint 不符: %+v", ep)
	}
	if len(ep.Params) != 0 {
		t.Fatalf("clear_defaults 请求不应带显式 params: %v", ep.Params)
	}
	var body map[string]any
	if err := json.Unmarshal(ep.Body, &body); err != nil {
		t.Fatal(err)
	}
	if body["appid"] != float64(3116) || body["clientver"] != float64(11440) ||
		body["clienttime"] != float64(1700000000) || body["show_resolution"] != float64(1) {
		t.Fatalf("body 固定字段不符: %v", body)
	}
	if body["mid"] != "mid123" || body["dfid"] != "dfid456" || body["token"] != "tok" {
		t.Fatalf("body 身份字段不符: %v", body)
	}
	sum := md5.Sum([]byte("dfid456" + "mid123"))
	if body["uuid"] != hex.EncodeToString(sum[:]) {
		t.Fatalf("uuid=%v，期望 md5(dfid+mid)", body["uuid"])
	}
	if body["key"] != apiutil.TimestampKey(1700000000) {
		t.Fatalf("key=%v，期望 timestamp_key(time)", body["key"])
	}
	data, ok := body["data"].([]any)
	if !ok || len(data) != 1 {
		t.Fatalf("data=%v", body["data"])
	}
	first, _ := data[0].(map[string]any)
	if first["video_id"] != "88" {
		t.Fatalf("data[0].video_id=%v", first["video_id"])
	}
}

func TestExecutePropagatesTransportError(t *testing.T) {
	id := apiutil.Identity{UserID: 1, Token: "t", MID: "m", DFID: "d"}
	c := &clearClient{err: context.DeadlineExceeded}
	if _, err := Execute(context.Background(), c, id, Query{ID: "1"}); err == nil {
		t.Fatal("期望传输错误被透传")
	}
}
