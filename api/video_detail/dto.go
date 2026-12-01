package video_detail

// Video 对齐 util/video.rs:31-53。sources 是 h264/h265/mkv 三组分辨率的合并。
type Video struct {
	ID                 *uint64        `json:"id"`
	SongID             *uint64        `json:"song_id"`
	Title              string         `json:"title"`
	Artist             string         `json:"artist"`
	Artists            []Artist       `json:"artists"`
	CoverURL           string         `json:"cover_url"`
	Description        string         `json:"description"`
	PublishedAt        string         `json:"published_at"`
	DurationMS         *uint64        `json:"duration_ms"`
	PlayCount          *uint64        `json:"play_count"`
	CollectionCount    *uint64        `json:"collection_count"`
	DownloadCount      *uint64        `json:"download_count"`
	RecommendationCode *uint32        `json:"recommendation_code"`
	Sources            []Source       `json:"sources"`
	Encodings          []Encoding     `json:"encodings"`
	Tags               []Tag          `json:"tags"`
	Edition            string         `json:"edition"`
	Extension          map[string]any `json:"extension"`
}

// Artist 对齐 util/video.rs:14-20。
type Artist struct {
	ID        *uint64 `json:"id"`
	Name      string  `json:"name"`
	AvatarURL string  `json:"avatar_url"`
}

// Source 对齐 util/video.rs:21-30。
type Source struct {
	Hash      string  `json:"hash"`
	Quality   string  `json:"quality"`
	Codec     string  `json:"codec"`
	Width     *uint64 `json:"width"`
	Height    *uint64 `json:"height"`
	SizeBytes *uint64 `json:"size_bytes"`
	BitRate   *uint64 `json:"bit_rate"`
}

// Encoding 对齐 util/video.rs:62-66。
type Encoding struct {
	Codec string      `json:"codec"`
	Facts Resolutions `json:"facts"`
}

// Tag 对齐 util/video.rs:67-75。
type Tag struct {
	TagID   *uint64 `json:"tag_id"`
	TagName string  `json:"tag_name"`
}

// Resolutions 对齐 util/video.rs:76-146 的 ld/sd/hd/fhd/qhd 五档。
type Resolutions struct {
	LdHash      string  `json:"ld_hash"`
	LdWidth     *uint64 `json:"ld_width"`
	LdHeight    *uint64 `json:"ld_height"`
	LdFilesize  *uint64 `json:"ld_filesize"`
	LdBitrate   *uint64 `json:"ld_bitrate"`
	SdHash      string  `json:"sd_hash"`
	SdWidth     *uint64 `json:"sd_width"`
	SdHeight    *uint64 `json:"sd_height"`
	SdFilesize  *uint64 `json:"sd_filesize"`
	SdBitrate   *uint64 `json:"sd_bitrate"`
	HdHash      string  `json:"hd_hash"`
	HdWidth     *uint64 `json:"hd_width"`
	HdHeight    *uint64 `json:"hd_height"`
	HdFilesize  *uint64 `json:"hd_filesize"`
	HdBitrate   *uint64 `json:"hd_bitrate"`
	FhdHash     string  `json:"fhd_hash"`
	FhdWidth    *uint64 `json:"fhd_width"`
	FhdHeight   *uint64 `json:"fhd_height"`
	FhdFilesize *uint64 `json:"fhd_filesize"`
	FhdBitrate  *uint64 `json:"fhd_bitrate"`
	QhdHash     string  `json:"qhd_hash"`
	QhdWidth    *uint64 `json:"qhd_width"`
	QhdHeight   *uint64 `json:"qhd_height"`
	QhdFilesize *uint64 `json:"qhd_filesize"`
	QhdBitrate  *uint64 `json:"qhd_bitrate"`
}
