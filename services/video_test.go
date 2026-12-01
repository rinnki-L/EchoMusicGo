package services

import (
	"context"
	"testing"

	"probe/api/video_detail"
	"probe/apiutil"
)

type fakeVideoClient struct {
	endpointRaw []byte
	endpointEp  apiutil.Endpoint
}

func (f *fakeVideoClient) RequestEndpoint(_ context.Context, _ apiutil.Identity, ep apiutil.Endpoint) ([]byte, error) {
	f.endpointEp = ep
	return f.endpointRaw, nil
}
func (f *fakeVideoClient) RequestCloud(context.Context, apiutil.Identity, apiutil.Endpoint) ([]byte, error) {
	return []byte(`{"status":1,"error_code":0}`), nil
}
func (f *fakeVideoClient) RequestClearDefaults(context.Context, apiutil.Identity, apiutil.Endpoint) ([]byte, error) {
	return []byte(`{"status":1,"error_code":0,"data":[]}`), nil
}

func TestVideoReady(t *testing.T) {
	if _, err := NewVideo(nil, &fakeVideoClient{}).URL(context.Background(), "x"); err == nil {
		t.Fatal("缺存储应报错")
	}
	st := loggedInStore(t)
	if _, err := NewVideo(st, nil).URL(context.Background(), "x"); err == nil {
		t.Fatal("缺客户端应报错")
	}
}

func TestPlayableHashPrefersH264(t *testing.T) {
	v := video_detail.Video{Sources: []video_detail.Source{
		{Hash: "h265hd", Quality: "hd", Codec: "H.265"},
		{Hash: "h264ld", Quality: "ld", Codec: "H.264"},
		{Hash: "h264fhd", Quality: "fhd", Codec: "H.264"},
	}}
	if got := PlayableHash(v); got != "h264fhd" {
		t.Fatalf("hash=%q", got)
	}
	// 无 H.264 时退回最高分辨率。
	v2 := video_detail.Video{Sources: []video_detail.Source{
		{Hash: "mkvhd", Quality: "hd", Codec: "MKV"},
		{Hash: "h265sd", Quality: "sd", Codec: "H.265"},
	}}
	if got := PlayableHash(v2); got != "mkvhd" {
		t.Fatalf("fallback hash=%q", got)
	}
}

func TestVideoURLAssembly(t *testing.T) {
	c := &fakeVideoClient{endpointRaw: []byte(`{"status":1,"data":{"0123456789abcdef0123456789abcdef":{"downurl":"http://cdn/v.mp4"}}}`)}
	s := NewVideo(loggedInStore(t), c)
	got, err := s.URL(context.Background(), "0123456789abcdef0123456789abcdef")
	if err != nil || got == nil || got.URL != "http://cdn/v.mp4" {
		t.Fatalf("got=%+v err=%v", got, err)
	}
	if c.endpointEp.Path != "/v2/interface/index" || c.endpointEp.Router != "trackermv.kugou.com" {
		t.Fatalf("endpoint=%+v", c.endpointEp)
	}
}
