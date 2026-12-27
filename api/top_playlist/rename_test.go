package top_playlist

import "testing"

// TestConvertTypeFromRename 对齐 top_playlist.rs:49-54 的 serde rename：
// wire 键是 `type`（→KindCode）与 `from`（→SourceCode），旧的 kind/source 不再映射。
func TestConvertTypeFromRename(t *testing.T) {
	t.Run("renamed_keys_map", func(t *testing.T) {
		raw := []byte(`{"status":1,"error_code":0,"data":{"special_list":[
			{"global_collection_id":"g","type":5,"from":7}]}}`)
		got, err := Convert(raw)
		if err != nil || len(got) != 1 {
			t.Fatalf("convert: %+v %v", got, err)
		}
		md := got[0].Metadata
		if md.KindCode == nil || *md.KindCode != 5 {
			t.Fatalf("kind_code=%v，期望 Some(5)", md.KindCode)
		}
		if md.SourceCode == nil || *md.SourceCode != 7 {
			t.Fatalf("source_code=%v，期望 Some(7)", md.SourceCode)
		}
	})

	t.Run("old_keys_ignored", func(t *testing.T) {
		raw := []byte(`{"status":1,"error_code":0,"data":{"special_list":[
			{"global_collection_id":"g","kind":5,"source":7}]}}`)
		got, err := Convert(raw)
		if err != nil || len(got) != 1 {
			t.Fatalf("convert: %+v %v", got, err)
		}
		md := got[0].Metadata
		if md.KindCode != nil || md.SourceCode != nil {
			t.Fatalf("旧键 kind/source 不应再映射: kind=%v source=%v", md.KindCode, md.SourceCode)
		}
	})
}
