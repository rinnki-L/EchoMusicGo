package song_exponent_trend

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

// 直接采用上游 song_exponent_trend.rs:76 的固定向量：毫秒/秒混合、字符串/数字、
// null、负值、0 全部按语义过滤/归并，保留 0 指数。
func TestConvertVector(t *testing.T) {
	raw := []byte(`{"status":1,"data":{"lists":[
	  {"date":1797696000000,"exponent":"23.1"},{"date":1795190400,"exponent":9},
	  {"date":1795190400,"exponent":0},{"date":1795290400,"exponent":null},
	  {"date":1795390400,"exponent":-3},{"date":0,"exponent":1}]}}`)
	got, err := Convert(raw)
	if err != nil {
		t.Fatal(err)
	}
	if len(got.Points) != 2 {
		t.Fatalf("points: %+v", got.Points)
	}
	if got.Points[0].Timestamp != 1795190400 || got.Points[0].Index != 0 {
		t.Fatalf("p0: %+v", got.Points[0])
	}
	if got.Points[1].Timestamp != 1797696000 || got.Points[1].Index != 23.1 {
		t.Fatalf("p1: %+v", got.Points[1])
	}
}

func TestExecuteValidation(t *testing.T) {
	c := &fakeClient{raw: []byte(`{"status":1,"data":{"lists":[]}}`)}
	if _, err := Execute(context.Background(), c, apiutil.Identity{}, Query{MixSongID: 9, Days: 7}); err == nil {
		t.Fatal("days=7 should fail")
	}
	if _, err := Execute(context.Background(), c, apiutil.Identity{}, Query{MixSongID: 9, Days: 30}); err != nil {
		t.Fatal(err)
	}
	if c.endpoints[0].Params["lastday"] != "30" {
		t.Fatalf("endpoint: %+v", c.endpoints[0])
	}
}
