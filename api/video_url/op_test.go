package video_url

import (
	"context"
	"testing"

	"probe/apierr"
	"probe/apiutil"
)

type fakeClient struct {
	ep   apiutil.Endpoint
	raw  []byte
	call int
}

func (c *fakeClient) RequestEndpoint(_ context.Context, _ apiutil.Identity, ep apiutil.Endpoint) ([]byte, error) {
	c.call++
	c.ep = ep
	return c.raw, nil
}

const goodHash = "0123456789abcdef0123456789abcdef"

func TestExecuteAssemblyAndConvert(t *testing.T) {
	c := &fakeClient{raw: []byte(`{"status":1,"data":{"0123456789abcdef0123456789abcdef":{"downurl":"http://cdn/v.mp4","backupdownurl":["http://cdn2/v.mp4"],"filesize":123}}}`)}
	id := apiutil.Identity{MID: "mid-1", UserID: 9}
	got, err := Execute(context.Background(), c, id, Query{Hash: goodHash})
	if err != nil {
		t.Fatal(err)
	}
	if got == nil || got.URL != "http://cdn/v.mp4" || len(got.BackupURLs) != 1 || got.SizeBytes == nil || *got.SizeBytes != 123 {
		t.Fatalf("got=%+v", got)
	}
	if c.ep.Method != "GET" || c.ep.Path != "/v2/interface/index" || c.ep.Router != "trackermv.kugou.com" {
		t.Fatalf("endpoint=%+v", c.ep)
	}
	if c.ep.Params["key"] != apiutil.TrackerKey(goodHash, "mid-1", 9) || c.ep.Params["hash"] != goodHash || c.ep.Params["ext"] != "mp4" {
		t.Fatalf("params=%v", c.ep.Params)
	}
}

func TestExecuteInvalidHashNoRequest(t *testing.T) {
	c := &fakeClient{}
	_, err := Execute(context.Background(), c, apiutil.Identity{}, Query{Hash: "bad"})
	if err == nil || err.(*apierr.ApiError).Kind != apierr.KindInput {
		t.Fatalf("非法 hash 应 input: %v", err)
	}
	if c.call != 0 {
		t.Fatal("校验失败不应请求")
	}
}

func TestConvertMissingHash(t *testing.T) {
	got, err := Convert([]byte(`{"status":1,"data":{}}`), goodHash)
	if err != nil || got != nil {
		t.Fatalf("miss=%v err=%v", got, err)
	}
}
