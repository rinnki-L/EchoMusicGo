package effects_brand_detail

import (
	"encoding/json"
	"strings"

	"probe/api/audioeffect"
	"probe/apierr"
	"probe/domain"
	"probe/domain/jsonutil"
)

// wireEnvelope 对齐 effects_brand_detail.rs:50 ErrcodeEnvelope<Value>。
type wireEnvelope struct {
	Status  uint32          `json:"status"`
	Errcode int64           `json:"errcode"`
	Data    json.RawMessage `json:"data"`
}

// wireData 对齐 effects_brand_detail.rs:51-57：list 为 Headphone、total 可选。
type wireData struct {
	List  []audioeffect.Headphone `json:"list"`
	Total *uint64                 `json:"total"`
}

// Convert 对齐 effects_brand_detail.rs:58-76：逐行走 audio_effect::headphone。
func Convert(raw []byte, page, size uint32) (domain.Page[audioeffect.Effect], error) {
	var env wireEnvelope
	if err := jsonutil.Decode(raw, &env); err != nil {
		return domain.Page[audioeffect.Effect]{}, apierr.Decode()
	}
	if failure := apierr.Success(env.Status, env.Errcode); failure != nil {
		return domain.Page[audioeffect.Effect]{}, failure
	}
	var d wireData
	if len(env.Data) > 0 && strings.TrimSpace(string(env.Data)) != "null" {
		if err := jsonutil.Decode(env.Data, &d); err != nil {
			return domain.Page[audioeffect.Effect]{}, apierr.Decode()
		}
	}
	items := make([]audioeffect.Effect, 0, len(d.List))
	for _, row := range d.List {
		items = append(items, audioeffect.HeadphoneEffect(row))
	}
	p, s := page, size
	return domain.Page[audioeffect.Effect]{
		Page:     &p,
		PageSize: &s,
		Total:    d.Total,
		Items:    items,
	}, nil
}
