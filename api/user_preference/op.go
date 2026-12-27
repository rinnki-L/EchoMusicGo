// Package user_preference 对应上游 module/user_preference.rs：当前账号的听歌
// 偏好（推荐模式/性别/年龄/语言/风格/推荐权重）。六个字段都是字符串或
// JSON 编码的权重串，保留未知 ID 与非法编码，绝不把不可编辑的远端值变成空选。
package user_preference

import (
	"context"
	"encoding/json"

	"probe/api"
	"probe/api/preferencekit"
	"probe/apierr"
	"probe/apiutil"
	"probe/domain/jsonutil"
)

func init() {
	api.Register(api.Entry{
		Op:         api.OpUserPreference,
		SnakeName:  "user_preference",
		Upstream:   "module/user_preference.rs",
		OriginHint: "gateway.kugou.com /userpreferservice/v1/get_user_conf",
		NewQuery:   func() any { return &Query{} },
		Handler: func(ctx context.Context, c api.Client, id apiutil.Identity, q any) (any, error) {
			client, ok := c.(preferencekit.Client)
			if !ok {
				return nil, apierr.New(apierr.KindInternal, "user_preference 缺少模式化传输能力")
			}
			return Execute(ctx, client, id)
		},
	})
}

// Query 无入参。
type Query struct{}

// Execute 对齐 user_preference.rs:91-94。
func Execute(ctx context.Context, client preferencekit.Client, id apiutil.Identity) (*Preferences, error) {
	raw, apiErr := preferencekit.Send(ctx, client, id, nil)
	if apiErr != nil {
		return nil, apiErr
	}
	prefs, cerr := Convert(raw)
	if cerr != nil {
		return nil, cerr
	}
	return prefs, nil
}

// Convert 对齐 user_preference.rs:60-90。
func Convert(raw []byte) (*Preferences, *apierr.ApiError) {
	data, apiErr := decodeData(raw)
	if apiErr != nil {
		return nil, apiErr
	}
	return &Preferences{
		RecommendationMode: optionalString(data["mode"]),
		Gender:             optionalString(data["gender"]),
		Age:                optionalString(data["age"]),
		Languages:          newWeight(data["lang"]),
		Styles:             newWeight(data["style"]),
		Recommendation:     newWeight(data["song_lang"]),
	}, nil
}

func decodeData(raw []byte) (map[string]any, *apierr.ApiError) {
	var env jsonutil.Envelope[json.RawMessage]
	if err := apiutil.Decode(raw, &env); err != nil {
		return nil, apierr.Decode()
	}
	if failure := apierr.Success(env.Status, env.ErrorCode); failure != nil {
		return nil, failure
	}
	if len(env.Data) == 0 {
		return nil, apierr.Decode()
	}
	parsed, err := jsonutil.Parse(env.Data)
	if err != nil {
		return nil, apierr.Decode()
	}
	m, ok := parsed.(map[string]any)
	if !ok {
		return nil, apierr.Decode()
	}
	return m, nil
}

// optionalString 对齐 from_value::<String>(...).ok()：只接受字符串。
func optionalString(v any) *string {
	if s, ok := v.(string); ok {
		return &s
	}
	return nil
}

// newWeight 对齐 WeightPreference::new（user_preference.rs:28-58）。
func newWeight(raw any) WeightPreference {
	w := WeightPreference{Raw: rawJSON(raw)}
	switch t := raw.(type) {
	case string:
		s := t
		w.Encoded = &s
	case map[string]any:
		s := string(rawJSON(t))
		w.Encoded = &s
	}
	if w.Encoded != nil {
		if *w.Encoded == "" {
			w.Weights = map[string]float64{}
		} else if weights, ok := parseWeights(*w.Encoded); ok {
			w.Weights = weights
		}
	}
	return w
}

func parseWeights(encoded string) (map[string]float64, bool) {
	parsed, err := jsonutil.Parse([]byte(encoded))
	if err != nil {
		return nil, false
	}
	obj, ok := parsed.(map[string]any)
	if !ok {
		return nil, false
	}
	out := make(map[string]float64, len(obj))
	for key, v := range obj {
		f, ok := jsonutil.Float(v)
		if !ok {
			return nil, false
		}
		out[key] = f
	}
	return out, true
}

func rawJSON(v any) json.RawMessage {
	if v == nil {
		return json.RawMessage("null")
	}
	b, err := json.Marshal(v)
	if err != nil {
		return nil
	}
	return b
}
