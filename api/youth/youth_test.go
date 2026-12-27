package youth

import (
	"encoding/json"
	"testing"

	"probe/apiutil"
)

// 上游 module/youth_audio_cover.rs:60 固定向量：证明 SignedQuery 的键序、编码与
// android 签名盐都与上游逐字节一致。
func TestSignedQueryCoverVector(t *testing.T) {
	got := SignedQuery([][2]string{{"album_audio_id", "32155307"}, {"isCdn", "1"}})
	want := "album_audio_id=32155307&appid=3116&clientver=11621&isCdn=1&signature=04f903862ac3b8b968d3d152de3ad070"
	if got != want {
		t.Fatalf("signed query\n got=%s\nwant=%s", got, want)
	}
}

func TestRequireAccount(t *testing.T) {
	if err := RequireAccount(apiutil.Identity{}); err == nil {
		t.Fatal("anonymous should fail")
	}
	if err := RequireAccount(apiutil.Identity{UserID: 1, Token: "t"}); err != nil {
		t.Fatal(err)
	}
}

func TestID(t *testing.T) {
	if p := ID("abc"); p == nil || *p != "abc" {
		t.Fatalf("string id: %v", p)
	}
	if p := ID(json.Number("12")); p == nil || *p != "12" {
		t.Fatalf("number id: %v", p)
	}
	if p := ID(nil); p != nil {
		t.Fatalf("nil id: %v", p)
	}
}
