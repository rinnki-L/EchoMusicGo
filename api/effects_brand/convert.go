package effects_brand

import (
	"strings"

	"probe/apierr"
	"probe/domain"
	"probe/domain/jsonutil"
)

// Brand 对齐 effects_brand.rs:59-65 的 pub struct Brand（对外 DTO）。
type Brand struct {
	ID         uint64  `json:"id"`
	Name       string  `json:"name"`
	IconURL    string  `json:"icon_url"`
	ModelCount *uint64 `json:"model_count"`
}

// Convert 对齐 effects_brand.rs:66-89：解码信封 → 业务成功 → 逐行组装。
// 图标走 domain.CoverURL（{size}→240），与上游 cover_url 一致。
func Convert(raw []byte, page, size uint32) (domain.Page[Brand], error) {
	var env wireEnvelope
	if err := jsonutil.Decode(raw, &env); err != nil {
		return domain.Page[Brand]{}, apierr.Decode()
	}
	if failure := apierr.Success(env.Status, env.Errcode); failure != nil {
		return domain.Page[Brand]{}, failure
	}
	var d wireData
	if len(env.Data) > 0 && strings.TrimSpace(string(env.Data)) != "null" {
		if err := jsonutil.Decode(env.Data, &d); err != nil {
			return domain.Page[Brand]{}, apierr.Decode()
		}
	}
	items := make([]Brand, 0, len(d.List))
	for _, v := range d.List {
		items = append(items, Brand{
			ID:         v.BrandID,
			Name:       v.Brand,
			IconURL:    domain.CoverURL(v.Logo),
			ModelCount: v.ModelCount,
		})
	}
	p, s := page, size
	return domain.Page[Brand]{
		Page:     &p,
		PageSize: &s,
		Total:    d.Total,
		Items:    items,
	}, nil
}
