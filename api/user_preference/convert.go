package user_preference

import (
	"encoding/json"
	"math"

	"probe/apierr"
	"probe/apiutil"
	"probe/domain/jsonutil"
)

// Convert 是纯函数：对齐 user_preference.rs:66-78。
// data 必须是对象（上游 from_value::<Data> 严格）；字段缺失/null → 原始 JSON null。
func Convert(raw []byte) (*Preferences, *apierr.ApiError) {
	// Envelope 对 status/error_code 严格；data 先保原始字节再严格解码。
	var env jsonutil.Envelope[json.RawMessage]
	if err := apiutil.Decode(raw, &env); err != nil {
		return nil, apierr.Decode()
	}
	if failure := apierr.Success(env.Status, env.ErrorCode); failure != nil {
		return nil, failure
	}
	parsed, err := jsonutil.Parse(env.Data)
	if err != nil {
		return nil, apierr.Decode()
	}
	if _, ok := parsed.(map[string]any); !ok {
		return nil, apierr.Decode()
	}
	var data wireData
	if err := jsonutil.FromValue(parsed, &data); err != nil {
		return nil, apierr.Decode()
	}
	return &Preferences{
		RecommendationMode: stringOnly(data.Mode),
		Gender:             stringOnly(data.Gender),
		Age:                stringOnly(data.Age),
		Languages:          newWeightPreference(data.Lang),
		Styles:             newWeightPreference(data.Style),
		Recommendation:     newWeightPreference(data.SongLang),
	}, nil
}

// stringOnly 对齐 from_value::<String>(value).ok()：只有字符串才算已知，
// 数字/对象不猜成文本。
func stringOnly(value any) *string {
	if text, ok := value.(string); ok {
		return &text
	}
	return nil
}

// newWeightPreference 对齐 user_preference.rs:32-55。
func newWeightPreference(raw any) WeightPreference {
	var encoded *string
	switch value := raw.(type) {
	case string:
		encoded = &value
	case map[string]any:
		// 对齐 Value::Object.to_string()：紧凑 JSON，键按字节序。
		if compact, err := json.Marshal(value); err == nil {
			text := string(compact)
			encoded = &text
		}
	}
	return WeightPreference{
		Encoded: encoded,
		Weights: parseWeights(encoded),
		Raw:     raw,
	}
}

// parseWeights 对齐 `from_value::<BTreeMap<String, f64>>`：空串 → 空 map；
// 非法 JSON / 非对象 / 任一值不是数字 → 整个 weights 为 nil（不猜）。
func parseWeights(encoded *string) map[string]float64 {
	if encoded == nil {
		return nil
	}
	if *encoded == "" {
		return map[string]float64{}
	}
	parsed, err := jsonutil.Parse([]byte(*encoded))
	if err != nil {
		return nil
	}
	object, ok := parsed.(map[string]any)
	if !ok {
		return nil
	}
	out := make(map[string]float64, len(object))
	for key, value := range object {
		number, ok := value.(json.Number)
		if !ok {
			return nil
		}
		f, err := number.Float64()
		if err != nil || math.IsInf(f, 0) || math.IsNaN(f) {
			return nil
		}
		out[key] = f
	}
	return out
}
