package user_batch_union_vipinfo

import (
	"encoding/json"
	"sort"

	"probe/apierr"
	"probe/domain/jsonutil"
)

// Convert 是纯函数：原始响应 → []AuthorProducts。
// 对齐 6635fda 版 user_batch_union_vipinfo.rs:58-81：
// status/error_code 校验 → busi_vip 逐用户映射 → DTO 新字段名。
func Convert(raw []byte) ([]AuthorProducts, error) {
	var env jsonutil.Envelope[json.RawMessage]
	if err := jsonutil.Decode(raw, &env); err != nil {
		return nil, apierr.Decode()
	}
	if failure := apierr.Success(env.Status, env.ErrorCode); failure != nil {
		return nil, failure
	}
	root, err := jsonutil.Parse(env.Data)
	if err != nil {
		return nil, apierr.Decode()
	}
	obj, ok := root.(map[string]any)
	if !ok {
		return nil, apierr.Decode()
	}
	var d wireData
	if err := jsonutil.FromValue(obj, &d); err != nil {
		return nil, apierr.Decode()
	}
	rawVIP, _ := obj["busi_vip"].(map[string]any)

	// 上游 BTreeMap 按 key 字节序迭代；Go map 无序，显式排序保持一致。
	ids := make([]string, 0, len(d.BusiVIP))
	for id := range d.BusiVIP {
		ids = append(ids, id)
	}
	sort.Strings(ids)

	out := make([]AuthorProducts, 0, len(ids))
	for _, id := range ids {
		items := d.BusiVIP[id]
		rawItems, _ := rawVIP[id].([]any)
		products := make([]Membership, 0, len(items))
		for i, item := range items {
			productMap, _ := rawMapAt(rawItems, i)
			products = append(products, Membership{
				Business:   item.BusiType,
				Product:    item.ProductType,
				ActiveCode: item.IsVIP,
				Active:     codeBool(item.IsVIP),
				PaidCode:   item.IsPaidVIP,
				Paid:       codeBool(item.IsPaidVIP),
				YearCode:   item.YType,
				Extension:  extension(productMap, productKnownKeys),
			})
		}
		out = append(out, AuthorProducts{UserID: id, Products: products})
	}
	return out, nil
}

// codeBool 对齐上游 util::numeric::boolean：0→false，1→true，其它（含未知码 99）→nil。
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

func rawMapAt(arr []any, i int) (map[string]any, bool) {
	if i >= len(arr) {
		return nil, false
	}
	m, ok := arr[i].(map[string]any)
	return m, ok
}

// extension 收集 flatten 的未知字段，保持原始 JSON 值（json.Number 原样保留）。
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
