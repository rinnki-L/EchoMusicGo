package user_purchased_songs

// wire 字段照抄上游 user_purchased_songs.rs:24-99；flatten 的未知字段
// 由 convert 从原始 map 收集，不在这里声明。
type wireData struct {
	Total *uint64   `json:"total"`
	Goods []wireRow `json:"goods"`
}

type wireRow struct {
	AlbumAudioID *uint64   `json:"album_audio_id"`
	AlbumID      *uint64   `json:"album_id"`
	Hash         string    `json:"hash"`
	Songname     string    `json:"songname"`
	AlbumCover   string    `json:"album_cover"`
	AuthorName   string    `json:"author_name"`
	AuthorAvatar string    `json:"author_avatar"`
	Audio        wireAudio `json:"audio_info"`
}

type wireAudio struct {
	Hash128       string         `json:"hash_128"`
	Hash320       string         `json:"hash_320"`
	HashFlac      string         `json:"hash_flac"`
	HashHigh      string         `json:"hash_high"`
	Filesize128   *uint64        `json:"filesize_128"`
	Filesize320   *uint64        `json:"filesize_320"`
	FilesizeFlac  *uint64        `json:"filesize_flac"`
	FilesizeHigh  *uint64        `json:"filesize_high"`
	Privilege128  *uint32        `json:"privilege_128"`
	Privilege320  *uint32        `json:"privilege_320"`
	PrivilegeFlac *uint32        `json:"privilege_flac"`
	PrivilegeHigh *uint32        `json:"privilege_high"`
	Name          string         `json:"name"`
	AlbumName     string         `json:"album_name"`
	AlbumID       *uint64        `json:"album_id"`
	Duration      *uint64        `json:"duration"`
	Bitrate       *uint64        `json:"bitrate"`
	PayType       *uint32        `json:"pay_type"`
	OldCpy        *uint32        `json:"old_cpy"`
	FailProcess   *uint32        `json:"fail_process"`
	TransParam    map[string]any `json:"trans_param"`
}

var (
	rowKnownKeys   = []string{"album_audio_id", "album_id", "hash", "songname", "album_cover", "author_name", "author_avatar", "audio_info"}
	audioKnownKeys = []string{
		"hash_128", "hash_320", "hash_flac", "hash_high",
		"filesize_128", "filesize_320", "filesize_flac", "filesize_high",
		"privilege_128", "privilege_320", "privilege_flac", "privilege_high",
		"name", "album_name", "album_id", "duration", "bitrate",
		"pay_type", "old_cpy", "fail_process", "trans_param",
	}
)
