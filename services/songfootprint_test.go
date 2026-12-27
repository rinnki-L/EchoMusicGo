package services

import (
	"context"
	"testing"
)

func TestSongFootprint(t *testing.T) {
	st := openStore(t)
	c := &fakeClient{responses: [][]byte{
		[]byte(`{"status":1,"data":{"mixsongid":"9","rank":3}}`),
		[]byte(`{"status":1,"data":{"normal_list":[]}}`),
		[]byte(`{"status":1,"data":{"lists":[],"count":0}}`),
	}}
	s := NewSongFootprint(st, c)

	exp, err := s.Exponent(context.Background(), 9)
	if err != nil || exp.ID != "9" {
		t.Fatalf("exponent: %+v %v", exp, err)
	}
	if _, err := s.ExponentRank(context.Background(), 9); err != nil {
		t.Fatal(err)
	}
	trend, err := s.ExponentTrend(context.Background(), 9, 30)
	if err != nil || trend.Count == nil || *trend.Count != 0 {
		t.Fatalf("trend: %+v %v", trend, err)
	}
}
