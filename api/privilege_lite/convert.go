package privilege_lite

// 解码逐行对齐 module/privilege_lite.rs 的 convert / variant / file。
// 资源级 _errno/_msg 与扁平 variant 的 _msg/_errno 同键：serde 把前者归资源字段，
// 因此 primary（扁平）变体的 message/error_code 恒为空/nil，这里显式复现。

import (
	"encoding/json"
	"math"

	"probe/apierr"
	"probe/domain"
	"probe/domain/jsonutil"
)

// Convert 是纯函数：原始响应 → 每条资源各档音质权限。对齐 convert(bytes)。
func Convert(raw []byte) ([]domain.ResourcePrivileges, error) {
	var w wire
	if err := jsonutil.Decode(raw, &w); err != nil {
		return nil, decodeEnvelopeError(raw)
	}
	if failure := apierr.Success(w.Status, w.ErrorCode); failure != nil {
		return nil, failure
	}
	out := make([]domain.ResourcePrivileges, 0, len(w.Data))
	for _, rawRes := range w.Data {
		ir, err := jsonutil.Parse(rawRes)
		if err != nil {
			return nil, apierr.Decode()
		}
		obj, ok := ir.(map[string]any)
		if !ok {
			return nil, apierr.Decode()
		}
		var outer resource
		if err := jsonutil.FromValue(obj, &outer); err != nil {
			// resource 字段里包含 relate_goods: Vec<Variant>；上游 list 解码
			// 遇到坏元素会让整条 Resource 失败，不能静默留下零值。
			return nil, apierr.Decode()
		}
		var flat variant
		if err := jsonutil.FromValue(obj, &flat); err != nil {
			return nil, apierr.Decode()
		}
		out = append(out, convertResource(outer, flat))
	}
	return out, nil
}

// convertResource 对齐 privilege_lite.rs 的 convert 中对单条资源的映射。
// outer 是非扁平字段，flat 是从同一对象上解码出的扁平 variant。
func convertResource(r resource, flat variant) domain.ResourcePrivileges {
	t := decodeTrans(r.TransParam)
	primary := variantToDTO(flat)
	// 资源级 _msg/_errno 已被资源字段消费，扁平变体读不到（serde flatten 语义）。
	primary.Message = ""
	primary.ErrorCode = nil
	variants := make([]domain.QualityVariant, 0, len(r.RelateGoods))
	for _, v := range r.RelateGoods {
		variants = append(variants, variantToDTO(v))
	}
	return domain.ResourcePrivileges{
		ID:                    r.ID,
		AlbumID:               r.AlbumID,
		SongID:                r.AlbumAudioID,
		Hash:                  flat.Hash,
		DisplayName:           r.Name,
		ArtistText:            r.Singername,
		AlbumTitle:            r.Albumname,
		Primary:               primary,
		Variants:              variants,
		OGGStandard:           encodedFile(t.OGG128Hash, t.OGG128Filesize),
		OGGHigh:               encodedFile(t.OGG320Hash, t.OGG320Filesize),
		Preview:               t.HashOffset,
		QualityMap:            t.Qualitymap,
		ResourceError:         r.Error,
		ResourceMessage:       r.Message,
		Language:              t.Language,
		PresentationExtension: t.extension,
	}
}

// variantToDTO 对齐 variant(value)。
func variantToDTO(v variant) domain.QualityVariant {
	inf := decodeInfo(v.Info)
	return domain.QualityVariant{
		Message:       v.Message,
		ErrorCode:     v.ErrorCode,
		Hash:          v.Hash,
		Quality:       v.Quality,
		Level:         v.Level,
		Privilege:     v.Privilege,
		ServiceStatus: v.Status,
		FailureCode:   v.FailProcess,
		PaymentType:   v.PayType,
		PriceUnits:    v.Price,
		DurationMS:    inf.Duration,
		SizeBytes:     inf.Filesize,
		BitRateBPS:    checkedMul1000(inf.Bitrate),
		Extension:     inf.Extname,
		CoverURL:      domain.CoverURL(inf.Image),
	}
}

