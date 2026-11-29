package search_default

import (
	"strings"

	"probe/apierr"
	"probe/domain/jsonutil"
)

// Convert 是纯函数：原始响应 → DefaultSearch。对齐 search_default.rs:49-63。
func Convert(raw []byte) (*DefaultSearch, error) {
	var w wire
	if err := jsonutil.Decode(raw, &w); err != nil {
		return nil, apierr.Decode()
	}
	if failure := apierr.Success(w.Status, w.Errcode); failure != nil {
		return nil, failure
	}
	out := &DefaultSearch{Promotions: make([]Promotion, 0)}
	if len(w.Data) > 0 && strings.TrimSpace(string(w.Data)) != "null" {
		var d wireData
		if err := jsonutil.Decode(w.Data, &d); err != nil {
			return nil, apierr.Decode()
		}
		for _, a := range d.Ads {
			out.Promotions = append(out.Promotions, Promotion{
				ID: a.ID, Title: a.Title, MainTitle: a.MainTitle, Subtitle: a.SubTitle,
				JumpType: a.JumpType, EncodedDestination: a.UnifiedURL,
			})
		}
		if len(d.Fallback) > 0 && strings.TrimSpace(string(d.Fallback)) != "null" {
			out.FallbackExtension = d.Fallback
		}
	}
	return out, nil
}
