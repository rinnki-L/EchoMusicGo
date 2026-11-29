// Package catalog 提供 trans_param 版权/音质映射与音质档组装的共享纯函数。
//
// 对齐上游 crates/echo-api/src/util/catalog_rights.rs（WireTrans::convert :118），
// 被 8+ 端点复用。本包不注册 operation、不访问网络/时钟，只做解码与组装。
package catalog

import (
	"encoding/json"

	"probe/domain"
	"probe/domain/jsonutil"
)

// ConsumedKeys 对齐上游 util/catalog_rights.rs:14-41 的 CONSUMED_KEYS。
// 这些键由 ApplyTrans 显式映射；调用方把它们交给 jsonutil.DropConsumedKeys
// 从 provider_extension 中剔除，剩余未映射键原样保留。
var ConsumedKeys = []string{
	"qualitymap",
	"classmap",
	"ipmap",
	"cpy_attr0",
	"cpy_map",
	"cpy_grade",
	"cpy_level",
	"display",
	"display_rate",
	"pay_block_tpl",
	"appid_block",
	"musicpack_advance",
	"is_original",
	"hash_offset",
	"hash_multitrack",
	"union_cover",
	"ogg_128_hash",
	"ogg_128_filesize",
	"ogg_320_hash",
	"ogg_320_filesize",
	"songname_suffix",
	"audio_privilege",
	"free_for_ad",
	"free_limited",
	"voice_ad",
	"language",
}

// wireTrans 逐字段照抄上游 WireTrans（catalog_rights.rs:42-96）。
// 全部可选字段用指针：null / 不可解析 → nil，不连坐其余条目。
type wireTrans struct {
	Qualitymap       *domain.QualityMap   `json:"qualitymap"`
	Classmap         *map[string]*uint64  `json:"classmap"`
	Ipmap            *domain.EncodedMap   `json:"ipmap"`
	CpyAttr0         *uint64              `json:"cpy_attr0"`
	CpyMap           *string              `json:"cpy_map"`
	CpyGrade         *uint32              `json:"cpy_grade"`
	CpyLevel         *uint32              `json:"cpy_level"`
	Display          *uint64              `json:"display"`
	DisplayRate      *uint32              `json:"display_rate"`
	PayBlockTpl      *uint32              `json:"pay_block_tpl"`
	AppidBlock       *string              `json:"appid_block"`
	MusicpackAdvance *uint32              `json:"musicpack_advance"`
	IsOriginal       *uint32              `json:"is_original"`
	HashOffset       *domain.PreviewRange `json:"hash_offset"`
	HashMultitrack   *string              `json:"hash_multitrack"`
	UnionCover       *string              `json:"union_cover"`
	Ogg128Hash       *string              `json:"ogg_128_hash"`
	Ogg128Filesize   *uint64              `json:"ogg_128_filesize"`
	Ogg320Hash       *string              `json:"ogg_320_hash"`
	Ogg320Filesize   *uint64              `json:"ogg_320_filesize"`
	SongnameSuffix   *string              `json:"songname_suffix"`
	AudioPrivilege   *uint32              `json:"audio_privilege"`
	FreeForAd        *uint32              `json:"free_for_ad"`
	FreeLimited      *uint32              `json:"free_limited"`
	VoiceAd          *wireVoiceAd         `json:"voice_ad"`
	// language 上游走 response::text（unwrap_or_default → ""），这里用非空串指针承接。
	Language string `json:"language"`
}

// wireVoiceAd 照抄上游 WireVoiceAd（catalog_rights.rs:97-105）。
type wireVoiceAd struct {
	StartMS  *uint64 `json:"start_ms"`
	Filesize *uint64 `json:"filesize"`
	Hash     *string `json:"hash"`
}

