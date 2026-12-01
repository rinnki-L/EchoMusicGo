package login_device

import (
	"testing"

	"probe/apierr"
)

// sample 自造样本（上游 fixture 不入库）：三台设备，当前设备活跃时间最早，
// 另一台时间更近，第三台缺 t（None 应排最后）。
const sample = `{"status":1,"error_code":0,"data":{"li":[
 {"ver":11440,"mid":"mid-current","mt":"fp-current","login_type":1,"new":1760000000,"loc":"广东 深圳","t":1759000000,"app":"Android","appid":1005,"dev":"Pixel"},
 {"ver":11440,"mid":"mid-newer","mt":"fp-newer","login_type":-1,"new":1761000000,"loc":"北京","t":1760500000,"app":"iPhone","appid":1002,"dev":"iPhone 15"},
 {"mid":"mid-unknown","mt":"","loc":"","app":"","dev":""}
]}}`

func TestConvertMapsRowsAndSortsCurrentFirst(t *testing.T) {
	devices, apiErr := Convert([]byte(sample), "mid-current")
	if apiErr != nil {
		t.Fatal(apiErr)
	}
	if len(devices) != 3 {
		t.Fatalf("devices=%d", len(devices))
	}
	// 当前设备排第一，其次按 t 降序，缺 t 的最后。
	if devices[0].ID != "mid-current" || !devices[0].Current {
		t.Fatalf("当前设备应排第一: %+v", devices[0])
	}
	if devices[1].ID != "mid-newer" || devices[1].Current {
		t.Fatalf("第二台应是非当前设备: %+v", devices[1])
	}
	if devices[2].ID != "mid-unknown" {
		t.Fatalf("缺活跃时间的设备应排最后: %+v", devices[2])
	}

	current := devices[0]
	if current.TransportFingerprint != "fp-current" || current.Model != "Pixel" ||
		current.Platform != "Android" || current.Location != "广东 深圳" {
		t.Fatalf("字段映射不符: %+v", current)
	}
	if current.LoginType == nil || *current.LoginType != 1 {
		t.Fatalf("login_type=%v", current.LoginType)
	}
	if current.AppID == nil || *current.AppID != 1005 {
		t.Fatalf("app_id=%v", current.AppID)
	}
	if current.ClientVersion == nil || *current.ClientVersion != 11440 {
		t.Fatalf("client_version=%v", current.ClientVersion)
	}
	if current.ActiveAtSeconds == nil || *current.ActiveAtSeconds != 1759000000 {
		t.Fatalf("active_at_seconds=%v", current.ActiveAtSeconds)
	}
	if current.NewAtSeconds == nil || *current.NewAtSeconds != 1760000000 {
		t.Fatalf("new_at_seconds=%v", current.NewAtSeconds)
	}
	// 可空字段缺失 → nil（0 与「未知」必须区分）。
	unknown := devices[2]
	if unknown.LoginType != nil || unknown.AppID != nil || unknown.ClientVersion != nil ||
		unknown.ActiveAtSeconds != nil || unknown.NewAtSeconds != nil {
		t.Fatalf("缺失的可选字段应为 nil: %+v", unknown)
	}
}

func TestConvertEmptyOrAbsentList(t *testing.T) {
	for _, payload := range []string{
		`{"status":1,"error_code":0,"data":{}}`,
		`{"status":1,"error_code":0,"data":{"li":null}}`,
		`{"status":1,"error_code":0,"data":{"li":{}}}`,
		`{"status":1,"error_code":0,"data":{"li":[]}}`,
	} {
		devices, apiErr := Convert([]byte(payload), "mid")
		if apiErr != nil {
			t.Fatalf("%s: %v", payload, apiErr)
		}
		if len(devices) != 0 {
			t.Fatalf("%s: devices=%d", payload, len(devices))
		}
	}
}

func TestConvertAuthFailure20018(t *testing.T) {
	for _, payload := range []string{
		`{"status":0,"error_code":20018,"data":null}`,
		`{"status":1,"error_code":20018}`,
	} {
		_, apiErr := Convert([]byte(payload), "mid")
		if apiErr == nil || apiErr.Kind != apierr.KindAuthentication ||
			apiErr.Code == nil || *apiErr.Code != 20018 {
			t.Fatalf("%s 应 authentication(20018): %v", payload, apiErr)
		}
	}
}

