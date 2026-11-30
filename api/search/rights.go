package search

import (
	"probe/domain"
)

// wireTransParam 对齐 util/catalog_rights.rs:43-96 的 WireTrans。
// 只消费转换需要的字段；其余键留作 provider_extension，不影响映射。
type wireTransParam struct {
	QualityMap     *domain.QualityMap   `json:"qualitymap"`
	Classification *map[string]*uint64  `json:"classmap"`
	IPMap          *domain.EncodedMap   `json:"ipmap"`
	CpyAttr0       *uint64              `json:"cpy_attr0"`
	CpyMap         *string              `json:"cpy_map"`
	CpyGrade       *uint32              `json:"cpy_grade"`
	CpyLevel       *uint32              `json:"cpy_level"`
	Display        *uint64              `json:"display"`
	DisplayRate    *uint32              `json:"display_rate"`
	PayBlockTpl    *uint32              `json:"pay_block_tpl"`
	AppidBlock     *string              `json:"appid_block"`
	MusicpackAdv   *uint32              `json:"musicpack_advance"`
	IsOriginal     *uint32              `json:"is_original"`
	HashOffset     *domain.PreviewRange `json:"hash_offset"`
	HashMultitrack *string              `json:"hash_multitrack"`
	UnionCover     *string              `json:"union_cover"`
	Ogg128Hash     *string              `json:"ogg_128_hash"`
	Ogg128Size     *uint64              `json:"ogg_128_filesize"`
	Ogg320Hash     *string              `json:"ogg_320_hash"`
	Ogg320Size     *uint64              `json:"ogg_320_filesize"`
	SongnameSuffix *string              `json:"songname_suffix"`
	AudioPrivilege *uint32              `json:"audio_privilege"`
	FreeForAd      *uint32              `json:"free_for_ad"`
	FreeLimited    *uint32              `json:"free_limited"`
	VoiceAd        *wireVoiceAd         `json:"voice_ad"`
	Language       string               `json:"language"`
}

type wireVoiceAd struct {
	StartMS  *uint64 `json:"start_ms"`
	FileSize *uint64 `json:"filesize"`
	Hash     *string `json:"hash"`
}

// convertTransParam 对齐 WireTrans::convert（catalog_rights.rs:106-169）：
// 解码失败时 search.rs:324-327 丢弃权益与资源（Err(_) → (None, Vec::new())）。
func convertTransParam(raw any) (*domain.CatalogRights, []domain.AudioResource) {
	if raw == nil {
		return nil, []domain.AudioResource{}
	}
	var t wireTransParam
	if err := decodeFrom(raw, &t); err != nil {
		return nil, []domain.AudioResource{}
	}
	resources := []domain.AudioResource{}
	for _, entry := range []struct {
		quality string
		hash    *string
		size    *uint64
	}{
		{"ogg_128", t.Ogg128Hash, t.Ogg128Size},
		{"ogg_320", t.Ogg320Hash, t.Ogg320Size},
	} {
		if entry.hash == nil && entry.size == nil {
			continue
		}
		extension := "ogg"
		resources = append(resources, domain.AudioResource{
			Quality:   entry.quality,
			Hash:      entry.hash,
			SizeBytes: entry.size,
			Extension: &extension,
		})
	}
	rights := &domain.CatalogRights{
		QualityMap:          t.QualityMap,
		Classification:      t.Classification,
		IPMap:               t.IPMap,
		CopyrightAttributes: t.CpyAttr0,
		CopyrightScope:      t.CpyMap,
		CopyrightGrade:      t.CpyGrade,
		CopyrightLevel:      t.CpyLevel,
		DisplayCode:         t.Display,
		DisplayRate:         t.DisplayRate,
		PaymentTemplate:     t.PayBlockTpl,
		BlockedApplications: t.AppidBlock,
		OriginalityCode:     t.IsOriginal,
		AdvanceCode:         t.MusicpackAdv,
		Preview:             nonEmptyPreview(t.HashOffset),
		MultitrackHash:      t.HashMultitrack,
		CoverURL:            coverURLPtr(t.UnionCover),
		AudioPrivilege:      t.AudioPrivilege,
		FreeForAd:           t.FreeForAd,
		FreeLimited:         t.FreeLimited,
		VoiceAd:             convertVoiceAd(t.VoiceAd),
	}
	return rights, resources
}

func nonEmptyPreview(p *domain.PreviewRange) *domain.PreviewRange {
	if p != nil && p.IsEmpty() {
		return nil
	}
	return p
}

func coverURLPtr(value *string) *string {
	if value == nil {
		return nil
	}
	covered := domain.CoverURL(*value)
	return &covered
}

func convertVoiceAd(v *wireVoiceAd) *domain.VoiceAd {
	if v == nil {
		return nil
	}
	return &domain.VoiceAd{
		StartMS:   v.StartMS,
		SizeBytes: v.FileSize,
		Hash:      v.Hash,
	}
}
