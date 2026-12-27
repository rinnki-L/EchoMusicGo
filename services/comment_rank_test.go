package services

import (
	"context"
	"testing"

	"probe/apiutil"
)

type commentRankClient struct {
	responses [][]byte
	endpoints []apiutil.Endpoint
}

func (f *commentRankClient) RequestEndpoint(_ context.Context, _ apiutil.Identity, ep apiutil.Endpoint) ([]byte, error) {
	i := len(f.endpoints)
	f.endpoints = append(f.endpoints, ep)
	return f.responses[i], nil
}

func (f *commentRankClient) RequestComment(_ context.Context, _ apiutil.Identity, _ apiutil.Endpoint) ([]byte, error) {
	return nil, nil
}

func TestRankedComments(t *testing.T) {
	st := openStore(t)
	c := &commentRankClient{responses: [][]byte{
		[]byte(`{"status":1,"err_code":0,"data":{"list":[]}}`),
	}}
	s := NewCommentWrite(st, c)
	_, _, err := s.RankedComments(context.Background(), "9", "H", 1, 20, true)
	if err != nil {
		t.Fatal(err)
	}
	ep := c.endpoints[0]
	if ep.Path != "/r/v1/rank/newest" || ep.Router != "m.comment.service.kugou.com" || ep.Params["schash"] != "H" {
		t.Fatalf("endpoint: %+v", ep)
	}
}
