package youth_classify_songs

import (
	"context"
	"testing"

	"probe/apiutil"
)

type seqClient struct {
	responses [][]byte
	idx       int
	eps       []apiutil.Endpoint
}

func (f *seqClient) RequestDiscovery(_ context.Context, _ apiutil.Identity, ep apiutil.Endpoint) ([]byte, error) {
	f.eps = append(f.eps, ep)
	r := f.responses[f.idx]
	f.idx++
	return r, nil
}

func TestExecutePagination(t *testing.T) {
	c := &seqClient{responses: [][]byte{
		[]byte(`{"status":1,"errcode":0,"data":{"list_ver":7,"has_more":1,"offset":100,"songs":[{"mixsongid":1,"scid":"a"}]}}`),
		[]byte(`{"status":1,"errcode":0,"data":{"list_ver":7,"has_more":0,"name":"摇滚","name2":"副标题","songs":[{"mixsongid":2,"scid":"b"}]}}`),
	}}
	got, err := Execute(context.Background(), c, apiutil.Identity{UserID: 1, Token: "t", MID: "m", DFID: "d"}, Query{CID: 1, Name: "摇滚"})
	if err != nil {
		t.Fatal(err)
	}
	if len(got.Items) != 2 || *got.Items[0].ID != "1" || *got.Items[1].Scid != "b" {
		t.Fatalf("items: %+v", got.Items)
	}
	if got.Version == nil || *got.Version != 7 {
		t.Fatalf("version: %+v", got.Version)
	}
	if len(c.eps) != 2 || c.eps[1].Params["signature"] == "" {
		t.Fatalf("requests: %+v", c.eps)
	}
}

func TestExecuteVersionMismatch(t *testing.T) {
	c := &seqClient{responses: [][]byte{
		[]byte(`{"status":1,"errcode":0,"data":{"list_ver":7,"has_more":1,"offset":100,"songs":[]}}`),
		[]byte(`{"status":1,"errcode":0,"data":{"list_ver":8,"has_more":0,"songs":[]}}`),
	}}
	if _, err := Execute(context.Background(), c, apiutil.Identity{UserID: 1, Token: "t", MID: "m", DFID: "d"}, Query{CID: 1, Name: "x"}); err == nil {
		t.Fatal("version mismatch should error")
	}
}

func TestExecuteNoProgress(t *testing.T) {
	c := &seqClient{responses: [][]byte{
		[]byte(`{"status":1,"errcode":0,"data":{"list_ver":7,"has_more":1,"offset":0,"songs":[]}}`),
	}}
	if _, err := Execute(context.Background(), c, apiutil.Identity{UserID: 1, Token: "t", MID: "m", DFID: "d"}, Query{CID: 1, Name: "x"}); err == nil {
		t.Fatal("no-progress should error")
	}
}
