package effects_match

import (
	"encoding/json"
	"strings"

	"probe/api/audioeffect"
	"probe/apierr"
	"probe/domain/jsonutil"
)

// wireEnvelope 对齐 effects_match.rs:10 ErrcodeEnvelope<Value>。
type wireEnvelope struct {
	Status  uint32          `json:"status"`
	Errcode int64           `json:"errcode"`
	Data    json.RawMessage `json:"data"`
}

// wireData 对齐 effects_match.rs:11-15：common 可选单个 Headphone。
type wireData struct {
	Common *audioeffect.Headphone `json:"common"`
}

// Convert 对齐 effects_match.rs:16-23：common.map(headphone).transpose()。
// common 缺失/null → nil；存在则组装为单个 Effect。
func Convert(raw []byte) (*audioeffect.Effect, error) {
	var env wireEnvelope
	if err := jsonutil.Decode(raw, &env); err != nil {
		return nil, apierr.Decode()
	}
	if failure := apierr.Success(env.Status, env.Errcode); failure != nil {
		return nil, failure
	}
	var d wireData
	if len(env.Data) > 0 && strings.TrimSpace(string(env.Data)) != "null" {
		if err := jsonutil.Decode(env.Data, &d); err != nil {
			return nil, apierr.Decode()
		}
	}
	if d.Common == nil {
		return nil, nil
	}
	e := audioeffect.HeadphoneEffect(*d.Common)
	return &e, nil
}
