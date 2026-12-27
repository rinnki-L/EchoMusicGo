package effects_brand

import "encoding/json"

// wireEnvelope 对齐 effects_brand.rs:41 的 ErrcodeEnvelope<Value>。
type wireEnvelope struct {
	Status  uint32          `json:"status"`
	Errcode int64           `json:"errcode"`
	Data    json.RawMessage `json:"data"`
}

// wireData 对齐 effects_brand.rs:42-48：list 宽容、total 可选。
type wireData struct {
	List  []wireBrand `json:"list"`
	Total *uint64     `json:"total"`
}

// wireBrand 对齐 effects_brand.rs:49-58。
type wireBrand struct {
	BrandID    uint64  `json:"brand_id"`
	Brand      string  `json:"brand"`
	Logo       string  `json:"logo"`
	ModelCount *uint64 `json:"model_count"`
}
