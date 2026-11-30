package playlist_tracks_add

import (
	"context"
	"encoding/json"
	"net/http"
	"testing"

	"probe/apierr"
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

func successRaw() []byte {
	return []byte(`{"status":1,"error_code":0,"data":{"userid":900001,"listid":6409645,"list_ver":11}}`)
}

func TestExecuteAssembly(t *testing.T) {
	id := apiutil.Identity{UserID: 900001, Token: "fixture-token"}
	c := &recordedClient{raw: successRaw()}
	hash := "0123456789abcdef0123456789ABCDEF"
	got, err := Execute(context.Background(), c, id, Query{
		CloudListID: 6409645,
		Tracks: []Track{
			{Title: "歌名 - 歌手", Hash: hash, AlbumID: 2603117, SongID: 39691125},
		},
	})
	if err != nil {
		t.Fatal(err)
	}
	if got.Revision == nil || *got.Revision != 11 {
		t.Fatalf("revision=%v", got.Revision)
	}
	ep := c.ep
	if ep.Origin != apiutil.OriginGateway || ep.Path != "/cloudlist.service/v6/add_song" ||
		ep.Method != http.MethodPost || ep.Router != "" {
		t.Fatalf("Endpoint 不符: %+v", ep)
	}
	if ep.Params["last_area"] != "gztx" || ep.Params["userid"] != "900001" ||
		ep.Params["token"] != "fixture-token" || ep.Params["last_time"] == "" {
		t.Fatalf("Params 不符: %v", ep.Params)
	}
	var body requestBody
	if err := json.Unmarshal(ep.Body, &body); err != nil {
		t.Fatal(err)
	}
	if body.UserID != 900001 || body.Token != "fixture-token" || body.ListID != 6409645 ||
		body.ListVer != 0 || body.Type != 0 || body.SlowUpload != 1 || body.Scene != "false;null" {
		t.Fatalf("body=%+v", body)
	}
	if len(body.Data) != 1 {
		t.Fatalf("data=%+v", body.Data)
	}
	entry := body.Data[0]
	if entry.Number != 1 || entry.Name != "歌名 - 歌手" || entry.Hash != hash ||
		entry.Size != 0 || entry.Sort != 0 || entry.TimeLen != 0 || entry.Bitrate != 0 ||
		entry.AlbumID != 2603117 || entry.MixSongID != 39691125 {
		t.Fatalf("entry=%+v", entry)
	}
}

func TestExecuteValidationNoRequest(t *testing.T) {
	id := apiutil.Identity{UserID: 1, Token: "t"}
	valid := Track{Title: "x", Hash: "0123456789abcdef0123456789abcdef"}
	tooMany := make([]Track, 301)
	for i := range tooMany {
		tooMany[i] = valid
	}
	cases := []struct {
		name string
		id   apiutil.Identity
		q    Query
		kind string
	}{
		{"anonymous", apiutil.Identity{}, Query{CloudListID: 1, Tracks: []Track{valid}}, apierr.KindAuthentication},
		{"zero-id", id, Query{Tracks: []Track{valid}}, apierr.KindInput},
		{"no-tracks", id, Query{CloudListID: 1}, apierr.KindInput},
		{"too-many", id, Query{CloudListID: 1, Tracks: tooMany}, apierr.KindInput},
		{"blank-title", id, Query{CloudListID: 1, Tracks: []Track{{Title: " ", Hash: valid.Hash}}}, apierr.KindInput},
		{"short-hash", id, Query{CloudListID: 1, Tracks: []Track{{Title: "x", Hash: "0123456789abcdef0123456789abcde"}}}, apierr.KindInput},
		{"non-hex-hash", id, Query{CloudListID: 1, Tracks: []Track{{Title: "x", Hash: "0123456789abcdef0123456789abcdeg"}}}, apierr.KindInput},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			c := &recordedClient{raw: successRaw()}
			_, err := Execute(context.Background(), c, tc.id, tc.q)
			if err == nil {
				t.Fatal("期望校验失败")
			}
			if apiErr, ok := err.(*apierr.ApiError); !ok || apiErr.Kind != tc.kind {
				t.Fatalf("kind 不符: %v", err)
			}
			if c.call != 0 {
				t.Fatal("校验失败不应发起请求")
			}
		})
	}
}
