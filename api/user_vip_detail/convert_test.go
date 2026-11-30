package user_vip_detail

import (
	"strings"
	"testing"

	"probe/apierr"
)

const successEnvelope = `{
	"status": 1,
	"error_code": 0,
	"data": {
		"userid": 900000,
		"vip_type": 0,
		"user_type": 1,
		"svip_level": 4,
		"svip_score": 11238,
		"user_y_type": 13,
		"vip_begin_time": "2020-01-01 00:00:00",
		"su_vip_begin_time": "",
		"vip_end_time": "2030-12-31 23:59:59",
		"su_vip_end_time": "",
		"unknown_field": "keep",
		"busi_vip": [
			{
				"is_vip": 1,
				"product_type": "svip",
				"is_paid_vip": 1,
				"y_type": 0,
				"vip_limit_quota": {"total": 500, "paid_vip_expire_time": "2031-01-01"},
				"busi_type": "concept",
				"vip_begin_time": "2020-01-02 01:02:03",
				"vip_end_time": "2030-01-02 01:02:03",
				"extra_product": 7
			},
			{
				"is_vip": 0,
				"product_type": "tvip",
				"is_paid_vip": 0,
				"y_type": 1,
				"vip_limit_quota": {},
				"busi_type": "concept",
				"vip_end_time": "2029-05-06 07:08:09"
			}
		]
	}
}`

func TestConvertSuccess(t *testing.T) {
	got, err := Convert([]byte(successEnvelope))
	if err != nil {
		t.Fatalf("Convert 失败: %v", err)
	}
	if got.UserID == nil || *got.UserID != 900000 {
		t.Errorf("user_id=%v", got.UserID)
	}
	if got.VipTypeCode == nil || *got.VipTypeCode != 0 {
		t.Errorf("vip_type_code=%v", got.VipTypeCode)
	}
	if got.MembershipGrade == nil || *got.MembershipGrade != 4 {
		t.Errorf("membership_grade=%v", got.MembershipGrade)
	}
	if got.MembershipScore == nil || *got.MembershipScore != 11238 {
		t.Errorf("membership_score=%v", got.MembershipScore)
	}
	if got.AnnualTypeCode == nil || *got.AnnualTypeCode != 13 {
		t.Errorf("annual_type_code=%v", got.AnnualTypeCode)
	}
	if got.DeluxeBeginsAt == nil || *got.DeluxeBeginsAt != "2020-01-01T00:00:00" {
		t.Errorf("deluxe_begins_at=%v", got.DeluxeBeginsAt)
	}
	if got.SuperBeginsAt != nil || got.SuperExpiresAt != nil {
		t.Errorf("空日期应为 nil: %v / %v", got.SuperBeginsAt, got.SuperExpiresAt)
	}
	if got.DeluxeExpiresAt == nil || *got.DeluxeExpiresAt != "2030-12-31T23:59:59" {
		t.Errorf("deluxe_expires_at=%v", got.DeluxeExpiresAt)
	}
	if len(got.Products) != 2 {
		t.Fatalf("products count=%d, want 2", len(got.Products))
	}
	p0 := got.Products[0]
	if p0.Active == nil || !*p0.Active || p0.ActiveCode == nil || *p0.ActiveCode != 1 {
		t.Errorf("product0 active=%v code=%v", p0.Active, p0.ActiveCode)
	}
	if p0.Paid == nil || !*p0.Paid || p0.PaidCode == nil || *p0.PaidCode != 1 {
		t.Errorf("product0 paid=%v code=%v", p0.Paid, p0.PaidCode)
	}
	if p0.YearCode == nil || *p0.YearCode != 0 || p0.DailyQuota == nil || *p0.DailyQuota != 500 {
		t.Errorf("product0 year/quota=%v/%v", p0.YearCode, p0.DailyQuota)
	}
	if p0.Product != "svip" || p0.Business != "concept" {
		t.Errorf("product0 product/business=%q/%q", p0.Product, p0.Business)
	}
	if p0.ExpiresAt == nil || *p0.ExpiresAt != "2030-01-02T01:02:03" {
		t.Errorf("product0 expires_at=%v", p0.ExpiresAt)
	}
	if len(p0.QuotaExtension) != 1 || string(p0.QuotaExtension["paid_vip_expire_time"]) != `"2031-01-01"` {
		t.Errorf("quota_extension=%v", p0.QuotaExtension)
	}
	if len(p0.Extension) != 1 || string(p0.Extension["extra_product"]) != "7" {
		t.Errorf("extension=%v", p0.Extension)
	}
	if len(got.Extension) != 1 || string(got.Extension["unknown_field"]) != `"keep"` {
		t.Errorf("top extension=%v", got.Extension)
	}
	p1 := got.Products[1]
	if p1.Active == nil || *p1.Active || p1.Paid == nil || *p1.Paid {
		t.Errorf("product1 active/paid should be false: %+v", p1)
	}
	if p1.DailyQuota != nil {
		t.Errorf("product1 quota should be nil (quota {}): %v", p1.DailyQuota)
	}
}

