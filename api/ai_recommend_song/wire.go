// Package ai_recommend_song 对应上游 module/ai_recommend_song.rs（AI 免费听推荐）。
package ai_recommend_song

import "encoding/json"

// wire 对齐 ai_recommend_song.rs:17-25。
type wire struct {
	Status  uint32          `json:"status"`
	Errcode int64           `json:"errcode"`
	Data    json.RawMessage `json:"data"`
}

// wireData 对齐 ai_recommend_song.rs:26-32。
type wireData struct {
	CardInfo *CardInfo         `json:"card_info"`
	List     []json.RawMessage `json:"list"`
}

// CardInfo 对齐 ai_recommend_song.rs:33-39。
type CardInfo struct {
	CardTitle string  `json:"card_title"`
	CardID    *uint64 `json:"card_id"`
}

// wireSong 对齐 ai_recommend_song.rs:40-86。
type wireSong struct {
	MixSongID        string       `json:"mixsongid"`
	AlbumAudioID     string       `json:"album_audio_id"`
	AudioID          *uint64      `json:"audio_id"`
	Songname         string       `json:"songname"`
	AuthorName       string       `json:"author_name"`
	Filename         string       `json:"filename"`
	OriAudioName     string       `json:"ori_audio_name"`
	OfficialSongname string       `json:"official_songname"`
	SuffixAudioName  string       `json:"suffix_audio_name"`
	RecInfo          string       `json:"rec_info"`
	NickName         string       `json:"nick_name"`
	UserID           *uint64      `json:"userid"`
	UserPic          string       `json:"user_pic"`
	CoverPic         string       `json:"cover_pic"`
	Pic              string       `json:"pic"`
	PublishDate      string       `json:"publish_date"`
	Language         string       `json:"language"`
	IsPublish        *uint32      `json:"is_publish"`
	IsOriginal       *uint32      `json:"is_original"`
	AlbumInfo        wireAlbum    `json:"album_info"`
	Authors          []wireAuthor `json:"authors"`
	AudioInfo        wireAudio    `json:"audio_info"`
}

// wireAlbum 对齐 ai_recommend_song.rs:87-95。
type wireAlbum struct {
	AlbumID      string `json:"album_id"`
	AlbumName    string `json:"album_name"`
	SizableCover string `json:"sizable_cover"`
}

// wireAuthor 对齐 ai_recommend_song.rs:96-106。
type wireAuthor struct {
	AuthorID      *uint64 `json:"author_id"`
	AuthorName    string  `json:"author_name"`
	IsPublish     *uint32 `json:"is_publish"`
	SizableAvatar string  `json:"sizable_avatar"`
}

// wireAudio 对齐 ai_recommend_song.rs:107-227。
type wireAudio struct {
	Hash                   string  `json:"hash"`
	Hash128                string  `json:"hash_128"`
	Hash320                string  `json:"hash_320"`
	HashFlac               string  `json:"hash_flac"`
	HashHigh               string  `json:"hash_high"`
	HashSuper              string  `json:"hash_super"`
	HashDolby448           string  `json:"hash_dolby_448"`
	HashDolby640           string  `json:"hash_dolby_640"`
	HashDolby768           string  `json:"hash_dolby_768"`
	HashMultichannel       string  `json:"hash_multichannel"`
	HashVinylrecord        string  `json:"hash_vinylrecord"`
	Filesize128            *uint64 `json:"filesize_128"`
	Filesize320            *uint64 `json:"filesize_320"`
	FilesizeFlac           *uint64 `json:"filesize_flac"`
	FilesizeHigh           *uint64 `json:"filesize_high"`
	FilesizeSuper          *uint64 `json:"filesize_super"`
	FilesizeDolby448       *uint64 `json:"filesize_dolby_448"`
	FilesizeDolby640       *uint64 `json:"filesize_dolby_640"`
	FilesizeDolby768       *uint64 `json:"filesize_dolby_768"`
	FilesizeMultichannel   *uint64 `json:"filesize_multichannel"`
	FilesizeVinylrecord    *uint64 `json:"filesize_vinylrecord"`
	Timelength             *uint64 `json:"timelength"`
	Timelength128          *uint64 `json:"timelength_128"`
	Timelength320          *uint64 `json:"timelength_320"`
	TimelengthFlac         *uint64 `json:"timelength_flac"`
	TimelengthHigh         *uint64 `json:"timelength_high"`
	TimelengthSuper        *uint64 `json:"timelength_super"`
	TimelengthDolby448     *uint64 `json:"timelength_dolby_448"`
	TimelengthDolby640     *uint64 `json:"timelength_dolby_640"`
	TimelengthDolby768     *uint64 `json:"timelength_dolby_768"`
	TimelengthMultichannel *uint64 `json:"timelength_multichannel"`
	TimelengthVinylrecord  *uint64 `json:"timelength_vinylrecord"`
	Privilege              *uint32 `json:"privilege"`
	Privilege128           *uint32 `json:"privilege_128"`
	Privilege320           *uint32 `json:"privilege_320"`
	PrivilegeFlac          *uint32 `json:"privilege_flac"`
	PrivilegeHigh          *uint32 `json:"privilege_high"`
	PrivilegeSuper         *uint32 `json:"privilege_super"`
	PrivilegeDolby448      *uint32 `json:"privilege_dolby_448"`
	PrivilegeDolby640      *uint32 `json:"privilege_dolby_640"`
	PrivilegeDolby768      *uint32 `json:"privilege_dolby_768"`
	PrivilegeMultichannel  *uint32 `json:"privilege_multichannel"`
	PrivilegeVinylrecord   *uint32 `json:"privilege_vinylrecord"`
	Bitrate                *uint64 `json:"bitrate"`
	BitrateFlac            *uint64 `json:"bitrate_flac"`
	BitrateHigh            *uint64 `json:"bitrate_high"`
	BitrateSuper           *uint64 `json:"bitrate_super"`
	BitrateDolby448        *uint64 `json:"bitrate_dolby_448"`
	BitrateDolby640        *uint64 `json:"bitrate_dolby_640"`
	BitrateDolby768        *uint64 `json:"bitrate_dolby_768"`
	BitrateMultichannel    *uint64 `json:"bitrate_multichannel"`
	BitrateVinylrecord     *uint64 `json:"bitrate_vinylrecord"`
	Extname                string  `json:"extname"`
	ExtnameSuper           string  `json:"extname_super"`
	PayType                *uint32 `json:"pay_type"`
	FailProcess            *uint32 `json:"fail_process"`
	OldCpy                 *uint32 `json:"old_cpy"`
	AudioID                *uint64 `json:"audio_id"`
	TransParam             any     `json:"trans_param"`
}

