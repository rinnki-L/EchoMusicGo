package youth_playhistory_get

import "testing"

// 对齐上游 youth_playhistory_get.rs:168-183。
func TestTombstonesAndUnknownPaginationPreserved(t *testing.T) {
	p, err := Convert([]byte(`{"status":1,"error_code":0,"data":{"songs":[{"mxid":9007199254740993,"op":0,"pc":0}],"bp":"next"}}`))
	if err != nil {
		t.Fatalf("convert: %v", err)
	}
	if len(p.Items) != 1 {
		t.Fatalf("items=%d", len(p.Items))
	}
	if p.Items[0].Song.ID != "9007199254740993" {
		t.Fatalf("id=%q", p.Items[0].Song.ID)
	}
	if p.Items[0].CloudOperation == nil || *p.Items[0].CloudOperation != 0 {
		t.Fatalf("operation=%v", p.Items[0].CloudOperation)
	}
	if p.Items[0].PlayCount == nil || *p.Items[0].PlayCount != 0 {
		t.Fatalf("play_count=%v", p.Items[0].PlayCount)
	}
	if p.Items[0].PlayedAt != nil {
		t.Fatalf("played_at should be nil")
	}
	if p.HasMore != nil {
		t.Fatalf("has_more should be nil")
	}
	if p.Cursor == nil || *p.Cursor != "next" {
		t.Fatalf("cursor=%v", p.Cursor)
	}
}
