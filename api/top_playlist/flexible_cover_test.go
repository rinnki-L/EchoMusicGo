package top_playlist

import "testing"

// TestConvertFlexibleCover 覆盖 Convert 的 FlexibleCover 分支：
// 对齐 top_playlist.rs:126 `p.flexible_cover.map(cover_url)`，字段存在时恒为
// Some：非空 -> Some(url)，空串 -> Some("")。
func TestConvertFlexibleCover(t *testing.T) {
	t.Run("absent", func(t *testing.T) {
		raw := []byte(`{"status":1,"error_code":0,"data":{"special_list":[
			{"global_collection_id":"g"}]}}`)
		got, err := Convert(raw)
		if err != nil || len(got) != 1 {
			t.Fatalf("convert: %+v %v", got, err)
		}
		if got[0].Metadata.AlternateCoverURL != nil {
			t.Fatalf("alternate_cover_url=%v，字段缺失应为 None", got[0].Metadata.AlternateCoverURL)
		}
	})

	t.Run("present", func(t *testing.T) {
		raw := []byte(`{"status":1,"error_code":0,"data":{"special_list":[
			{"global_collection_id":"g","flexible_cover":"/upload/1.jpg"}]}}`)
		got, err := Convert(raw)
		if err != nil || len(got) != 1 {
			t.Fatalf("convert: %+v %v", got, err)
		}
		alt := got[0].Metadata.AlternateCoverURL
		if alt == nil || *alt == "" {
			t.Fatalf("alternate_cover_url=%v，非空 flexible_cover 应映射为 Some(url)", alt)
		}
	})

	t.Run("empty_string", func(t *testing.T) {
		raw := []byte(`{"status":1,"error_code":0,"data":{"special_list":[
			{"global_collection_id":"g","flexible_cover":""}]}}`)
		got, err := Convert(raw)
		if err != nil || len(got) != 1 {
			t.Fatalf("convert: %+v %v", got, err)
		}
		alt := got[0].Metadata.AlternateCoverURL
		if alt == nil || *alt != "" {
			t.Fatalf("alternate_cover_url=%v，空 flexible_cover 应为 Some(\"\")", alt)
		}
	})
}
