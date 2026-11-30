package video_barrage_send

import "testing"

func TestConvertOnlyReportsAcceptance(t *testing.T) {
	ack, err := Convert([]byte(`{"status":1,"err_code":0}`))
	if err != nil || !ack.Accepted {
		t.Fatalf("ack=%+v err=%v", ack, err)
	}
	if _, err := Convert([]byte(`{"status":0,"err_code":2}`)); err == nil {
		t.Fatal("失败态应报错")
	}
}
