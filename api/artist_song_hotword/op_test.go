package artist_song_hotword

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
	got, err := Convert([]byte(`{"status":1,"data":{"list":[{"word":"夏天","freq":12}],"singer":{"source_cnt":3}}}`))
	if err != nil {
		t.Fatal(err)
	}
	if len(got.Words) != 1 || string(got.Words[0].Word) != `"夏天"` || got.Words[0].Frequency == nil || *got.Words[0].Frequency != 12 {
		t.Fatalf("words: %+v", got.Words)
	}
	if got.SourceCount == nil || *got.SourceCount != 3 {
		t.Fatalf("source count: %+v", got.SourceCount)
	}
}

func TestExecute(t *testing.T) {
	c := &fakeClient{raw: []byte(`{"status":1,"data":{"list":[]}}`)}
	if _, err := Execute(context.Background(), c, apiutil.Identity{}, Query{ArtistID: 5}); err != nil {
		t.Fatal(err)
	}
	ep := c.endpoints[0]
	if ep.Path != "/v1/singer/word_freq" || ep.Origin != apiutil.OriginMiniYueku {
		t.Fatalf("endpoint: %+v", ep)
	}
}
