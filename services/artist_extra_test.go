package services

import (
	"context"
	"testing"
)

func TestArtistProfileExtras(t *testing.T) {
	st := openStore(t)
	c := &fakeClient{responses: [][]byte{
		[]byte(`{"status":1,"data":{"singerid":5,"singername":"歌手"}}`),
		[]byte(`{"status":1,"data":[{"mixsongid":"9","name":"歌","hash":"H"}]}`),
		[]byte(`{"status":1,"data":{"list":[{"word":"夏天","freq":2}],"singer":{"source_cnt":1}}}`),
	}}
	s := NewArtist(st, c)

	info, err := s.Info(context.Background(), 5)
	if err != nil || info.ID == nil || *info.ID != 5 {
		t.Fatalf("info: %+v %v", info, err)
	}
	listed, err := s.MemoryListened(context.Background(), 5, 1, 30)
	if err != nil || len(listed.Items) != 1 {
		t.Fatalf("memory listened: %+v %v", listed, err)
	}
	words, err := s.Hotwords(context.Background(), 5)
	if err != nil || len(words.Words) != 1 {
		t.Fatalf("hotwords: %+v %v", words, err)
	}
}
