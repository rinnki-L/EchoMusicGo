package services

import (
	"context"
	"testing"
)

type fakeCSCCClient struct{ calls int }

func (f *fakeCSCCClient) RequestCSCC(context.Context, string, string, map[string]string, []byte) ([]byte, error) {
	f.calls++
	return []byte(`{"status":1,"errcode":0}`), nil
}

func TestListenReportReady(t *testing.T) {
	if err := NewListenReport(nil, &fakeCSCCClient{}).Start(context.Background(), 1); err == nil {
		t.Fatal("缺存储应报错")
	}
	st := openStore(t)
	if err := NewListenReport(st, nil).Start(context.Background(), 1); err == nil {
		t.Fatal("缺客户端应报错")
	}
}

func TestListenReportSkipsZeroSong(t *testing.T) {
	f := &fakeCSCCClient{}
	s := NewListenReport(openStore(t), f)
	if err := s.Start(context.Background(), 0); err != nil {
		t.Fatalf("mixsongid=0 应静默跳过: %v", err)
	}
	if f.calls != 0 {
		t.Fatal("mixsongid=0 不应请求")
	}
}
