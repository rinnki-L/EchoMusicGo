package user_grade_progress

import "testing"

func TestConvertDelegatesAndPropagatesErrors(t *testing.T) {
	got, err := Convert([]byte(`{"status":1,"error_code":0,"data":{"p_grade":6,"d_sec":60}}`))
	if err != nil {
		t.Fatalf("Convert: %v", err)
	}
	if got.Grade == nil || *got.Grade != 6 || got.ListeningSeconds == nil || *got.ListeningSeconds != 60 {
		t.Fatalf("字段不符: %+v", got)
	}
	if _, err := Convert([]byte(`{"status":0,"error_code":35005,"data":{}}`)); err == nil {
		t.Fatal("业务错误应透传")
	}
	if _, err := Convert([]byte(`{"status":1,"error_code":0,"data":{"p_grade":true}}`)); err != nil {
		t.Fatal("坏值字段应为 nil 而非整条失败")
	}
}
