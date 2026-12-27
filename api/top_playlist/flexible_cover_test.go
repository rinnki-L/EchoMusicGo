package top_playlist

import "testing"

// TestConvertFlexibleCover 覆盖 Convert 的 FlexibleCover 分支（strPtr）：
// flexible_cover 非空 -> AlternateCoverURL 为 Some(url)；空串 -> None。
// 该分支是 option 保真改造后 strPtr 的唯一调用点，补上以免包覆盖率掉到阈值下。
func TestConvertFlexibleCover(t *testing.T) {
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
		if got[0].Metadata.AlternateCoverURL != nil {
			t.Fatalf("alternate_cover_url=%v，空 flexible_cover 应为 None", got[0].Metadata.AlternateCoverURL)
		}
	})
}
