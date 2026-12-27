// Package socialkit 承载社交关系端点共享的请求装配 helper（不注册 operation）。
//
// 逐项对齐上游 crates/echo-api/src/util/ 的：
//   - user_protocol.rs：require_account / body（RSA portrait + timestamp key，无 URL token）；
//   - relation.rs：require_account / body / headers（关注/取关信封 + 固定设备头）；
//   - numeric.rs：boolean（0→false，1→true，其余→nil）。
//
// 只做纯装配，不触碰网络/时钟：时间由调用方注入，便于固定向量测试。
package socialkit

import (
	"encoding/json"
	"math"
	"strconv"

	"probe/apierr"
	"probe/apiutil"
	"probe/domain/jsonutil"
)

// ListObjects 严格解码列表字段为对象数组（对齐 response::list::<Row>）：
//   - null / 空对象 → 空 slice（不失败）；
//   - 非数组、元素非对象、缺少 required 键 → decode 错误。
//
// 返回原始 IR map 供调用方 FromValue 到各自 wireRow。required 用于补上
// jsonutil 的「缺失键保持零值」差异：上游 scalar 必填字段缺键应报错。
func ListObjects(v any, required ...string) ([]map[string]any, *apierr.ApiError) {
	if v == nil {
		return []map[string]any{}, nil
	}
	if m, ok := v.(map[string]any); ok && len(m) == 0 {
		return []map[string]any{}, nil
	}
	arr, ok := v.([]any)
	if !ok {
		return nil, apierr.Decode()
	}
	out := make([]map[string]any, len(arr))
	for i, e := range arr {
		obj, ok := e.(map[string]any)
		if !ok {
			return nil, apierr.Decode()
		}
		for _, k := range required {
			if _, present := obj[k]; !present {
				return nil, apierr.Decode()
			}
		}
		out[i] = obj
	}
	return out, nil
}

// ParseEnvelope 严格解码社交端点通用的 status/error_code/data 信封：
//   - 信封标量严格（缺键/null/坏值 → decode）；
//   - 业务失败（status!=1 || error_code!=0）→ business(code)；
//   - data 必须是 JSON 对象（对齐上游 from_value::<Data> 对根类型的严格要求），
//     返回其 IR 供调用方 FromValue 到各自 wireData。
func ParseEnvelope(raw []byte) (map[string]any, *apierr.ApiError) {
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
	obj, ok := parsed.(map[string]any)
	if !ok {
		return nil, apierr.Decode()
	}
	return obj, nil
}

// RequireAccount 对齐 user_protocol.rs:10-15 / relation.rs:6-11：账号态缺
// userid 或 token 一律「请先登录」，不发半吊子请求。
func RequireAccount(id apiutil.Identity) *apierr.ApiError {
	if id.UserID == 0 || id.Token == "" {
		return apierr.New(apierr.KindAuthentication, "请先登录")
	}
	return nil
}

// Boolean 对齐 numeric.rs:6-12：0→false，1→true，其余（含未知码）→nil。
func Boolean(v *uint32) *bool {
	if v == nil {
		return nil
	}
	switch *v {
	case 0:
		f := false
		return &f
	case 1:
		t := true
		return &t
	default:
		return nil
	}
}

// StrictUint32 对齐 response::strict_optional（u32 形态）：缺键/null → (nil,true)；
// 存在且可精确解码为 u32 → (值,true)；存在但坏值/越界 → (nil,false)（调用方按 decode 处理）。
func StrictUint32(obj map[string]any, key string) (*uint32, bool) {
	v, present := obj[key]
	if !present || v == nil {
		return nil, true
	}
	u, ok := jsonutil.Unsigned(v)
	if !ok || u > math.MaxUint32 {
		return nil, false
	}
	out := uint32(u)
	return &out, true
}

// StrictInt64 对齐 response::strict_optional（i64 形态）。
func StrictInt64(obj map[string]any, key string) (*int64, bool) {
	v, present := obj[key]
	if !present || v == nil {
		return nil, true
	}
	i, ok := jsonutil.Signed(v)
	if !ok {
		return nil, false
	}
	return &i, true
}

// portrait 对齐 user_protocol.rs:17-20 / relation.rs:22-27 的 crypto::user_portrait：
// 明文 {"clienttime":time,"token":token}（可附带 t_userid）→ RSA portrait 小写 hex。
func portrait(token string, time, target uint64, withTarget bool) (string, error) {
	payload := portraitPayload{Clienttime: time, Token: token}
	if withTarget {
		payload.TUserID = target
		payload.hasTarget = true
	}
	plain, err := json.Marshal(payload)
	if err != nil {
		return "", apierr.Encoding()
	}
	return apiutil.UserPortrait(plain)
}