const (
	songKeyMixSongID        = "mixsongid"
	songKeyAlbumAudioID     = "album_audio_id"
	songKeyAudioID          = "audio_id"
	songKeySongname         = "songname"
	songKeyAuthorName       = "author_name"
	songKeyFilename         = "filename"
	songKeyOriAudioName     = "ori_audio_name"
	songKeyOfficialSongname = "official_songname"
	songKeySuffixAudioName  = "suffix_audio_name"
	songKeyRecInfo          = "rec_info"
	songKeyNickName         = "nick_name"
	songKeyUserID           = "userid"
	songKeyUserPic          = "user_pic"
	songKeyPublishDate      = "publish_date"
	songKeyLanguage         = "language"
	songKeyIsPublish        = "is_publish"
	songKeyIsOriginal       = "is_original"
	songKeyAuthors          = "authors"
)

// songKeys 对齐 ai_recommend_song.rs:235-254 的 SONG_KEYS。
var songKeys = []string{
	songKeyMixSongID, songKeyAlbumAudioID, songKeyAudioID, songKeySongname, songKeyAuthorName,
	songKeyFilename, songKeyOriAudioName, songKeyOfficialSongname, songKeySuffixAudioName,
	songKeyRecInfo, songKeyNickName, songKeyUserID, songKeyUserPic, songKeyPublishDate,
	songKeyLanguage, songKeyIsPublish, songKeyIsOriginal, songKeyAuthors,
}

// audioKeys 对齐 ai_recommend_song.rs:255-314 的 AUDIO_KEYS。
var audioKeys = []string{
	"hash", "hash_128", "hash_320", "hash_flac", "hash_high", "hash_super",
	"hash_dolby_448", "hash_dolby_640", "hash_dolby_768", "hash_multichannel", "hash_vinylrecord",
	"filesize_128", "filesize_320", "filesize_flac", "filesize_high", "filesize_super",
	"filesize_dolby_448", "filesize_dolby_640", "filesize_dolby_768", "filesize_multichannel",
	"filesize_vinylrecord", "timelength", "timelength_128", "timelength_320", "timelength_flac",
	"timelength_high", "timelength_super", "timelength_dolby_448", "timelength_dolby_640",
	"timelength_dolby_768", "timelength_multichannel", "timelength_vinylrecord",
	"privilege", "privilege_128", "privilege_320", "privilege_flac", "privilege_high",
	"privilege_super", "privilege_dolby_448", "privilege_dolby_640", "privilege_dolby_768",
	"privilege_multichannel", "privilege_vinylrecord", "bitrate", "bitrate_flac", "bitrate_high",
	"bitrate_super", "bitrate_dolby_448", "bitrate_dolby_640", "bitrate_dolby_768",
	"bitrate_multichannel", "bitrate_vinylrecord", "pay_type", "fail_process", "old_cpy",
	"extname", "extname_super", "audio_id",
}
