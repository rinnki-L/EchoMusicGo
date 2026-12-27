package domain

import (
	"encoding/json"
	"strings"

	"probe/domain/jsonutil"
)

// DiscoverySong 对齐 domain/discovery.rs:6-17（#[serde(flatten)] → 嵌入）。
type DiscoverySong struct {
	SongSummary              // #[serde(flatten)]
	Metadata    SongMetadata `json:"metadata"`
}

// SongMetadata 对齐 domain/discovery.rs:18-49。
type SongMetadata struct {
	AudioID           *uint64 `json:"audio_id"`
	OriginalTitle     *string `json:"original_title"`
	OfficialTitle     *string `json:"official_title"`
	TitleSuffix       *string `json:"title_suffix"`
	AlbumAudioRemark  string  `json:"album_audio_remark"`
	SourceFileName    string  `json:"source_file_name"`
	Language          *string `json:"language"`
	PublishedAt       *string `json:"published_at"`
	PublicationCode   *uint32 `json:"publication_code"`
	OriginalityCode   *uint32 `json:"originality_code"`
	HasAccompaniment  *bool   `json:"has_accompaniment"`
	AccompanimentCode *uint32 `json:"accompaniment_code"`
	// RelatedGoodsExtension / ProviderExtension 是独立的未建模 provider 数据，
	// 不是已映射目录事实的替代品（discovery.rs:32-37）。
	RelatedGoodsExtension json.RawMessage    `json:"related_goods_extension"`
	ProviderExtension     json.RawMessage    `json:"provider_extension"`
	PaymentType           *uint32            `json:"payment_type"`
	FailureCode           *uint32            `json:"failure_code"`
	OldCopyrightCode      *uint32            `json:"old_copyright_code"`
	Rights                CatalogRights      `json:"rights"`
	Resources             []AudioResource    `json:"resources"`
	Videos                []VideoReference   `json:"videos"`
	Tags                  []SongTag          `json:"tags"`
	IPTags                []SongTag          `json:"ip_tags"`
	Recommendation        RecommendationText `json:"recommendation"`
	Ranking               *RankingPosition   `json:"ranking"`
	Artists               []ArtistDetail     `json:"artists"`
	RelatedVersions       []RelatedVersion   `json:"related_versions"`
}

// AudioResource 对齐 domain/discovery.rs:50-62。
type AudioResource struct {
	Quality        string  `json:"quality"`
	Hash           *string `json:"hash"`
	SizeBytes      *uint64 `json:"size_bytes"`
	DurationMS     *uint64 `json:"duration_ms"`
	BitRateBPS     *uint64 `json:"bit_rate_bps"`
	Extension      *string `json:"extension"`
	Privilege      *uint32 `json:"privilege"`
	PaymentType    *uint32 `json:"payment_type"`
	FailureCode    *uint32 `json:"failure_code"`
	DownloadStatus *uint32 `json:"download_status"`
}

// CatalogSongFacts 对齐 domain/discovery.rs:64-75：歌曲行共享的最小目录事实。
// 权益与资源可供徽标、过滤器和队列快照使用；权益码只是展示事实，
// 不是伪造的播放授权（discovery.rs:1-2）。
type CatalogSongFacts struct {
	PaymentType      *uint32         `json:"payment_type"`
	FailureCode      *uint32         `json:"failure_code"`
	OldCopyrightCode *uint32         `json:"old_copyright_code"`
	OriginalityCode  *uint32         `json:"originality_code"`
	Rights           *CatalogRights  `json:"rights"`
	Resources        []AudioResource `json:"resources"`
}

// VideoReference 对齐 domain/discovery.rs:76-84。
type VideoReference struct {
	ID         *string `json:"id"`
	Hash       *string `json:"hash"`
	Kind       *uint32 `json:"kind"`
	Track      *string `json:"track"`
	DurationMS *uint64 `json:"duration_ms"`
	SizeBytes  *uint64 `json:"size_bytes"`
}

// ArtistDetail 对齐 domain/discovery.rs:85-91。
type ArtistDetail struct {
	ID              *uint64 `json:"id"`
	Name            string  `json:"name"`
	AvatarURL       *string `json:"avatar_url"`
	PublicationCode *uint32 `json:"publication_code"`
}

// SongTag 对齐 domain/discovery.rs:92-97。
type SongTag struct {
	ID       *string `json:"id"`
	Name     *string `json:"name"`
	ParentID *string `json:"parent_id"`
}

// RecommendationCurator 对齐 domain/discovery.rs:98-103。
type RecommendationCurator struct {
	ID        *uint64 `json:"id"`
	Name      string  `json:"name"`
	AvatarURL string  `json:"avatar_url"`
}

