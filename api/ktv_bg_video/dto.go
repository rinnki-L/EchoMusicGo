package ktv_bg_video

// KtvVideo 对齐 ktv_bg_video.rs:46-63：一首歌的 KTV 背景视频（可为空 URL）。
// ProviderExtension 原样携带上游 item，便于诊断与将来扩展。
type KtvVideo struct {
	SongID            uint64   `json:"song_id"`
	VideoID           uint64   `json:"video_id"`
	DurationMS        uint64   `json:"duration_ms"`
	Backup            *bool    `json:"backup,omitempty"`
	AudioStartMS      uint64   `json:"audio_start_ms"`
	AudioEndMS        uint64   `json:"audio_end_ms"`
	VideoStartMS      uint64   `json:"video_start_ms"`
	VideoEndMS        uint64   `json:"video_end_ms"`
	URLs              []string `json:"urls"`
	ProviderExtension any      `json:"provider_extension,omitempty"`
}
