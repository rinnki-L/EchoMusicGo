package domain

import "probe/domain/jsonutil"

// VerificationConfiguration 对齐 domain.rs:3-18：验证配置与支持的登录挑战
// 种类。会话标识只留在内存里；Debug 输出与任意 provider URL 都不外泄。
type VerificationConfiguration struct {
	Provider         string           `json:"provider"`
	Vendor           string           `json:"vendor"`
	AppID            string           `json:"app_id"`
	DisplayMessage   string           `json:"display_message"`
	VerificationType uint32           `json:"verification_type"`
	AvailableTypes   []uint32         `json:"available_types"`
	BusinessID       *uint64          `json:"business_id"`
	SessionID        *string          `json:"session_id"`
	PartnerStatus    map[string]int64 `json:"partner_status"`
	// ProtocolFlag 原样保留观察到的协议标志，不推断未成文含义。
	ProtocolFlag *uint32 `json:"protocol_flag"`
}

// LibraryPlaylistChange 对齐 domain.rs:249-263：成功变更可能缺同步元数据；
// 可选事实保持未知，独立读取刷新模型，不重复批准写入。
type LibraryPlaylistChange struct {
	UserID               *uint64 `json:"user_id"`
	CloudListID          *uint64 `json:"cloud_list_id"`
	PreviousTotalRevision *uint64 `json:"previous_total_revision"`
	TotalRevision        *uint64 `json:"total_revision"`
	PlaylistCount        *uint64 `json:"playlist_count"`
	// ProviderStatus 是嵌套的 provider 标志，与信封成功无关。
	ProviderStatus *uint32 `json:"provider_status"`
	ResourceCode   *int64  `json:"resource_code"`
	CoverURL       *string `json:"cover_url,omitempty"`
}

// TrackWriteOutcome 对齐 domain.rs:264-270。
type TrackWriteOutcome struct {
	Position     *uint32 `json:"position"`
	FileID       *uint64 `json:"file_id"`
	SongID       *uint64 `json:"song_id"`
	ResourceCode *int64  `json:"resource_code"`
}

// CloudTrackChange 对齐 domain.rs:271-282。Option<Vec<T>> → 指针 slice。
type CloudTrackChange struct {
	UserID          *uint64             `json:"user_id"`
	CloudListID     *uint64             `json:"cloud_list_id"`
	// ProviderStatus 是 provider 的嵌套操作标志，区别于信封成功与逐条 code。
	ProviderStatus  *uint32             `json:"provider_status"`
	PreviousRevision *uint64            `json:"previous_revision"`
	Revision        *uint64             `json:"revision"`
	SongCount       *uint64             `json:"song_count"`
	Outcomes        *[]TrackWriteOutcome `json:"outcomes"`
	ReplacedFileIDs *[]*uint64          `json:"replaced_file_ids"`
}

func (x *VerificationConfiguration) UnmarshalJSON(data []byte) error {
	return jsonutil.Decode(data, x)
}
func (x *LibraryPlaylistChange) UnmarshalJSON(data []byte) error { return jsonutil.Decode(data, x) }
func (x *TrackWriteOutcome) UnmarshalJSON(data []byte) error     { return jsonutil.Decode(data, x) }
func (x *CloudTrackChange) UnmarshalJSON(data []byte) error      { return jsonutil.Decode(data, x) }
