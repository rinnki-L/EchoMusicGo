package listentogetherkit

// 一起听歌曲/用户 wire→DTO：对齐上游 crates/echo-api/src/util/listen_together_song.rs。
// 房间歌曲复用推荐歌曲的目录字段（recommend.Song），再叠房间独有的身份/权益/
// 资源事实。未映射的 provider 键原样保留在 provider_extension，绝不伪造事实。

import (
	"encoding/json"

	"probe/api/catalog"
	"probe/api/recommend"
	"probe/api/songfacts"
	"probe/apierr"
	"probe/domain"
	"probe/domain/jsonutil"
)

var profileConsumedKeys = []string{
	"userid", "nick_name", "user_pic", "enter_time", "enter_duration",
}

// Profile 对齐 WireProfile::convert（listen_together_song.rs:32-42）。
func Profile(raw map[string]any) domain.ListenTogetherProfile {
	var w wireProfile
	_ = jsonutil.FromValue(raw, &w)
	p := domain.ListenTogetherProfile{
		ID:                 w.UserID,
		Name:               w.NickName,
		EnteredAtSeconds:   w.EnterTime,
		EnteredDurationSec: w.EnterDuration,
		Extension:          Remaining(raw, profileConsumedKeys...),
	}
	if w.UserPic != "" {
		v := domain.CoverURL(w.UserPic)
		p.AvatarURL = &v
	}
	return p
}

type wireProfile struct {
	UserID        string  `json:"userid"`
	NickName      string  `json:"nick_name"`
	UserPic       string  `json:"user_pic"`
	EnterTime     *uint64 `json:"enter_time"`
	EnterDuration *uint64 `json:"enter_duration"`
}

var albumConsumedKeys = []string{"album_id", "album_name", "sizable_cover", "publish_date", "is_publish"}

type wireAlbum struct {
	AlbumID      string  `json:"album_id"`
	AlbumName    string  `json:"album_name"`
	SizableCover string  `json:"sizable_cover"`
	PublishDate  string  `json:"publish_date"`
	IsPublish    *uint32 `json:"is_publish"`
}

type wireAuthor struct {
	AuthorID      *uint64 `json:"author_id"`
	AuthorName    string  `json:"author_name"`
	SizableAvatar string  `json:"sizable_avatar"`
	IsPublish     *uint32 `json:"is_publish"`
}

// roomSongConsumedKeys 是房间歌曲行已命名字段的并集（推荐歌曲字段 + 房间字段），
// 用于从原始对象里剔除后得到 room_extra。见 listen_together_song.rs:9-105。
var roomSongConsumedKeys = []string{
	// 推荐歌曲（recommendation_song::Song）字段
	"album_audio_id", "album_id", "hash", "songname", "album_name", "time_length",
	"sizable_cover", "privilege", "relate_goods", "singerinfo", "songid",
	"ori_audio_name", "official_songname", "suffix_audio_name", "album_audio_remark",
	"filename", "language", "publish_date", "is_publish", "is_original",
	"has_accompany", "pay_type", "fail_process", "old_cpy",
	"hash_128", "hash_192", "hash_320", "hash_flac", "hash_ape", "hash_other",
	"filesize_128", "filesize_192", "filesize_320", "filesize_flac", "filesize_ape",
	"filesize_other", "timelength_320", "bitrate", "extname", "mv_hash", "mv_type",
	"trans_param", "tags", "ips_tags", "rec_copy_write", "rec_sub_copy_write", "rank_label",
	// 房间独有字段
	"mixsongid", "song_name", "singername", "duration", "album_info", "authors",
	"canplay", "genting", "genting_source", "anchor_play", "buy_type",
	"genting_hash", "genting_album_audio_id", "user_info",
	"hash_high", "hash_super", "filesize_high", "filesize_super",
	"privilege_128", "privilege_320", "privilege_flac", "privilege_high", "privilege_super",
}

type wireRoomSong struct {
	MixSongID           string           `json:"mixsongid"`
	SongName            string           `json:"song_name"`
	SingerName          string           `json:"singername"`
	Duration            *uint64          `json:"duration"`
	AlbumInfo           wireAlbum        `json:"album_info"`
	Authors             []wireAuthor     `json:"authors"`
	CanPlay             *uint32          `json:"canplay"`
	Genting             *uint32          `json:"genting"`
	GentingSource       *uint32          `json:"genting_source"`
	AnchorPlay          *uint32          `json:"anchor_play"`
	BuyType             *uint32          `json:"buy_type"`
	GentingHash         string           `json:"genting_hash"`
	GentingAlbumAudioID string           `json:"genting_album_audio_id"`
	UserInfo            []map[string]any `json:"user_info"`
	HashHigh            string           `json:"hash_high"`
	HashSuper           string           `json:"hash_super"`
	FilesizeHigh        *uint64          `json:"filesize_high"`
	FilesizeSuper       *uint64          `json:"filesize_super"`
	Privilege128        *uint32          `json:"privilege_128"`
	Privilege320        *uint32          `json:"privilege_320"`
	PrivilegeFlac       *uint32          `json:"privilege_flac"`
	PrivilegeHigh       *uint32          `json:"privilege_high"`
	PrivilegeSuper      *uint32          `json:"privilege_super"`
}

