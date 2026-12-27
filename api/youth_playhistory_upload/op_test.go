package youth_playhistory_upload

import (
	"encoding/json"
	"testing"

	"probe/apiutil"
)

// 对齐上游 youth_playhistory_upload.rs:86-113：删除走同一签名日志、去重、从不新增。
func TestDeletionUsesSameBodyAndDedupes(t *testing.T) {
	id := apiutil.Identity{UserID: 12, Token: "fixture", MID: "m", DFID: "d"}
	body, err := requestBody(id, Query{SongIDs: []uint64{123, 456, 123}, PlayedAt: 1700000000, Operation: 0})
	if err != nil {
		t.Fatalf("requestBody: %v", err)
	}
	var parsed struct {
		Songs []map[string]any `json:"songs"`
	}
	if uerr := json.Unmarshal(body, &parsed); uerr != nil {
		t.Fatalf("unmarshal: %v", uerr)
	}
	if len(parsed.Songs) != 2 {
		t.Fatalf("songs=%d", len(parsed.Songs))
	}
	if parsed.Songs[0]["mxid"] != float64(123) || parsed.Songs[0]["op"] != float64(0) {
		t.Fatalf("first=%+v", parsed.Songs[0])
	}
}

func TestSingleSongAddDefaultsOperationExplicit(t *testing.T) {
	id := apiutil.Identity{UserID: 1, Token: "t", MID: "m", DFID: "d"}
	body, err := requestBody(id, Query{SongID: 123, PlayedAt: 1700000000, Operation: 1})
	if err != nil {
		t.Fatalf("requestBody: %v", err)
	}
	var parsed struct {
		Songs []map[string]any `json:"songs"`
	}
	_ = json.Unmarshal(body, &parsed)
	if parsed.Songs[0]["op"] != float64(1) {
		t.Fatalf("op=%v", parsed.Songs[0]["op"])
	}
}

func TestBusinessFailureNeverAccepted(t *testing.T) {
	_, err := Convert([]byte(`{"status":0,"error_code":20017}`))
	if err == nil || err.Code == nil || *err.Code != 20017 {
		t.Fatalf("want 20017, got %+v", err)
	}
}

func TestInvalidBatchRejected(t *testing.T) {
	id := apiutil.Identity{UserID: 1, Token: "t", MID: "m", DFID: "d"}
	if _, err := requestBody(id, Query{PlayedAt: 0, Operation: 1}); err == nil {
		t.Fatal("played_at=0 should fail")
	}
	if _, err := requestBody(id, Query{SongID: 0, PlayedAt: 1, Operation: 1}); err == nil {
		t.Fatal("no ids should fail")
	}
	if _, err := requestBody(id, Query{SongID: 1, SongIDs: []uint64{2}, PlayedAt: 1, Operation: 1}); err == nil {
		t.Fatal("both song_id and song_ids should fail")
	}
}