// RecommendationText 对齐 domain/discovery.rs:104-113。
type RecommendationText struct {
	Headline   string                 `json:"headline"`
	Detail     string                 `json:"detail"`
	RankLabel  *string                `json:"rank_label"`
	Curator    *RecommendationCurator `json:"curator,omitempty"`
	ArtworkURL *string                `json:"artwork_url,omitempty"`
}

// RankingPosition 对齐 domain/discovery.rs:114-125。
type RankingPosition struct {
	RankID                   string  `json:"rank_id"`
	Issue                    string  `json:"issue"`
	RankCID                  *uint64 `json:"rank_cid"`
	Position                 *int64  `json:"position"`
	PreviousPosition         *int64  `json:"previous_position"`
	OriginalPosition         *int64  `json:"original_position"`
	PreviousOriginalPosition *int64  `json:"previous_original_position"`
	Change                   *int64  `json:"change"`
	PublishedAt              string  `json:"published_at"`
}

// CatalogRights 对齐 domain/discovery.rs:126-148。上游引用
// module/privilege_lite.rs 的 QualityMap/PreviewRange；为了不反向依赖
// api 层，这两个类型按 privilege_lite.rs:114-156 原样落在 domain 包。
type CatalogRights struct {
	QualityMap *QualityMap `json:"quality_map"`
	// Classification 值可空：单条坏值不丢弃其余已知条目（契约 §5）。
	Classification      *map[string]*uint64 `json:"classification"`
	IPMap               *EncodedMap         `json:"ip_map"`
	CopyrightAttributes *uint64             `json:"copyright_attributes"`
	CopyrightScope      *string             `json:"copyright_scope"`
	CopyrightGrade      *uint32             `json:"copyright_grade"`
	CopyrightLevel      *uint32             `json:"copyright_level"`
	DisplayCode         *uint64             `json:"display_code"`
	DisplayRate         *uint32             `json:"display_rate"`
	PaymentTemplate     *uint32             `json:"payment_template"`
	BlockedApplications *string             `json:"blocked_applications"`
	OriginalityCode     *uint32             `json:"originality_code"`
	AdvanceCode         *uint32             `json:"advance_code"`
	Preview             *PreviewRange       `json:"preview"`
	MultitrackHash      *string             `json:"multitrack_hash"`
	CoverURL            *string             `json:"cover_url"`
	AudioPrivilege      *uint32             `json:"audio_privilege"`
	FreeForAd           *uint32             `json:"free_for_ad"`
	FreeLimited         *uint32             `json:"free_limited"`
	VoiceAd             *VoiceAd            `json:"voice_ad"`
}

// VoiceAd 对齐 domain/discovery.rs:149-154。
type VoiceAd struct {
	StartMS   *uint64 `json:"start_ms"`
	SizeBytes *uint64 `json:"size_bytes"`
	Hash      *string `json:"hash"`
}

// EncodedMap 对齐 domain/discovery.rs:155-164：attr0 走精确数字解码
// （真实 ipmap.attr0 是整数 token 与科学计数法），bits 保留文本。
type EncodedMap struct {
	Attr0 *uint64 `json:"attr0"`
	Bits  *string `json:"bits"`
}

// RelatedVersion 对齐 domain/discovery.rs:166-171。
type RelatedVersion struct {
	AlbumAudioID string  `json:"album_audio_id"`
	Remark       string  `json:"remark"`
	Kind         *uint32 `json:"kind"`
}

// QualityMap 对齐 module/privilege_lite.rs:142-156。
type QualityMap struct {
	Attr0 *uint64 `json:"attr0"`
	Attr1 *uint64 `json:"attr1"`
	Bits  *string `json:"bits"`
}

// PreviewRange 对齐 module/privilege_lite.rs:114-141。
type PreviewRange struct {
	StartByte  *uint64 `json:"start_byte"`
	EndByte    *uint64 `json:"end_byte"`
	StartMS    *uint64 `json:"start_ms"`
	EndMS      *uint64 `json:"end_ms"`
	OffsetHash *string `json:"offset_hash"`
	FileType   *uint32 `json:"file_type"`
	ClipHash   *string `json:"clip_hash"`
}

// IsEmpty 对齐 privilege_lite.rs:131-141。
func (p *PreviewRange) IsEmpty() bool {
	if p == nil {
		return true
	}
	return p.StartByte == nil && p.EndByte == nil && p.StartMS == nil && p.EndMS == nil &&
		p.OffsetHash == nil && p.FileType == nil && p.ClipHash == nil
}