type portraitPayload struct {
	Clienttime uint64 `json:"clienttime"`
	Token      string `json:"token"`
	TUserID    uint64 `json:"t_userid,omitempty"`
	hasTarget  bool
}

// MarshalJSON 保证带目标时输出 t_userid（值为 0 也保留），不带时不出现该键，
// 与上游两种 json! 形态一致。
func (p portraitPayload) MarshalJSON() ([]byte, error) {
	if p.hasTarget {
		return json.Marshal(struct {
			Clienttime uint64 `json:"clienttime"`
			Token      string `json:"token"`
			TUserID    uint64 `json:"t_userid"`
		}{p.Clienttime, p.Token, p.TUserID})
	}
	return json.Marshal(struct {
		Clienttime uint64 `json:"clienttime"`
		Token      string `json:"token"`
	}{p.Clienttime, p.Token})
}

// Portrait 供端点自行拼 body 时复用：明文 {"clienttime","token"}。
func Portrait(token string, time uint64) (string, error) {
	return portrait(token, time, 0, false)
}

// PortraitWithTarget 供端点自行拼 body 时复用：明文含 t_userid。
func PortraitWithTarget(token string, time, target uint64) (string, error) {
	return portrait(token, time, target, true)
}

// body 字段顺序对齐 user_protocol.rs:22-30 的 json! 字面量顺序。
type userBody struct {
	UserID     uint64 `json:"userid"`
	DFID       string `json:"dfid"`
	Plat       uint32 `json:"plat"`
	Nickimg    uint32 `json:"nickimg"`
	AppID      uint32 `json:"appid"`
	Clientver  uint32 `json:"clientver"`
	MID        string `json:"mid"`
	Clienttime uint64 `json:"clienttime"`
	Key        string `json:"key"`
	P          string `json:"p"`
}

// Body 对齐 user_protocol.rs:22-30：fans/friends 等旧版用户协议 body。
func Body(id apiutil.Identity, time uint64) ([]byte, error) {
	if apiErr := RequireAccount(id); apiErr != nil {
		return nil, apiErr
	}
	p, err := Portrait(id.Token, time)
	if err != nil {
		return nil, err
	}
	return json.Marshal(userBody{
		UserID:     id.UserID,
		DFID:       id.DFID,
		Plat:       1,
		Nickimg:    1,
		AppID:      3116,
		Clientver:  11440,
		MID:        id.MID,
		Clienttime: time,
		Key:        apiutil.TimestampKey(time),
		P:          p,
	})
}

// relationBody 字段顺序对齐 relation.rs:29-42 的 json! 字面量顺序。
type relationBody struct {
	UserID     uint64 `json:"userid"`
	Source     uint32 `json:"source"`
	Clienttime uint64 `json:"clienttime"`
	MID        string `json:"mid"`
	Key        string `json:"key"`
	DFID       string `json:"dfid"`
	Clientver  uint32 `json:"clientver"`
	AppID      uint32 `json:"appid"`
	P          string `json:"p"`
}

// RelationBody 对齐 relation.rs:29-42：follow/unfollow 的 body（target 进 portrait）。
func RelationBody(id apiutil.Identity, target, time uint64) ([]byte, error) {
	if apiErr := RequireAccount(id); apiErr != nil {
		return nil, apiErr
	}
	p, err := PortraitWithTarget(id.Token, time, target)
	if err != nil {
		return nil, err
	}
	return json.Marshal(relationBody{
		UserID:     id.UserID,
		Source:     0,
		Clienttime: time,
		MID:        id.MID,
		Key:        apiutil.TimestampKey(time),
		DFID:       id.DFID,
		Clientver:  11440,
		AppID:      3116,
		P:          p,
	})
}

// RelationHeaders 对齐 relation.rs:44-55：关注/取关的固定设备头。
func RelationHeaders(id apiutil.Identity, router string) map[string]string {
	return map[string]string{
		"x-router":        router,
		"User-Agent":      "Android15-AndroidPhone-11440-201-0-User-wifi",
		"Content-Type":    "text/plain; charset=ISO-8859-1",
		"KG-FAKE":         strconv.FormatUint(id.UserID, 10),
		"KG-FAKE-TYPE":    "0,0",
		"KG-FAKE-SUBTYPE": "0,0",
		"KG-RFB":          "0",
	}
}
