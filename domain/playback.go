package domain

import "probe/domain/jsonutil"

// Quality 对齐 module/song_url_auth_merge.rs:10-22 的 snake_case 枚举。
// Automatic 是原始 hash 回退：tracker 收到归一化后的 "128"。
// quality/effect → tracker 字符串映射由 api/playback（M3）按
// song_url_auth.rs:104-126 实现，这里只保留枚举本身。
type Quality int

const (
	QualityStandard Quality = iota
	QualityHigher
	QualityFlac
	QualityHiRes
	QualityViperTape
	QualityViperClear
	QualityViperAtmos
	QualityAutomatic
)

// SoundEffect 对齐 module/song_url_auth_merge.rs:23-35（Default = None）。
type SoundEffect int

const (
	EffectNone SoundEffect = iota
	EffectPiano
	EffectVocal
	EffectAccompaniment
	EffectSubwoofer
	EffectAncient
	EffectSurnay
	EffectDj
)

// PlaybackSource 对齐 module/song_url_auth.rs:60-75。url/backupUrl 在 wire
// 上是数组；fileSize/bitRate/timeLength 是 camel-case wire 名，字段换名后
// 由 M3 的 wire 结构承接，这里保持 domain 形态。
type PlaybackSource struct {
	Hash               string   `json:"hash"`
	URLs               []string `json:"urls"`
	BackupURLs         []string `json:"backup_urls"`
	FileSizeBytes      *uint64  `json:"file_size_bytes"`
	BitRateBPS         *uint64  `json:"bit_rate_bps"`
	DurationMS         *uint64  `json:"duration_ms"`
	StandardDurationMS *uint64  `json:"standard_duration_ms"`
	Extension          string   `json:"extension"`
	FileName           string   `json:"file_name"`
	FileHead           *uint64  `json:"file_head"`
	Loudness           *float64 `json:"loudness"`
	Peak               *float64 `json:"peak"`
	Gain               *float64 `json:"gain"`
}

// DefaultOriginPage 是 song_url_auth_merge.rs:50-52 的 default_origin
// （serde default）；Query.OriginPage 为空时 M3 必须回退到这个值。
const DefaultOriginPage = "356753938,823673182,967485191"

// Query 对齐 module/song_url_auth_merge.rs:36-52 的入参契约。
// 校验规则（hash 长度 32 且全 ASCII hex）由 api/playback 线实现。
type Query struct {
	Hash          string
	OriginPage    string
	AlbumID       uint64
	SongID        uint64
	Quality       Quality
	OmitOgg       bool
	Effect        SoundEffect
	Authorization *string
}

func (x *PlaybackSource) UnmarshalJSON(data []byte) error { return jsonutil.Decode(data, x) }
