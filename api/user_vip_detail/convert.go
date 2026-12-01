package user_vip_detail

import (
	"encoding/json"

	"probe/apierr"
	"probe/domain/jsonutil"
)

var (
	dataKnownKeys = []string{
		"userid", "vip_type", "user_type", "svip_level", "svip_score", "user_y_type",
		"vip_begin_time", "su_vip_begin_time", "vip_end_time", "su_vip_end_time", "busi_vip",
	}
	businessKnownKeys = []string{
		"is_vip", "product_type", "is_paid_vip", "y_type", "vip_limit_quota",
		"busi_type", "vip_begin_time", "vip_end_time",
	}
	quotaKnownKeys = []string{"total"}
)

// Convert 是纯函数：原始响应 → Memberships DTO。
// 对齐 user_vip_detail.rs:99-139。
func Convert(raw []byte) (*Memberships, error) {
	var env jsonutil.Envelope[json.RawMessage]
	if err := jsonutil.Decode(raw, &env); err != nil {
		return nil, apierr.Decode()
	}
	if failure := apierr.Success(env.Status, env.ErrorCode); failure != nil {
		return nil, failure
	}
	if len(env.Data) == 0 {
		return nil, apierr.Decode()
	}
	return fromValue(json.RawMessage(env.Data))
}

// FromValue 把一个 vipinfo 对象解码成 Memberships，供 youth_listen_level_rank
// 等端点复用其内嵌 vipinfo（上游 user_vip_detail::from_value 的同一语义）。
func FromValue(raw json.RawMessage) (*Memberships, error) { return fromValue(raw) }

func fromValue(raw json.RawMessage) (*Memberships, error) {
	obj, err := jsonutil.Parse(raw)
	if err != nil {
		return nil, apierr.Decode()
	}
	m, ok := obj.(map[string]any)
	if !ok {
		return nil, apierr.Decode()
	}
	var d wireData
	if err := jsonutil.FromValue(m, &d); err != nil {
		return nil, apierr.Decode()
	}

	products := make([]MembershipProduct, 0, len(d.BusiVIP))
	rawBusi, _ := m["busi_vip"].([]any)
	for i, v := range d.BusiVIP {
		rawMap, _ := rawBusiAt(rawBusi, i)
		quotaExt := map[string]json.RawMessage{}
		if quotaObj := nestedMap(rawMap, "vip_limit_quota"); quotaObj != nil {
			quotaExt = extension(quotaObj, quotaKnownKeys)
		}
		products = append(products, MembershipProduct{
			Active:         codeBool(v.IsVIP),
			ActiveCode:     v.IsVIP,
			Paid:           codeBool(v.IsPaidVIP),
			PaidCode:       v.IsPaidVIP,
			YearCode:       v.YType,
			DailyQuota:     v.VipLimitQuota.Total,
			QuotaExtension: quotaExt,
			Extension:      extension(rawMap, businessKnownKeys),
			Product:        v.ProductType,
			Business:       v.BusiType,
			BeginsAt:       expiry(v.VipBeginTime),
			ExpiresAt:      expiry(v.VipEndTime),
		})
	}

	return &Memberships{
		UserID:          d.UserID,
		VipTypeCode:     d.VipType,
		UserTypeCode:    d.UserType,
		MembershipGrade: d.SVipLevel,
		MembershipScore: d.SVipScore,
		AnnualTypeCode:  d.UserYType,
		Extension:       extension(m, dataKnownKeys),
		DeluxeBeginsAt:  expiry(d.VipBeginTime),
		SuperBeginsAt:   expiry(d.SuVipBeginTime),
		DeluxeExpiresAt: expiry(d.VipEndTime),
		SuperExpiresAt:  expiry(d.SuVipEndTime),
		Products:        products,
	}, nil
}

// codeBool 对齐上游 util::numeric::boolean：0→false, 1→true, 其他→nil。
func codeBool(v *uint32) *bool {
	if v == nil {
		return nil
	}
	switch *v {
	case 0:
		b := false
		return &b
	case 1:
		b := true
		return &b
	default:
		return nil
	}
}

// expiry 对齐 user_vip_detail.rs:140-149：
// 空串 → nil；否则把第 10 位（0-based）空格换 T，不校验日历、不追究时区。
func expiry(value string) *string {
	if value == "" {
		return nil
	}
	iso := []byte(value)
	// 非 ascii 时不替换（对齐 Rust value.is_ascii() 判定）。
	if isASCII(iso) && len(iso) > 10 && iso[10] == ' ' {
		iso[10] = 'T'
	}
	out := string(iso)
	return &out
}

func isASCII(b []byte) bool {
	for _, c := range b {
		if c >= 0x80 {
			return false
		}
	}
	return true
}

func rawBusiAt(arr []any, i int) (map[string]any, bool) {
	if i >= len(arr) {
		return nil, false
	}
	m, ok := arr[i].(map[string]any)
	return m, ok
}

func nestedMap(parent map[string]any, key string) map[string]any {
	if parent == nil {
		return nil
	}
	m, _ := parent[key].(map[string]any)
	return m
}

// extension 收集已知字段之外的键，保持原始 JSON 值（数字用 json.Number 原样保留）。
func extension(obj map[string]any, known []string) map[string]json.RawMessage {
	out := map[string]json.RawMessage{}
	for key, value := range obj {
		if contains(known, key) {
			continue
		}
		encoded, err := json.Marshal(value)
		if err != nil {
			continue
		}
		out[key] = encoded
	}
	return out
}

func contains(list []string, needle string) bool {
	for _, item := range list {
		if item == needle {
			return true
		}
	}
	return false
}