// Song 对齐 WireSong::convert（listen_together_song.rs:107-264）。
func Song(raw map[string]any) (*domain.ListenTogetherRoomSong, *apierr.ApiError) {
	base, err := recommend.Song(raw)
	if err != nil {
		return nil, apierr.CoerceDecode(err)
	}
	var w wireRoomSong
	if e := jsonutil.FromValue(raw, &w); e != nil {
		return nil, apierr.Decode()
	}

	// trans_param.language 覆盖推荐歌曲顶层 language（RoomTrans 语义）。
	if lang := catalog.Language(raw["trans_param"]); lang != nil {
		base.Metadata.Language = lang
	}

	if base.ID == "" {
		base.ID = w.MixSongID
	}
	if base.Title == "" {
		base.Title = w.SongName
	}
	if w.Duration != nil {
		base.DurationMS = songfacts.Mul1000(w.Duration)
	}
	if w.AlbumInfo.AlbumID != "" {
		base.AlbumID = w.AlbumInfo.AlbumID
	}
	if w.AlbumInfo.AlbumName != "" {
		v := w.AlbumInfo.AlbumName
		base.AlbumTitle = &v
	}
	if w.AlbumInfo.SizableCover != "" {
		base.CoverURL = domain.CoverURL(w.AlbumInfo.SizableCover)
	}
	if w.AlbumInfo.PublishDate != "" {
		v := w.AlbumInfo.PublishDate
		base.Metadata.PublishedAt = &v
	}

	if len(w.Authors) > 0 {
		artists := make([]domain.ArtistDetail, 0, len(w.Authors))
		for _, a := range w.Authors {
			var avatar *string
			if a.SizableAvatar != "" {
				v := domain.CoverURL(a.SizableAvatar)
				avatar = &v
			}
			artists = append(artists, domain.ArtistDetail{
				ID: a.AuthorID, Name: a.AuthorName, AvatarURL: avatar, PublicationCode: a.IsPublish,
			})
		}
		base.Metadata.Artists = artists
		refs := make([]domain.ArtistRef, 0, len(artists))
		for _, a := range artists {
			refs = append(refs, domain.ArtistRef{ID: a.ID, Name: a.Name})
		}
		base.Artists = refs
	} else if len(base.Artists) == 0 && w.SingerName != "" {
		base.Artists = []domain.ArtistRef{{Name: w.SingerName}}
		base.Metadata.Artists = []domain.ArtistDetail{{Name: w.SingerName}}
	}

	for i := range base.Metadata.Resources {
		r := &base.Metadata.Resources[i]
		switch r.Quality {
		case "128":
			r.Privilege = w.Privilege128
		case "320":
			r.Privilege = w.Privilege320
		case "flac":
			r.Privilege = w.PrivilegeFlac
		}
		if r.Quality == "128" {
			r.DurationMS = base.DurationMS
		}
	}
	for _, slot := range []struct {
		quality string
		hash    string
		size    *uint64
		priv    *uint32
	}{
		{"high", w.HashHigh, w.FilesizeHigh, w.PrivilegeHigh},
		{"super", w.HashSuper, w.FilesizeSuper, w.PrivilegeSuper},
	} {
		var h *string
		if slot.hash != "" {
			v := slot.hash
			h = &v
		}
		base.Metadata.Resources = append(base.Metadata.Resources, domain.AudioResource{
			Quality: slot.quality, Hash: h, SizeBytes: slot.size, Privilege: slot.priv,
		})
	}

	// provider_extension：room_album / room_trans / room_extra（各自剔除已映射键）。
	albumMap, _ := raw["album_info"].(map[string]any)
	transMap, _ := raw["trans_param"].(map[string]any)
	provider := map[string]any{
		"room_album": map[string]any{
			"publication_code": w.AlbumInfo.IsPublish,
			"extension":        Remaining(albumMap, albumConsumedKeys...),
		},
		"room_trans": Remaining(transMap, catalog.ConsumedKeys...),
		"room_extra": Remaining(raw, roomSongConsumedKeys...),
	}
	if encoded, e := json.Marshal(provider); e == nil {
		base.Metadata.ProviderExtension = encoded
	}

	originalHash := w.GentingHash
	if originalHash == "" {
		originalHash = base.Hash
	}
	originalSongID := w.GentingAlbumAudioID
	if originalSongID == "" {
		originalSongID = base.ID
	}
	addedBy := make([]domain.ListenTogetherProfile, 0, len(w.UserInfo))
	for _, ui := range w.UserInfo {
		addedBy = append(addedBy, Profile(ui))
	}
	return &domain.ListenTogetherRoomSong{
		Song: *base,
		Room: domain.ListenTogetherRoomSongFacts{
			OriginalHash:   originalHash,
			OriginalSongID: originalSongID,
			CanPlayCode:    w.CanPlay,
			GentingCode:    w.Genting,
			SourceCode:     w.GentingSource,
			AnchorPlayCode: w.AnchorPlay,
			PurchaseCode:   w.BuyType,
			AddedBy:        addedBy,
		},
	}, nil
}
