package user_detail

import (
	"strings"
	"testing"

	"probe/api/userkit"
	"probe/apierr"
)

const successEnvelope = `{
	"status": 1,
	"error_code": 0,
	"data": {
		"nickname": "测试用户",
		"pic": "https://example.com/avatar.png",
		"gender": 2,
		"vip_type": 0,
		"follows": 10,
		"fans": "20",
		"descri": "你好",
		"friends": 3,
		"p_grade": 5,
		"duration": 999,
		"hvisitors": 9,
		"rtime": 1742865589,
		"province": "广东",
		"city": "广州",
		"loc": "",
		"birthday": "2000-01-01",
		"kq_talent": 0,
		"actor_status": 0,
		"biz_status": 0,
		"tme_star_status": 0,
		"singer_status": 0,
		"is_star": 0,
		"auth_info": " 音乐人， 摇滚；旅行",
		"auth_info_talent": "达人、达人,",
		"auth_info_singer": "歌手;歌手；歌手"
	}
}`

func TestConvertSuccess(t *testing.T) {
	p, err := Convert([]byte(successEnvelope), 900000)
	if err != nil {
		t.Fatalf("Convert 失败: %v", err)
	}
	if p.ID != 900000 {
		t.Errorf("ID=%d, want 900000", p.ID)
	}
	if p.Nickname != "测试用户" || p.AvatarURL != "https://example.com/avatar.png" {
		t.Errorf("nickname/avatar=%q/%q", p.Nickname, p.AvatarURL)
	}
	if p.Gender == nil || *p.Gender != 2 {
		t.Errorf("gender=%v, want 2", p.Gender)
	}
	if p.Fans == nil || *p.Fans != 20 {
		t.Errorf("fans=%v, want 20（数字字符串精确解码）", p.Fans)
	}
	if p.Visitors == nil || *p.Visitors != 9 {
		t.Errorf("visitors=%v, want 9", p.Visitors)
	}
	if p.RegisteredAtSeconds == nil || *p.RegisteredAtSeconds != 1742865589 {
		t.Errorf("registered_at=%v", p.RegisteredAtSeconds)
	}
	if p.IPLocation != "" {
		t.Errorf("ip_location=%q, want empty（loc 与 province/city 分离）", p.IPLocation)
	}
	if p.Identity.TalentBits == nil || *p.Identity.TalentBits != 0 {
		t.Errorf("talent_bits=%v, want 0", p.Identity.TalentBits)
	}
	if p.Identity.Singer || p.Identity.Actor || p.Identity.Star || p.Identity.Business {
		t.Errorf("all identity flags should be false when codes are 0: %+v", p.Identity)
	}
	if got := p.Identity.Authorizations; len(got) != 3 || got[0] != "音乐人" || got[1] != "摇滚" || got[2] != "旅行" {
		t.Errorf("authorizations=%v", got)
	}
	if got := p.Identity.TalentAuthorizations; len(got) != 1 || got[0] != "达人" {
		t.Errorf("talent_authorizations=%v", got)
	}
	if got := p.Identity.SingerAuthorizations; len(got) != 1 || got[0] != "歌手" {
		t.Errorf("singer_authorizations=%v", got)
	}
}

func TestConvertNumericStringHVisitors(t *testing.T) {
	// 对齐 contracts.rs:1302-1309：hvisitors="9" 必须精确解码为 Some(9)。
	raw := strings.Replace(successEnvelope, `"hvisitors": 9`, `"hvisitors": "9"`, 1)
	p, err := Convert([]byte(raw), 900000)
	if err != nil {
		t.Fatalf("Convert 失败: %v", err)
	}
	if p.Visitors == nil || *p.Visitors != 9 {
		t.Errorf("visitors=%v, want 9", p.Visitors)
	}
}

func TestConvertTalentBitsTolerance(t *testing.T) {
	// 对齐 contracts.rs:1805-1835：字符串 "0" → Some(0)，缺失 → nil。
	tests := []struct {
		name string
		raw  string
		want *uint32
	}{
		{"string zero", strings.Replace(successEnvelope, `"kq_talent": 0`, `"kq_talent": "0"`, 1), uint32Ptr(0)},
		{"missing", strings.Replace(successEnvelope, `"kq_talent": 0,`, "", 1), nil},
		{"null", strings.Replace(successEnvelope, `"kq_talent": 0`, `"kq_talent": null`, 1), nil},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			p, err := Convert([]byte(tt.raw), 900000)
			if err != nil {
				t.Fatalf("Convert 失败: %v", err)
			}
			if !uint32PtrEqual(p.Identity.TalentBits, tt.want) {
				t.Errorf("talent_bits=%v, want %v", p.Identity.TalentBits, tt.want)
			}
		})
	}
}

func TestConvertInvalidTokenIsAuthentication(t *testing.T) {
	// 对齐 contracts.rs:904：status==0 && error_code==20018 且 data:null → authentication。
	raw := `{"status":0,"error_code":20018,"data":null}`
	_, err := Convert([]byte(raw), 900000)
	if err == nil {
		t.Fatal("期望错误，实际成功")
	}
	apiErr, ok := err.(*apierr.ApiError)
	if !ok {
		t.Fatalf("错误类型=%T, want *apierr.ApiError", err)
	}
	if apiErr.Kind != apierr.KindAuthentication {
		t.Errorf("kind=%s, want authentication", apiErr.Kind)
	}
	if apiErr.Code == nil || *apiErr.Code != 20018 {
		t.Errorf("code=%v, want 20018", apiErr.Code)
	}
}

func TestConvertBusinessError(t *testing.T) {
	raw := `{"status":0,"error_code":12345,"data":{}}`
	_, err := Convert([]byte(raw), 900000)
	if err == nil {
		t.Fatal("期望错误，实际成功")
	}
	apiErr, ok := err.(*apierr.ApiError)
	if !ok {
		t.Fatalf("错误类型=%T", err)
	}
	if apiErr.Kind != apierr.KindBusiness || apiErr.Code == nil || *apiErr.Code != 12345 {
		t.Errorf("unexpected error: %v", apiErr)
	}
}

func TestConvertDecodeError(t *testing.T) {
	// 信封 status/error_code 非法 → 解码错误；data 非对象时 jsonutil 按宽容规则
	// 走零值 Data（对齐 response.rs 的 display-only text 宽容语义），不算错误。
	for _, raw := range []string{
		`not json`,
		`{"error_code":0,"data":{}}`,                  // status 缺失
		`{"status":"unknown","error_code":0,"data":{}}`, // status 不可解码
	} {
		_, err := Convert([]byte(raw), 900000)
		if err == nil {
			t.Errorf("raw=%q 期望解码错误", raw)
			continue
		}
		apiErr, ok := err.(*apierr.ApiError)
		if !ok || apiErr.Kind != apierr.KindDecode {
			t.Errorf("raw=%q: got %v, want decode error", raw, err)
		}
	}
}

func TestIdentityLabels(t *testing.T) {
	// 对齐 user_info.rs:82-89 的模块单测：顺序保留、空串丢弃、去重。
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
}

func uint32Ptr(v uint32) *uint32 { return &v }

func uint32PtrEqual(a, b *uint32) bool {
	if a == nil || b == nil {
		return a == nil && b == nil
	}
	return *a == *b
}