func TestConvertBusinessFailure(t *testing.T) {
	_, apiErr := Convert([]byte(`{"status":0,"error_code":30001,"data":null}`), "mid")
	if apiErr == nil || apiErr.Kind != apierr.KindBusiness ||
		apiErr.Code == nil || *apiErr.Code != 30001 {
		t.Fatalf("30001 应 business: %v", apiErr)
	}
}

func TestConvertMalformedSuccessData(t *testing.T) {
	for _, payload := range []string{
		`{"status":1,"error_code":0}`,
		`{"status":1,"error_code":0,"data":null}`,
		`{"status":1,"error_code":0,"data":[]}`,
		`{"status":1,"error_code":0,"data":"devices"}`,
		`{"status":1,"error_code":0,"data":{"li":"invalid"}}`,
		`{"status":1,"error_code":0,"data":{"li":5}}`,
		`{"status":1,"error_code":0,"data":{"li":[null]}}`,
		`{"status":1,"error_code":0,"data":{"li":["row"]}}`,
		`{"status":1}`,
		`{"error_code":0,"data":{}}`,
	} {
		if _, apiErr := Convert([]byte(payload), "mid"); apiErr == nil ||
			apiErr.Kind != apierr.KindDecode {
			t.Fatalf("%s 应 decode: %v", payload, apiErr)
		}
	}
}

func TestConvertTolerantTextAndOptional(t *testing.T) {
	// 文本字段上游走 response::text：数字转精确文本，坏值落空串；
	// 可选数值坏值落 nil。
	payload := `{"status":1,"error_code":0,"data":{"li":[
	 {"mid":9007199254740993,"mt":{},"loc":[],"app":null,"dev":7,"ver":"11440","appid":"unknown"}
	]}}`
	devices, apiErr := Convert([]byte(payload), "x")
	if apiErr != nil {
		t.Fatal(apiErr)
	}
	if len(devices) != 1 {
		t.Fatalf("devices=%d", len(devices))
	}
	got := devices[0]
	if got.ID != "9007199254740993" {
		t.Fatalf("数字 mid 应按精确十进制保留: %q", got.ID)
	}
	if got.TransportFingerprint != "" || got.Location != "" || got.Platform != "" {
		t.Fatalf("坏文本应为空串: %+v", got)
	}
	if got.Model != "7" {
		t.Fatalf("数字 dev 应转为文本: %q", got.Model)
	}
	if got.ClientVersion == nil || *got.ClientVersion != 11440 {
		t.Fatalf("字符串数字 client_version=%v", got.ClientVersion)
	}
	if got.AppID != nil {
		t.Fatalf("不可解析 app_id 应为 nil: %v", *got.AppID)
	}
}

func TestConvertUint32OverflowIsAnError(t *testing.T) {
	// 仓库统一纪律（02-endpoint-template §5.4 / LESSON）：越界数字必须报错，
	// 即使上游 optional 在这种情况下会落 None。
	payload := `{"status":1,"error_code":0,"data":{"li":[{"mid":"m","appid":4294967296}]}}`
	if _, apiErr := Convert([]byte(payload), "m"); apiErr == nil ||
		apiErr.Kind != apierr.KindDecode {
		t.Fatalf("越界 appid 应 decode: %v", apiErr)
	}
}

func TestConvertCurrentDeviceUnknownMID(t *testing.T) {
	// current_mid 不在列表里：没有行被标记为当前设备，但顺序仍按活跃时间。
	devices, apiErr := Convert([]byte(sample), "not-listed")
	if apiErr != nil {
		t.Fatal(apiErr)
	}
	for _, device := range devices {
		if device.Current {
			t.Fatalf("不应有当前设备: %+v", device)
		}
	}
	if devices[0].ID != "mid-newer" {
		t.Fatalf("应按活跃时间排序: %+v", devices[0])
	}
}
