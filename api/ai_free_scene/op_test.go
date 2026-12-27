package ai_free_scene

import (
	"context"
	"testing"

	"probe/apiutil"
)

type fakeClient struct {
	raw       []byte
	endpoints []apiutil.Endpoint
}

func (f *fakeClient) RequestDiscovery(_ context.Context, _ apiutil.Identity, ep apiutil.Endpoint) ([]byte, error) {
	f.endpoints = append(f.endpoints, ep)
	return f.raw, nil
}

func TestConvert(t *testing.T) {
	raw := []byte(`{"status":1,"errcode":0,"data":{"scenes":[
	  {"scene_id":"2","scene_name":"深夜","tagid":7,"sort":2,"icon_url":"i2"},
	  {"scene_id":"1","scene_name":"通勤","tagid":3,"sort":1,"home_icon_url":"h1","extra":true}]}}`)
	got, err := Convert(raw)
	if err != nil {
		t.Fatal(err)
	}
	if len(got) != 2 || got[0].ID != "1" || got[1].ID != "2" {
		t.Fatalf("scenes not sorted: %+v", got)
	}
	if got[0].TagID == nil || *got[0].TagID != 3 || got[0].HomeIconURL != "h1" {
		t.Fatalf("scene fields: %+v", got[0])
	}
	if got[0].Extensions["extra"] != true {
		t.Fatalf("extensions: %+v", got[0].Extensions)
	}
}

func TestExecute(t *testing.T) {
	c := &fakeClient{raw: []byte(`{"status":1,"errcode":0,"data":{"scenes":[]}}`)}
	if _, err := Execute(context.Background(), c, apiutil.Identity{MID: "m", DFID: "d"}); err != nil {
		t.Fatal(err)
	}
	ep := c.endpoints[0]
	if ep.Path != "/concepts/v1/scene_radio/config" || ep.Method != "GET" || ep.Params["signature"] == "" {
		t.Fatalf("endpoint: %+v", ep)
	}
	if ep.Headers["User-Agent"] != "Android16-1070-11621-130-0-GetSceneRadioConfigProtocol" {
		t.Fatalf("ua: %+v", ep.Headers)
	}
}
