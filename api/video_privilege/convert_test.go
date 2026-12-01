package video_privilege

import "testing"

func TestConvertRows(t *testing.T) {
	raw := []byte(`{"status":1,"error_code":0,"data":[{"hash":"h1","name":"歌","singer_name":"手","id":7,"privilege":10,"extra":1}]}`)
	rows, err := Convert(raw)
	if err != nil {
		t.Fatal(err)
	}
	if len(rows) != 1 || rows[0].Hash != "h1" || rows[0].ID == nil || *rows[0].ID != 7 || rows[0].Privilege == nil || *rows[0].Privilege != 10 {
		t.Fatalf("rows=%+v", rows)
	}
	if _, ok := rows[0].Extension["extra"]; !ok {
		t.Fatalf("extension 未保留: %+v", rows[0].Extension)
	}
	if _, err := Convert([]byte(`{"status":0,"error_code":5}`)); err == nil {
		t.Fatal("业务失败应报错")
	}
}
