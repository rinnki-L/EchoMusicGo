package video_privilege

import (
	"testing"
)

func TestConvertFixedVector(t *testing.T) {
	raw := []byte(`{
      "status":1,"error_code":0,
      "data":[
        {"hash":"H1","name":"同名","singer_name":"歌手","id":"9","privilege":10,"status":1,"level":2,"pay_type":3,
         "relate_goods":[{"hash":"H2","name":"相关","id":null,"extra_nested":"n"}],
         "extra_top":"t"}
      ]
    }`)
	rows, err := Convert(raw)
	if err != nil {
		t.Fatalf("Convert 意外错误: %v", err)
	}
	if len(rows) != 1 {
		t.Fatalf("行数=%d", len(rows))
	}
	r := rows[0]
	if r.Hash != "H1" || r.Name != "同名" || r.SingerName != "歌手" {
		t.Errorf("基础字段=%+v", r)
	}
	if r.ID == nil || *r.ID != 9 || r.Privilege == nil || *r.Privilege != 10 ||
		r.Status == nil || *r.Status != 1 || r.Level == nil || *r.Level != 2 || r.PayType == nil || *r.PayType != 3 {
		t.Errorf("可选字段=%+v", r)
	}
	if len(r.RelateGoods) != 1 || r.RelateGoods[0].Hash != "H2" || r.RelateGoods[0].ID != nil {
		t.Errorf("relate_goods=%+v", r.RelateGoods)
	}
	if _, ok := r.RelateGoods[0].Extension["extra_nested"]; !ok {
		t.Errorf("嵌套扩展键未保留")
	}
	if _, ok := r.Extension["extra_top"]; !ok {
		t.Errorf("顶层扩展键未保留")
	}
}

func TestConvertErrorsAndEmpty(t *testing.T) {
	for _, raw := range []string{
		`{"status":1,"error_code":0}`,
		`{"status":1,"error_code":0,"data":null}`,
		`{"status":1,"error_code":0,"data":{}}`,
	} {
		rows, err := Convert([]byte(raw))
		if err != nil || len(rows) != 0 {
			t.Fatalf("raw=%s rows=%v err=%v", raw, rows, err)
		}
	}
	for _, raw := range []string{
		`{"status":2,"error_code":35002,"data":[]}`,
		`{"status":1,"error_code":0,"data":"x"}`,
		`{"status":1,"error_code":0,"data":[1]}`,
	} {
		if _, err := Convert([]byte(raw)); err == nil {
			t.Fatalf("raw=%s 期望错误", raw)
		}
	}
}
