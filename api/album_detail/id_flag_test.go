package album_detail

import "testing"

// TestAlbumIDAndFlagSemantics 对齐 album_detail.rs:89/63-65：
// album_id 与 author_id 的 parse().ok() 保留 0 为 Some(0)，解析失败为 None；
// flag 只接受 0/1，2 等其它数值为 None。
func TestAlbumIDAndFlagSemantics(t *testing.T) {
	t.Run("zero_id_is_some", func(t *testing.T) {
		raw := []byte(`{"status":1,"error_code":0,"data":[{
			"album_id":"0","authors":[{"author_id":"0","author_name":"A"}],
			"exclusive":"0","is_publish":"0"}]}`)
		got, err := Convert(raw)
		if err != nil || got == nil {
			t.Fatalf("convert: %+v %v", got, err)
		}
		if got.ID == nil || *got.ID != 0 {
			t.Fatalf("album id=%v，\"0\" 应保留 Some(0)", got.ID)
		}
		if len(got.Artists) != 1 || got.Artists[0].ID == nil || *got.Artists[0].ID != 0 {
			t.Fatalf("artist id=%v，\"0\" 应保留 Some(0)", got.Artists)
		}
		if got.Exclusive == nil || *got.Exclusive || got.Published == nil || *got.Published {
			t.Fatalf("0 flag 应为 Some(false): exclusive=%v published=%v", got.Exclusive, got.Published)
		}
	})

	t.Run("invalid_ids_are_none", func(t *testing.T) {
		raw := []byte(`{"status":1,"error_code":0,"data":[{
			"album_id":"abc","authors":[{"author_id":"-1","author_name":"A"}]}]}`)
		got, err := Convert(raw)
		if err != nil || got == nil {
			t.Fatalf("convert: %+v %v", got, err)
		}
		if got.ID != nil {
			t.Fatalf("非法 album id 应为 None: %v", *got.ID)
		}
		if len(got.Artists) != 1 || got.Artists[0].ID != nil {
			t.Fatalf("非法 author id 应为 None: %+v", got.Artists)
		}
	})

	t.Run("flag_one_true_and_other_none", func(t *testing.T) {
		raw := []byte(`{"status":1,"error_code":0,"data":[{
			"album_id":"1","exclusive":"1","is_publish":"2"}]}`)
		got, err := Convert(raw)
		if err != nil || got == nil {
			t.Fatalf("convert: %+v %v", got, err)
		}
		if got.Exclusive == nil || !*got.Exclusive {
			t.Fatalf("exclusive \"1\" 应为 Some(true)，得 %v", got.Exclusive)
		}
		if got.Published != nil {
			t.Fatalf("published \"2\" 应为 None，得 %v", *got.Published)
		}
	})

	t.Run("leading_plus_accepted", func(t *testing.T) {
		raw := []byte(`{"status":1,"error_code":0,"data":[{
			"album_id":"+7","authors":[{"author_id":"+8","author_name":"A"}],
			"heat":"+9","quality":"+10","exclusive":"+1"}]}`)
		got, err := Convert(raw)
		if err != nil || got == nil {
			t.Fatalf("convert: %+v %v", got, err)
		}
		if got.ID == nil || *got.ID != 7 {
			t.Fatalf("album id=%v，前导 + 应接受", got.ID)
		}
		if len(got.Artists) != 1 || got.Artists[0].ID == nil || *got.Artists[0].ID != 8 {
			t.Fatalf("author id=%v，前导 + 应接受", got.Artists)
		}
		if got.Heat == nil || *got.Heat != 9 || got.Quality == nil || *got.Quality != 10 {
			t.Fatalf("heat/quality=%v/%v，前导 + 应接受", got.Heat, got.Quality)
		}
		if got.Exclusive == nil || !*got.Exclusive {
			t.Fatalf("exclusive=%v，\"+1\" 应为 Some(true)", got.Exclusive)
		}
	})

	t.Run("negative_flag_is_none", func(t *testing.T) {
		raw := []byte(`{"status":1,"error_code":0,"data":[{"album_id":"1","exclusive":"-1"}]}`)
		got, err := Convert(raw)
		if err != nil || got == nil {
			t.Fatalf("convert: %+v %v", got, err)
		}
		if got.Exclusive != nil {
			t.Fatalf("负数 flag 应为 None，得 %v", *got.Exclusive)
		}
	})
}
