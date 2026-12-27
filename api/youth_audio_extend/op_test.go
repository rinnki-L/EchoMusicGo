package youth_audio_extend

import (
	"context"
	"strings"
	"testing"

	"probe/apiutil"
)

type fakeClient struct {
	raw       []byte
	discovery []apiutil.Endpoint
}

func (f *fakeClient) RequestDiscovery(_ context.Context, _ apiutil.Identity, ep apiutil.Endpoint) ([]byte, error) {
	f.discovery = append(f.discovery, ep)
	return f.raw, nil
}

// 上游 youth_audio_extend.rs:92 固定向量：证明 data 编码与签名逐字节一致。
func TestQueryVector(t *testing.T) {
	q := query([]uint64{32155307, 302362878})
	if !strings.HasSuffix(q, "&signature=0ca8c9f721d1380306c1ec881e01e1a8") {
		t.Fatalf("query signature: %s", q)
	}
}

func TestConvert(t *testing.T) {
	raw := []byte(`{"status":1,"error_code":0,"data":[{"base":{"album_audio_id":"9","is_publish":1,"language":"国语","publish_date":"2019-05-01"},
	  "tagmap":{"genre0":"rock"},"ipmap":{"attr0":3},"extra":{"bpm":120},"__status":1,
	  "authors":[{"base":{"author_id":"5","author_name":"歌手"}}]}]}`)
	got, err := Convert(raw)
	if err != nil {
		t.Fatal(err)
	}
	if len(got.Items) != 1 {
		t.Fatalf("items: %+v", got.Items)
	}
	it := got.Items[0]
	if it.ID == nil || *it.ID != "9" || it.Year == nil || *it.Year != 2019 || it.Genre == nil || *it.Genre != "rock" || it.Bpm == nil || *it.Bpm != 120 {
		t.Fatalf("item: %+v", it)
	}
	if len(it.Artists) != 1 || it.Artists[0].ID == nil || *it.Artists[0].ID != "5" {
		t.Fatalf("artists: %+v", it.Artists)
	}
}

func TestExecute(t *testing.T) {
	c := &fakeClient{raw: []byte(`{"status":1,"error_code":0,"data":[]}`)}
	if _, err := Execute(context.Background(), c, apiutil.Identity{}, Query{IDs: []uint64{9}}); err != nil {
		t.Fatal(err)
	}
	ep := c.discovery[0]
	if ep.Origin != apiutil.OriginAudioExtend || ep.Method != "GET" || ep.Headers["KG-TID"] != "700" || ep.Headers["KG-THash"] != "588a841" {
		t.Fatalf("endpoint: %+v", ep)
	}
	if _, err := Execute(context.Background(), c, apiutil.Identity{}, Query{IDs: []uint64{0}}); err == nil {
		t.Fatal("id=0 should fail")
	}
	if _, err := Execute(context.Background(), c, apiutil.Identity{}, Query{IDs: make([]uint64, 51)}); err == nil {
		t.Fatal(">50 ids should fail")
	}
}