// decodeInfo 对齐 privilege_lite.rs:79-87：info 是 response::object，字段各自
// 走 response::optional/text。非对象整体退化；对象里单个字段溢出/类型错误只
// 丢该字段，不能把整个 Info 置零（上游每个字段独立 optional）。
func decodeInfo(raw json.RawMessage) info {
	var out info
	if len(raw) == 0 {
		return out
	}
	ir, err := jsonutil.Parse(raw)
	if err != nil {
		return out
	}
	obj, ok := ir.(map[string]any)
	if !ok {
		return out
	}
	if v, ok := obj["duration"]; ok {
		out.Duration = decodeOptionalU64(v)
	}
	if v, ok := obj["filesize"]; ok {
		out.Filesize = decodeOptionalU64(v)
	}
	if v, ok := obj["bitrate"]; ok {
		out.Bitrate = decodeOptionalU64(v)
	}
	if v, ok := obj["extname"]; ok {
		out.Extname = decodeText(v)
	}
	if v, ok := obj["image"]; ok {
		out.Image = decodeText(v)
	}
	return out
}

// decodeOptionalU64 对齐 response::optional<u64>：解析成功即 Some（含 0），
// 失败（含数值溢出）只让当前字段为 None。
func decodeOptionalU64(v any) *uint64 {
	var n uint64
	if err := jsonutil.FromValue(v, &n); err != nil {
		return nil
	}
	return &n
}

// decodeText 对齐 response::text：不可解析的展示文本退化为空串。
func decodeText(v any) string {
	var s string
	_ = jsonutil.FromValue(v, &s)
	return s
}

// checkedMul1000 对齐 info.bitrate.and_then(|v| v.checked_mul(1000))：溢出则 nil。
func checkedMul1000(v *uint64) *uint64 {
	if v == nil {
		return nil
	}
	if *v > math.MaxUint64/1000 {
		return nil
	}
	n := *v * 1000
	return &n
}

// encodedFile 对齐 file(hash, size)：两者全空才 nil。
func encodedFile(hash *string, size *uint64) *domain.EncodedFile {
	if hash == nil && size == nil {
		return nil
	}
	return &domain.EncodedFile{Hash: hash, SizeBytes: size}
}

// decodedTrans 是 trans 已建模字段 + 未建模键（presentation_extension）。
type decodedTrans struct {
	trans
	extension map[string]json.RawMessage
}

// decodeTrans 用 object 语义解码 trans_param：非对象按默认零值；未建模键保留。
// PresentationExtension 对齐上游 BTreeMap：没有未建模键时是空 map（序列化 {}），
// 不是 nil（序列化 null）。
func decodeTrans(raw json.RawMessage) decodedTrans {
	d := decodedTrans{extension: make(map[string]json.RawMessage)}
	if len(raw) == 0 {
		return d
	}
	ir, err := jsonutil.Parse(raw)
	if err != nil {
		return d
	}
	obj, ok := ir.(map[string]any)
	if !ok {
		return d
	}
	_ = jsonutil.FromValue(obj, &d.trans)
	for key, val := range obj {
		if knownTransKey(key) {
			continue
		}
		if b, err := json.Marshal(val); err == nil {
			d.extension[key] = b
		}
	}
	return d
}

func knownTransKey(key string) bool {
	switch key {
	case "language", "ogg_128_hash", "ogg_128_filesize",
		"ogg_320_hash", "ogg_320_filesize", "hash_offset", "qualitymap":
		return true
	}
	return false
}

// decodeEnvelopeError 对齐 decode_envelope(bytes, "error_code")：解码失败时，
// 若 error_code 非零或 status==0，则还原为业务错误；否则保持解码错误。
func decodeEnvelopeError(raw []byte) *apierr.ApiError {
	ir, err := jsonutil.Parse(raw)
	if err != nil {
		return apierr.Decode()
	}
	obj, ok := ir.(map[string]any)
	if !ok {
		return apierr.Decode()
	}
	var code int64
	hasCode := false
	if v, ok := obj["error_code"]; ok {
		if c, ok := jsonutil.Signed(v); ok {
			code, hasCode = c, true
		}
	}
	rejected := false
	if v, ok := obj["status"]; ok {
		if s, ok := jsonutil.Unsigned(v); ok && s == 0 {
			rejected = true
		}
	}
	if (hasCode && code != 0) || rejected {
		return apierr.Business(code)
	}
	return apierr.Decode()
}