// EncodedFile 对齐 module/privilege_lite.rs 的 EncodedFile（ogg 标准/高清档）。
type EncodedFile struct {
	Hash      *string `json:"hash"`
	SizeBytes *uint64 `json:"size_bytes"`
}

// QualityVariant 对齐 module/privilege_lite.rs 的 QualityVariant：一档音质的
// 权益与编码事实。注意 service_status/failure_code 是原始码，不据此判可播放。
type QualityVariant struct {
	Message       string  `json:"message"`
	ErrorCode     *int64  `json:"error_code"`
	Hash          string  `json:"hash"`
	Quality       string  `json:"quality"`
	Level         *uint32 `json:"level"`
	Privilege     *uint32 `json:"privilege"`
	ServiceStatus *uint32 `json:"service_status"`
	FailureCode   *uint32 `json:"failure_code"`
	PaymentType   *uint32 `json:"payment_type"`
	PriceUnits    *uint32 `json:"price_units"`
	DurationMS    *uint64 `json:"duration_ms"`
	SizeBytes     *uint64 `json:"size_bytes"`
	BitRateBPS    *uint64 `json:"bit_rate_bps"`
	Extension     string  `json:"extension"`
	CoverURL      string  `json:"cover_url"`
}

// ResourcePrivileges 对齐 module/privilege_lite.rs 的 ResourcePrivileges：
// 一条媒体资源各档音质权限。PresentationExtension 保留 trans_param 未建模键。
type ResourcePrivileges struct {
	ID                    *uint64                    `json:"id"`
	AlbumID               string                     `json:"album_id"`
	SongID                *uint64                    `json:"song_id"`
	Hash                  string                     `json:"hash"`
	DisplayName           string                     `json:"display_name"`
	ArtistText            string                     `json:"artist_text"`
	AlbumTitle            *string                    `json:"album_title"`
	Primary               QualityVariant             `json:"primary"`
	Variants              []QualityVariant           `json:"variants"`
	OGGStandard           *EncodedFile               `json:"ogg_standard"`
	OGGHigh               *EncodedFile               `json:"ogg_high"`
	Preview               *PreviewRange              `json:"preview"`
	QualityMap            *QualityMap                `json:"quality_map"`
	ResourceError         *int64                     `json:"resource_error"`
	ResourceMessage       string                     `json:"resource_message"`
	Language              string                     `json:"language"`
	PresentationExtension map[string]json.RawMessage `json:"presentation_extension"`
}

// CoverURL 对齐 domain.rs:182-184 的 cover_url：{size} 模板替换成 240。
func CoverURL(template string) string {
	return strings.ReplaceAll(template, "{size}", "240")
}

func (x *DiscoverySong) UnmarshalJSON(data []byte) error         { return jsonutil.Decode(data, x) }
func (x *SongMetadata) UnmarshalJSON(data []byte) error          { return jsonutil.Decode(data, x) }
func (x *AudioResource) UnmarshalJSON(data []byte) error         { return jsonutil.Decode(data, x) }
func (x *CatalogSongFacts) UnmarshalJSON(data []byte) error      { return jsonutil.Decode(data, x) }
func (x *VideoReference) UnmarshalJSON(data []byte) error        { return jsonutil.Decode(data, x) }
func (x *ArtistDetail) UnmarshalJSON(data []byte) error          { return jsonutil.Decode(data, x) }
func (x *SongTag) UnmarshalJSON(data []byte) error               { return jsonutil.Decode(data, x) }
func (x *RecommendationCurator) UnmarshalJSON(data []byte) error { return jsonutil.Decode(data, x) }
func (x *RecommendationText) UnmarshalJSON(data []byte) error    { return jsonutil.Decode(data, x) }
func (x *RankingPosition) UnmarshalJSON(data []byte) error       { return jsonutil.Decode(data, x) }
func (x *CatalogRights) UnmarshalJSON(data []byte) error         { return jsonutil.Decode(data, x) }
func (x *VoiceAd) UnmarshalJSON(data []byte) error               { return jsonutil.Decode(data, x) }
func (x *EncodedMap) UnmarshalJSON(data []byte) error            { return jsonutil.Decode(data, x) }
func (x *RelatedVersion) UnmarshalJSON(data []byte) error        { return jsonutil.Decode(data, x) }
func (x *QualityMap) UnmarshalJSON(data []byte) error            { return jsonutil.Decode(data, x) }
func (x *PreviewRange) UnmarshalJSON(data []byte) error          { return jsonutil.Decode(data, x) }
