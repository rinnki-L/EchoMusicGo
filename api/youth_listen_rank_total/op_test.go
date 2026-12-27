package youth_listen_rank_total

import "testing"

func TestConvertTotal(t *testing.T) {
	total, err := Convert([]byte(`{"status":1,"error_code":0,"data":{"listen_total":123,"cover":"https://img/c.jpg"}}`))
	if err != nil {
		t.Fatalf("convert: %v", err)
	}
	if total.ListenTotal == nil || *total.ListenTotal != 123 || total.Cover != "https://img/c.jpg" {
		t.Fatalf("total=%+v", total)
	}
}

func TestConvertBusinessFailure(t *testing.T) {
	if _, err := Convert([]byte(`{"status":0,"error_code":7}`)); err == nil || err.Code == nil || *err.Code != 7 {
		t.Fatalf("want business 7, got %+v", err)
	}
}
