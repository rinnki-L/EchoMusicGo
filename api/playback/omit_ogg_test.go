package playback

import (
	"context"
	"testing"

	"probe/apiutil"
)

// TestResolveOmitOgg 对齐 song_url_auth.rs:163-165：仅当未设 OmitOgg 时才发
// need_ogg=1；OmitOgg=true 时请求不应带该参数。
func TestResolveOmitOgg(t *testing.T) {
	t.Run("default_sends_need_ogg", func(t *testing.T) {
		c := fullClient()
		if _, err := Resolve(context.Background(), c, apiutil.Identity{UserID: 1, MID: "m", DFID: "d"},
			Query{Hash: fixtureHash}); err != nil {
			t.Fatal(err)
		}
		tracker := c.endpoints[2]
		if tracker.Params["need_ogg"] != "1" {
			t.Fatalf("need_ogg=%q，默认应发 1", tracker.Params["need_ogg"])
		}
	})

	t.Run("omit_ogg_drops_need_ogg", func(t *testing.T) {
		c := fullClient()
		if _, err := Resolve(context.Background(), c, apiutil.Identity{UserID: 1, MID: "m", DFID: "d"},
			Query{Hash: fixtureHash, OmitOgg: true}); err != nil {
			t.Fatal(err)
		}
		tracker := c.endpoints[2]
		if _, ok := tracker.Params["need_ogg"]; ok {
			t.Fatalf("OmitOgg=true 不应带 need_ogg，params=%v", tracker.Params)
		}
	})
}
