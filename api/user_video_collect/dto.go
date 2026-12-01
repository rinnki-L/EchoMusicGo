package user_video_collect

import "probe/domain"

// VideoVariant 对齐 user_video_collect.rs 的 VideoVariant。
type VideoVariant struct {
	Quality   string  `json:"quality"`
	Hash      *string `json:"hash"`
	SizeBytes *uint64 `json:"size_bytes"`
}

// VideoRelatedSong 对齐 VideoRelatedSong。
type VideoRelatedSong struct {
	AlbumAudioID   *uint64 `json:"album_audio_id"`
	AudioHash      *string `json:"audio_hash"`
	Name           *string `json:"name"`
	Artist         *string `json:"artist"`
	CoverURL       *string `json:"cover_url"`
	OriginalCode   *uint32 `json:"original_code"`
	VipCode        *uint32 `json:"vip_code"`
	Privilege      *uint32 `json:"privilege"`
	LikeRate       *uint64 `json:"like_rate"`
	StartPositionM *uint64 `json:"start_position_ms"`
}

// VideoSummary 对齐 VideoSummary。
type VideoSummary struct {
	ID               *uint64           `json:"id"`
	PreviousID       *uint64           `json:"previous_id"`
	Title            string            `json:"title"`
	Artist           string            `json:"artist"`
	Provider         string            `json:"provider"`
	CoverURL         string            `json:"cover_url"`
	PreviewSizeBytes *uint64           `json:"preview_size_bytes"`
	DurationMS       *uint64           `json:"duration_ms"`
	CollectedAtSec   *uint64           `json:"collected_at_seconds"`
	Published        *uint32           `json:"published"`
	Short            *uint32           `json:"short"`
	AuthorID         *uint64           `json:"author_id"`
	AuthorAvatarURL  *string           `json:"author_avatar_url"`
	Remark           string            `json:"remark"`
	Intro            string            `json:"intro"`
	RelateSongID     *string           `json:"relate_song_id"`
	RelatedSong      *VideoRelatedSong `json:"related_song"`
	Variants         []VideoVariant    `json:"variants"`
}

// VideoPage 对齐 VideoPage。
type VideoPage struct {
	Page     domain.Page[VideoSummary] `json:"page"`
	Revision *uint64                   `json:"revision"`
}