// ApplyTrans 消费 trans_param 里的版权/音质字段，生成 CatalogRights 与
// AudioResource 列表，并返回被消费的 key（交给 jsonutil.DropConsumedKeys）。
//
// raw 接受 jsonutil.Parse 产出的 IR（通常是 map[string]any），也接受原始
// JSON 字节（[]byte / json.RawMessage）。nil、非对象或不可解析形态一律按
// 空 trans_param 处理，返回全空的 rights 与空 resources，绝不整体失败。
//
// 对齐 catalog_rights.rs:118-169：ogg_128/ogg_320 只有 hash 与 size 同时
// 缺失时才跳过；union_cover 走 domain.CoverURL（{size}→240）；
// hash_offset 为空区间时丢弃。
func ApplyTrans(raw any) (rights *domain.CatalogRights, resources []domain.AudioResource, consumedKeys []string) {
	w := decodeWire(raw)

	rights = &domain.CatalogRights{
		QualityMap:          w.Qualitymap,
		Classification:      w.Classmap,
		IPMap:               w.Ipmap,
		CopyrightAttributes: w.CpyAttr0,
		CopyrightScope:      w.CpyMap,
		CopyrightGrade:      w.CpyGrade,
		CopyrightLevel:      w.CpyLevel,
		DisplayCode:         w.Display,
		DisplayRate:         w.DisplayRate,
		PaymentTemplate:     w.PayBlockTpl,
		BlockedApplications: w.AppidBlock,
		OriginalityCode:     w.IsOriginal,
		AdvanceCode:         w.MusicpackAdvance,
		Preview:             w.HashOffset,
		MultitrackHash:      w.HashMultitrack,
		CoverURL:            nil,
		AudioPrivilege:      w.AudioPrivilege,
		FreeForAd:           w.FreeForAd,
		FreeLimited:         w.FreeLimited,
		VoiceAd:             nil,
	}
	if rights.Preview != nil && rights.Preview.IsEmpty() {
		rights.Preview = nil // 对齐 hash_offset.filter(|v| !v.is_empty())
	}
	if w.UnionCover != nil {
		cover := domain.CoverURL(*w.UnionCover)
		rights.CoverURL = &cover
	}
	if w.VoiceAd != nil {
		rights.VoiceAd = &domain.VoiceAd{
			StartMS:   w.VoiceAd.StartMS,
			SizeBytes: w.VoiceAd.Filesize,
			Hash:      w.VoiceAd.Hash,
		}
	}

	resources = make([]domain.AudioResource, 0, 2)
	for _, slot := range []struct {
		quality string
		hash    *string
		size    *uint64
	}{
		{"ogg_128", w.Ogg128Hash, w.Ogg128Filesize},
		{"ogg_320", w.Ogg320Hash, w.Ogg320Filesize},
	} {
		if slot.hash == nil && slot.size == nil {
			continue
		}
		ext := "ogg"
		resources = append(resources, domain.AudioResource{
			Quality:   slot.quality,
			Hash:      slot.hash,
			SizeBytes: slot.size,
			Extension: &ext,
		})
	}

	// 返回副本，避免调用方误改包级常量。
	consumedKeys = append([]string(nil), ConsumedKeys...)
	return rights, resources, consumedKeys
}

// TitleSuffix 对齐上游 WireTrans::title_suffix()（catalog_rights.rs:107-109）：
// 返回 trans_param 里的 songname_suffix（空串→nil）。端点可用它补
// domain.SongMetadata.TitleSuffix；不参与 ApplyTrans 的版权/音质映射。
func TitleSuffix(raw any) *string {
	w := decodeWire(raw)
	if w.SongnameSuffix == nil || *w.SongnameSuffix == "" {
		return nil
	}
	return w.SongnameSuffix
}

// Language 对齐上游 WireTrans::language()（catalog_rights.rs:111-117）：
// 返回 trans_param 里的 language（空串→nil）。端点可据此补
// domain.SongMetadata.Language；不参与 ApplyTrans 的版权/音质映射。
func Language(raw any) *string {
	w := decodeWire(raw)
	if w.Language == "" {
		return nil
	}
	return &w.Language
}

// decodeWire 用 jsonutil 把各种输入形态归一成 wireTrans。
// 数字字符串（含科学计数法）由 jsonutil 精确解码，绝不经过 float64。
func decodeWire(raw any) wireTrans {
	var w wireTrans
	switch v := raw.(type) {
	case nil:
		return w
	case []byte:
		parsed, err := jsonutil.Parse(v)
		if err != nil {
			return w
		}
		_ = jsonutil.FromValue(parsed, &w)
	case json.RawMessage:
		parsed, err := jsonutil.Parse(v)
		if err != nil {
			return w
		}
		_ = jsonutil.FromValue(parsed, &w)
	default:
		_ = jsonutil.FromValue(v, &w)
	}
	return w
}
