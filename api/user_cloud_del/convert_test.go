package user_cloud_del

import (
	"testing"

	"probe/apierr"
)

func TestConvertCounters(t *testing.T) {
	raw := []byte(`{"status":1,"error_code":0,"data":{"list_count":"2","list_ver":7,"used_size":100,"availble_size":"900","max_size":1000,"user_type":1,"type_size":{"mp3":5}}}`)
	result, apiErr := convert(raw)
	if apiErr != nil {
		t.Fatal(apiErr)
	}
	c := result.Counters
	if c.ListCount == nil || *c.ListCount != 2 || c.ListRevision == nil || *c.ListRevision != 7 {
		t.Fatalf("counters=%+v", c)
	}
	if c.AvailableBytes == nil || *c.AvailableBytes != 900 {
		t.Fatalf("availble_size=%v", c.AvailableBytes)
	}
	if c.TypeSize == nil || (*c.TypeSize)["mp3"] == nil || *(*c.TypeSize)["mp3"] != 5 {
		t.Fatalf("type_size=%v", c.TypeSize)
	}
}

func TestConvertAuthAndBusiness(t *testing.T) {
	_, apiErr := convert([]byte(`{"status":0,"error_code":20017}`))
	if apiErr == nil || apiErr.Kind != apierr.KindAuthentication || apiErr.Code == nil || *apiErr.Code != 20017 {
		t.Fatalf("应 authentication(20017): %v", apiErr)
	}
	_, apiErr = convert([]byte(`{"status":0,"error_code":20001,"msg":"x"}`))
	if apiErr == nil || apiErr.Kind != apierr.KindBusiness || apiErr.Code == nil || *apiErr.Code != 20001 {
		t.Fatalf("应 business(20001): %v", apiErr)
	}
}

func TestConvertNullDataIsDecode(t *testing.T) {
	// 成功但 data 为 null：from_value::<Data> 失败 → decode。
	_, apiErr := convert([]byte(`{"status":1,"error_code":0,"data":null}`))
	if apiErr == nil || apiErr.Kind != apierr.KindDecode {
		t.Fatalf("应 decode: %v", apiErr)
	}
	// data 缺失同样 decode。
	_, apiErr = convert([]byte(`{"status":1,"error_code":0}`))
	if apiErr == nil || apiErr.Kind != apierr.KindDecode {
		t.Fatalf("缺 data 应 decode: %v", apiErr)
	}
}
