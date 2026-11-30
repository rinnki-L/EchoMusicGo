package user_info

import (
	"crypto/md5"
	"encoding/hex"
	"encoding/json"
	"strings"
	"testing"

	"probe/api/userkit"
	"probe/apierr"
	"probe/apiutil"
)

const successEnvelope = `{
	"status": 1,
	"error_code": 0,
	"data": {
		"student_status": 0,
		"student_school": "",
		"student_expire_time": "2026-01-01",
		"tags": "摇滚，旅行、摇滚; English 中文；\n  ",
		"phone": "13800000000",
		"token": "unit-test-token-plain",
		"openid": "secret-openid"
	}
}`

func TestConvertWhitelistFourFields(t *testing.T) {
	got, err := Convert([]byte(successEnvelope))
	if err != nil {
		t.Fatalf("Convert 失败: %v", err)
	}
	if got.StudentStatus == nil || *got.StudentStatus != 0 {
		t.Errorf("student_status=%v, want 0", got.StudentStatus)
	}
	if got.StudentSchool != "" {
		t.Errorf("student_school=%q", got.StudentSchool)
	}
	if got.StudentExpireTime != "2026-01-01" {
		t.Errorf("student_expire_time=%q", got.StudentExpireTime)
	}
	wantTags := []string{"摇滚", "旅行", "English 中文"}
	if len(got.Tags) != len(wantTags) {
		t.Fatalf("tags=%v, want %v", got.Tags, wantTags)
	}
	for i := range wantTags {
		if got.Tags[i] != wantTags[i] {
			t.Errorf("tags[%d]=%q, want %q", i, got.Tags[i], wantTags[i])
		}
	}
	// 对齐 contracts.rs:1534-1540：序列化只含 4 字段，无 phone/token。
	encoded, err := json.Marshal(got)
	if err != nil {
		t.Fatalf("Marshal 失败: %v", err)
	}
	var obj map[string]json.RawMessage
	if err := json.Unmarshal(encoded, &obj); err != nil {
		t.Fatalf("Unmarshal 失败: %v", err)
	}
	if len(obj) != 4 {
		t.Errorf("序列化字段数=%d, want 4: %s", len(obj), encoded)
	}
	for _, secret := range []string{"phone", "token", "openid", "unit-test-token-plain", "13800000000"} {
		if strings.Contains(string(encoded), secret) {
			t.Errorf("序列化泄露 %q: %s", secret, encoded)
		}
	}
}

func TestConvertNumericStringStudentStatus(t *testing.T) {
	raw := strings.Replace(successEnvelope, `"student_status": 0`, `"student_status": "0"`, 1)
	got, err := Convert([]byte(raw))
	if err != nil {
		t.Fatalf("Convert 失败: %v", err)
	}
	if got.StudentStatus == nil || *got.StudentStatus != 0 {
		t.Errorf("student_status=%v, want 0（数字字符串精确解码）", got.StudentStatus)
	}
}

func TestConvertMissingStudentStatus(t *testing.T) {
	// 对齐 contracts.rs:1541-1548：缺字段 → nil。
	raw := strings.Replace(successEnvelope, `"student_status": 0,`, "", 1)
	got, err := Convert([]byte(raw))
	if err != nil {
		t.Fatalf("Convert 失败: %v", err)
	}
	if got.StudentStatus != nil {
		t.Errorf("student_status=%v, want nil", got.StudentStatus)
	}
}

func TestConvertNullData(t *testing.T) {
	got, err := Convert([]byte(`{"status":1,"error_code":0,"data":null}`))
	if err != nil {
		t.Fatalf("Convert 失败: %v", err)
	}
	if got.StudentStatus != nil || got.StudentSchool != "" || len(got.Tags) != 0 {
		t.Errorf("null data 应得到零值 DTO: %+v", got)
	}
}

func TestConvertBusinessAndDecodeErrors(t *testing.T) {
	_, err := Convert([]byte(`{"status":0,"error_code":12345,"data":{}}`))
	if err == nil {
		t.Fatal("期望业务错误")
	}
	apiErr, ok := err.(*apierr.ApiError)
	if !ok || apiErr.Kind != apierr.KindBusiness || apiErr.Code == nil || *apiErr.Code != 12345 {
		t.Errorf("business err=%v", err)
	}

	_, err = Convert([]byte(`not json`))
	if err == nil {
		t.Fatal("期望解码错误")
	}
	apiErr, ok = err.(*apierr.ApiError)
	if !ok || apiErr.Kind != apierr.KindDecode {
		t.Errorf("decode err=%v", err)
	}
}

func TestIdentityLabels(t *testing.T) {
	// 对齐 user_info.rs:82-89 的模块单测。
	got := userkit.IdentityLabels(" 摇滚，旅行、摇滚; English 中文；\n  ")
	want := []string{"摇滚", "旅行", "English 中文"}
	if len(got) != len(want) {
		t.Fatalf("labels=%v, want %v", got, want)
	}
	for i := range want {
		if got[i] != want[i] {
			t.Errorf("labels[%d]=%q, want %q", i, got[i], want[i])
		}
	}
	if got := userkit.IdentityLabels(""); len(got) != 0 {
		t.Errorf("空串应得到空 slice, got %v", got)
	}
}

func TestTimestampKey(t *testing.T) {
	// 固定向量：按上游 user_info.rs:62-65 的公式 md5(secret+time) 独立计算，
	// 防止实现漂移（如误拼 3116/11440）。占位符与 apiutil 一致，运行时同值替换。
	sum := md5Sum("3116LnT6xpN3khm36zse0QzvmgTZ3waWdRSA11440" + "1700000000123")
	if got := apiutil.TimestampKey(1700000000123); got != sum {
		t.Errorf("TimestampKey=%s, want %s", got, sum)
	}
}

func md5Sum(s string) string {
	sum := md5.Sum([]byte(s))
	return hex.EncodeToString(sum[:])
}