func TestConvertInvalidCodeAndDateStillOK(t *testing.T) {
	// 对齐 contracts.rs:1573-1585：非法 is_vip=2 → ok；非法日期仍 ok。
	invalidCode := strings.Replace(successEnvelope, `"is_vip": 1`, `"is_vip": 2`, 1)
	got, err := Convert([]byte(invalidCode))
	if err != nil {
		t.Fatalf("is_vip=2 期望 ok，实际 %v", err)
	}
	if got.Products[0].Active != nil {
		t.Errorf("is_vip=2 的 active 应为 nil, got %v", *got.Products[0].Active)
	}
	if got.Products[0].ActiveCode == nil || *got.Products[0].ActiveCode != 2 {
		t.Errorf("active_code=%v", got.Products[0].ActiveCode)
	}
	for _, date := range []string{"2030-02-29 00:00:00", "2030-04-31 00:00:00", "2030-01-01 24:00:00"} {
		raw := strings.Replace(successEnvelope, `"vip_end_time": "2030-12-31 23:59:59"`, `"vip_end_time": "`+date+`"`, 1)
		if _, err := Convert([]byte(raw)); err != nil {
			t.Errorf("非法日期 %q 期望 ok，实际 %v", date, err)
		}
	}
}

func TestConvertUnknownCodesYieldNilBool(t *testing.T) {
	raw := strings.Replace(successEnvelope, `"is_paid_vip": 1`, `"is_paid_vip": 2`, 1)
	got, err := Convert([]byte(raw))
	if err != nil {
		t.Fatalf("Convert 失败: %v", err)
	}
	if got.Products[0].Paid != nil {
		t.Errorf("paid code=2 应得 nil, got %v", got.Products[0].Paid)
	}
	if got.Products[0].PaidCode == nil || *got.Products[0].PaidCode != 2 {
		t.Errorf("paid_code=%v", got.Products[0].PaidCode)
	}
}

func TestConvertNumericStrings(t *testing.T) {
	raw := strings.Replace(successEnvelope, `"svip_score": 11238`, `"svip_score": "11238"`, 1)
	got, err := Convert([]byte(raw))
	if err != nil {
		t.Fatalf("Convert 失败: %v", err)
	}
	if got.MembershipScore == nil || *got.MembershipScore != 11238 {
		t.Errorf("membership_score=%v", got.MembershipScore)
	}
}

func TestConvertNullDataAndMissingFields(t *testing.T) {
	got, err := Convert([]byte(`{"status":1,"error_code":0,"data":{}}`))
	if err != nil {
		t.Fatalf("Convert 失败: %v", err)
	}
	if got.UserID != nil || len(got.Products) != 0 {
		t.Errorf("空 data 应得零值: %+v", got)
	}
	// 移除 svip_level / svip_score → nil（对齐 contracts.rs 的 unknown 断言）。
	raw := strings.Replace(successEnvelope, `"svip_level": 4,`, "", 1)
	raw = strings.Replace(raw, `"svip_score": 11238,`, "", 1)
	got, err = Convert([]byte(raw))
	if err != nil {
		t.Fatalf("Convert 失败: %v", err)
	}
	if got.MembershipGrade != nil || got.MembershipScore != nil {
		t.Errorf("缺字段应为 nil: %v / %v", got.MembershipGrade, got.MembershipScore)
	}
}

func TestConvertBusinessAndDecodeErrors(t *testing.T) {
	_, err := Convert([]byte(`{"status":0,"error_code":54321,"data":{}}`))
	if err == nil {
		t.Fatal("期望业务错误")
	}
	apiErr, ok := err.(*apierr.ApiError)
	if !ok || apiErr.Kind != apierr.KindBusiness || apiErr.Code == nil || *apiErr.Code != 54321 {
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

func TestExpiry(t *testing.T) {
	if got := expiry(""); got != nil {
		t.Errorf("空串应为 nil, got %v", *got)
	}
	cases := map[string]string{
		"2030-01-01 00:00:00":  "2030-01-01T00:00:00",
		"2030-02-29 00:00:00":  "2030-02-29T00:00:00",  // 非法日历仍 ok
		"2030-01-01T00:00:00":  "2030-01-01T00:00:00",  // 已是 T 不变
		"short":                "short",                // 不足 11 位不变
		"2030-01-01  00:00:00": "2030-01-01T 00:00:00", // 第 10 位空格换 T（严格按位置，不校验后续）
	}
	for in, want := range cases {
		got := expiry(in)
		if got == nil || *got != want {
			t.Errorf("expiry(%q)=%v, want %q", in, got, want)
		}
	}
}
