package services

import (
	"context"
	"testing"
)

func TestAudiobook(t *testing.T) {
	if !IsAudiobook(2) || IsAudiobook(1) {
		t.Fatal("IsAudiobook should match category 2 only")
	}
	st := openStore(t)
	c := &fakeClient{responses: [][]byte{
		[]byte(`{"status":1,"error_code":0,"data":{"page":1,"pagesize":20,"total":1,"lists":[
		  {"albumid":5,"albumname":"有声书","singers":[{"id":1,"name":"主播"}],"img":"https://x/{size}.jpg","songcount":11}]}}`),
		[]byte(`{"status":1,"error_code":0,"data":[{"album_id":5,"category":2}]}`),
	}}
	s := NewAudiobook(st, c)
	page, err := s.SearchAlbums(context.Background(), "x", 1, 20)
	if err != nil || page == nil || len(page.Items) != 1 {
		t.Fatalf("search: %+v %v", page, err)
	}
	cats, err := s.Categories(context.Background(), []uint64{5})
	if err != nil || !IsAudiobook(cats["5"]) {
		t.Fatalf("categories: %+v %v", cats, err)
	}
}
