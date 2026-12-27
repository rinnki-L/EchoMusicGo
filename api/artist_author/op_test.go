package artist_author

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
	raw := []byte(`{"status":1,"data":[{"base":{"author_id":5,"birthday":"1990"},"extra":{"othername":"艺名"},
	  "other":{"debut":"2010","constellation":"狮子"},"cooperate_author_total":1,
	  "author_cooperate":[{"base":{"author_id":6,"author_name":"合作","avatar":"http://a/{size}.jpg"},"other":{"identity_desc":"主唱","cooperate_audio_total":3}}]}]}`)
	got, err := Convert(raw)
	if err != nil {
		t.Fatal(err)
	}
	if len(got.Profiles) != 1 || got.Profiles[0].ID == nil || *got.Profiles[0].ID != 5 {
		t.Fatalf("profiles: %+v", got.Profiles)
	}
	if len(got.Profiles[0].Collaborators) != 1 || got.Profiles[0].Collaborators[0].Avatar != "http://a/240.jpg" {
		t.Fatalf("collabs: %+v", got.Profiles[0].Collaborators)
	}
}

func TestExecute(t *testing.T) {
	c := &fakeClient{raw: []byte(`{"status":1,"data":[]}`)}
	if _, err := Execute(context.Background(), c, apiutil.Identity{}, Query{ArtistID: 5}); err != nil {
		t.Fatal(err)
	}
	ep := c.endpoints[0]
	if ep.Path != "/kmrservicep2/v2/author" || ep.Method != "POST" || ep.Params["srcappid"] != "2919" {
		t.Fatalf("endpoint: %+v", ep)
	}
}
