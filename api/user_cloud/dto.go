// Package user_cloud 对应上游 crates/echo-api/src/module/user_cloud.rs：
// 当前账号云盘列表（/v1/get_list，分页）。请求走 playlist AES-CBC 信封 +
// RSA portrait，无 Android 签名（user_cloud.rs:1-3）。
//
// 本包同时导出 del/upload/match 复用的传输构件：CloudCounters（配额计数，
// 上游 user_cloud.rs:28-72）、TransportParams（mcloudservice query 参数，
// user_cloud.rs:330-343）、McloudMode（request_mcloud = cloud + clear_defaults，
// request.rs:449-462）、DecryptOrPlain（解密失败回退明文协议错误体，
// user_cloud_del.rs:100-110 / user_cloud_upload.rs:234-243）、Remaining
// （对应 #[serde(flatten)] 扩展键捕获）。
package user_cloud

import "probe/domain"

// CloudCounters 对齐 user_cloud.rs:28-72：配额计数字段保留 provider 拼写
// （list_ver / availble_size 的拼写错误原样保留）。
type CloudCounters struct {
	ListCount      *uint64             `json:"list_count"`
	ListRevision   *uint64             `json:"list_ver"`
	UsedBytes      *uint64             `json:"used_size"`
	AvailableBytes *uint64             `json:"availble_size"`
	MaxBytes       *uint64             `json:"max_size"`
	UserType       *uint32             `json:"user_type"`
	TypeSize       *map[string]*uint64 `json:"type_size"`
}

// CloudSongMetadata 对齐 user_cloud.rs:263-266：云盘行只带歌手详情。
type CloudSongMetadata struct {
	Artists []domain.ArtistDetail `json:"artists"`
}

// CloudFileTrack 对齐 user_cloud.rs:267-289。file_id 是删除身份，
// 歌曲 ID 是 playback 用的 album-audio 身份，二者不可互换。
type CloudFileTrack struct {
	Metadata           CloudSongMetadata  `json:"metadata"`
	SourceFileName     string             `json:"source_file_name"`
	Song               domain.SongSummary `json:"song"`
	FileID             *uint64            `json:"file_id"`
	AddedAtSeconds     *uint64            `json:"added_at_seconds"`
	SortIndex          *int64             `json:"sort_index"`
	SizeBytes          *uint64            `json:"size_bytes"`
	BitRateBPS         *uint64            `json:"bit_rate_bps"`
	Extension          string             `json:"extension"`
	HashStd            string             `json:"hash_std"`
	AudioID            *uint64            `json:"audio_id"`
	KmrAlbumAudioID    *uint64            `json:"kmr_album_audio_id"`
	AlbumCategory      *uint32            `json:"album_category"`
	AlbumPublishedCode *uint32            `json:"album_published_code"`
	AlbumPublishedAt   string             `json:"album_published_at"`
	MvID               string             `json:"mv_id"`
	MvHash             string             `json:"mv_hash"`
	MvType             *uint32            `json:"mv_type"`
	MvTrack            string             `json:"mv_track"`
	ProviderExtension  any                `json:"provider_extension"`
}

// CloudFilesPage 对齐 user_cloud.rs:291-295。
type CloudFilesPage struct {
	Page     domain.Page[CloudFileTrack] `json:"page"`
	Counters CloudCounters               `json:"counters"`
}
