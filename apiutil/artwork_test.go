package apiutil

import (
	"context"
	"net/url"
	"strings"
	"testing"
)

func TestAlbumArtworkRequest(t *testing.T) {
	params := map[string]string{
		"appid":     "1005",
		"clientver": "20489",
		"data":      `[{"album_audio_id":1}]`,
		"isCdn":     "1",
		"query":     "audioPlay",
	}
	req, signed, err := albumArtworkRequest(context.Background(), params)
	if err != nil {
		t.Fatalf("albumArtworkRequest: %v", err)
	}
	if req.Method != "GET" {
		t.Fatalf("method=%s want GET", req.Method)
	}
	if !strings.HasPrefix(req.URL.String(), "https://kmrcdn.service.kugou.com/v2/album/audio?") {
		t.Fatalf("host/path 不对: %s", req.URL.String())
	}
	// 签名覆盖的是去掉 signature 后的参数，且 signature 由 AlbumCoverSignature 生成。
	want := AlbumCoverSignature(map[string]string{
		"appid": "1005", "clientver": "20489", "data": `[{"album_audio_id":1}]`, "isCdn": "1", "query": "audioPlay",
	})
	if signed["signature"] != want {
		t.Fatalf("signature 不符：%q want %q", signed["signature"], want)
	}
	q, err := url.ParseQuery(req.URL.RawQuery)
	if err != nil {
		t.Fatal(err)
	}
	if q.Get("appid") != "1005" || q.Get("clientver") != "20489" || q.Get("signature") != want {
		t.Fatalf("query 参数不符: %v", q)
	}
	// 绝不能带账号身份。
	if q.Get("token") != "" || q.Get("userid") != "" {
		t.Fatalf("artwork 请求不应携带凭证: %v", q)
	}
	if req.Header.Get("dfid") != "-" || req.Header.Get("mid") != "undefined" {
		t.Fatalf("固定头不符: dfid=%q mid=%q", req.Header.Get("dfid"), req.Header.Get("mid"))
	}
}

func TestAlbumArtworkStripsCallerSignature(t *testing.T) {
	// 调用方误带 signature 时应被忽略，重新计算。
	_, signed, err := albumArtworkRequest(context.Background(), map[string]string{
		"appid": "1005", "data": "x", "signature": "bogus",
	})
	if err != nil {
		t.Fatal(err)
	}
	if signed["signature"] == "bogus" {
		t.Fatal("不应沿用调用方 signature")
	}
}
