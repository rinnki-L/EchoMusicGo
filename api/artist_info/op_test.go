package artist_info

import (
	"context"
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

func TestConvert(t *testing.T) {
	raw := []byte(`{"status":1,"data":{"singerid":5,"singername":"歌手","imgurl":"http://a/{size}.jpg",
	  "month_listener":10,"month_listener_list":[{"text":"近一月","listener":10,"identity":1,"is_owner":0}],
	  "long_intro":[{"title":"简介","content":" 内容 "},{"title":"空","content":"  "}],"songcount":3}}`)
	got, err := Convert(raw)
	if err != nil {
		t.Fatal(err)
	}
	if got.ID == nil || *got.ID != 5 || got.AvatarURL != "http://a/240.jpg" {
		t.Fatalf("info: %+v", got)
	}
	if len(got.Sections) != 1 || got.Sections[0].Content != "内容" {
		t.Fatalf("sections: %+v", got.Sections)
	}
	if len(got.Listeners) != 1 || got.Listeners[0].Count == nil || *got.Listeners[0].Count != 10 {
		t.Fatalf("listeners: %+v", got.Listeners)
	}
}

func TestExecute(t *testing.T) {
	c := &fakeClient{raw: []byte(`{"status":1,"data":{}}`)}
	if _, err := Execute(context.Background(), c, apiutil.Identity{}, Query{ArtistID: 5}); err != nil {
		t.Fatal(err)
	}
	ep := c.endpoints[0]
	if ep.Path != "/mobiles/api/v3/singer/info" || ep.Params["singerid"] != "5" || ep.Params["srcappid"] != "2919" {
		t.Fatalf("endpoint: %+v", ep)
	}
}
