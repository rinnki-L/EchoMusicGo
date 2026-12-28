package ai_recommend_song

import (
	"encoding/json"

	"probe/api/aifree"
	"probe/api/catalog"
	"probe/apierr"
	"probe/domain"
)

// ConvertSong 对齐 module/ai_recommend_song.rs:583-594 convert_song：解析原始行
// 并走歌名回退的转换入口（供 discovery_cards / ai_free_scene_recommend 复用）。
func ConvertSong(raw json.RawMessage) (*domain.DiscoverySong, error) {
	root, err := aifree.Parse(raw)
	if err != nil {
		return nil, apierr.Decode()
	}
	return ConvertSongValue(root)
}

// ConvertSongValue 与 ConvertSong 同义，但接受已解析的 IR 值（jsonutil.Parse 产物），
// 避免调用方重复反序列化。语义对齐 convert_song（应用歌名回退）。
func ConvertSongValue(root any) (*domain.DiscoverySong, error) {
	return convertSongCore(root, true)
}

// convertSongCore 对齐 module/ai_recommend_song.rs:215-552 Song::convert。
// fallbackTitle=true 时对齐 convert_song：songname 为空回退 ori_audio_name + (suffix)。
// 免费听列表自身的 convert 用 fallbackTitle=false（Song::convert 不做回退）。
func convertSongCore(root any, fallbackTitle bool) (*domain.DiscoverySong, error) {
	m := aifree.Obj(root)
	album := aifree.Obj(m["album_info"])
	audio := aifree.Obj(m["audio_info"])
	authors := aifree.Arr(m["authors"])

	songName := aifree.Text(m["songname"])
	oriAudioName := aifree.Text(m["ori_audio_name"])
	suffix := aifree.Text(m["suffix_audio_name"])
	if fallbackTitle && songName == "" {
		songName = oriAudioName
		if suffix != "" {
			songName = songName + " (" + suffix + ")"
		}
	}

	transParam := audio["trans_param"]
	rights, oggResources, _ := catalog.ApplyTrans(transParam)
	transLanguage := catalog.Language(transParam)

	resources := oggResources
	resources = append(resources, catalog.QualitySlots(qualitySlots(audio))...)

	artists := make([]domain.ArtistDetail, 0, len(authors))
	for _, a := range authors {
		am := aifree.Obj(a)
		artists = append(artists, domain.ArtistDetail{
			ID:              aifree.U64(am["author_id"]),
			Name:            aifree.Text(am["author_name"]),
			AvatarURL:       strPtr(aifree.CoverURL(aifree.Text(am["sizable_avatar"]))),
			PublicationCode: aifree.U32(am["is_publish"]),
		})
	}
	if len(artists) == 0 && aifree.Text(m["author_name"]) != "" {
		artists = append(artists, domain.ArtistDetail{Name: aifree.Text(m["author_name"])})
	}
	refs := make([]domain.ArtistRef, 0, len(artists))
	for _, a := range artists {
		refs = append(refs, domain.ArtistRef{ID: a.ID, Name: a.Name})
	}

	id := firstNonEmpty(aifree.Text(m["mixsongid"]), aifree.Text(m["album_audio_id"]), aifree.Text(audio["hash"]))
	hash := aifree.Text(audio["hash"])
	if hash == "" {
		hash = aifree.Text(audio["hash_128"])
	}
	privilege := aifree.U32(audio["privilege"])
	if privilege == nil {
		privilege = aifree.U32(audio["privilege_128"])
	}

	var albumTitle *string
	if name := aifree.Text(album["album_name"]); name != "" {
		albumTitle = &name
	}

	var langPtr *string
	if lang := aifree.Text(m["language"]); lang != "" {
		langPtr = &lang
	} else {
		langPtr = transLanguage
	}

	rec := domain.RecommendationText{Detail: aifree.Text(m["rec_info"])}
	nick := aifree.Text(m["nick_name"])
	userPic := aifree.Text(m["user_pic"])
	if nick != "" || aifree.U64(m["userid"]) != nil || userPic != "" {
		rec.Curator = &domain.RecommendationCurator{
			ID: aifree.U64(m["userid"]), Name: nick, AvatarURL: aifree.CoverURL(userPic),
		}
	}
	if cover := aifree.Text(m["cover_pic"]); cover != "" {
		u := aifree.CoverURL(cover)
		rec.ArtworkURL = &u
	} else if pic := aifree.Text(m["pic"]); pic != "" {
		u := aifree.CoverURL(pic)
		rec.ArtworkURL = &u
	}

	providerRaw := providerExtension(root)
	origTitle, offTitle, suffixTitle := oriAudioName, aifree.Text(m["official_songname"]), suffix

	return &domain.DiscoverySong{
		SongSummary: domain.SongSummary{
			ID: id, Hash: hash, Title: songName, Artists: refs,
			AlbumID: aifree.Text(album["album_id"]), AlbumTitle: albumTitle,
			DurationMS: aifree.U64(audio["timelength"]),
			CoverURL:   aifree.CoverURL(aifree.Text(album["sizable_cover"])),
			Privilege:  privilege,
		},
		Metadata: domain.SongMetadata{
			AudioID:           firstNonNilU64(aifree.U64(m["audio_id"]), aifree.U64(audio["audio_id"])),
			OriginalTitle:     &origTitle,
			OfficialTitle:     &offTitle,
			TitleSuffix:       &suffixTitle,
			SourceFileName:    aifree.Text(m["filename"]),
			Language:          langPtr,
			PublishedAt:       strPtr(aifree.Text(m["publish_date"])),
			PublicationCode:   aifree.U32(m["is_publish"]),
			OriginalityCode:   aifree.U32(m["is_original"]),
			ProviderExtension: providerRaw,
			PaymentType:       aifree.U32(audio["pay_type"]),
			FailureCode:       aifree.U32(audio["fail_process"]),
			OldCopyrightCode:  aifree.U32(audio["old_cpy"]),
			Rights:            *rights,
			Resources:         resources,
			Videos:            []domain.VideoReference{},
			Tags:              []domain.SongTag{},
			IPTags:            []domain.SongTag{},
			Recommendation:    rec,
			Artists:           artists,
			RelatedVersions:   []domain.RelatedVersion{},
		},
	}, nil
}

// qualitySlots 对齐 ai_recommend_song.rs:230-360 的 10 档资源。
func qualitySlots(audio map[string]any) []catalog.Slot {
	type spec struct {
		quality              string
		hash, size, duration string
		privilege, bitrate   string
		ext                  string
	}
	specs := []spec{
		{"128", "hash_128", "filesize_128", "timelength_128", "privilege_128", "bitrate", "extname"},
		{"320", "hash_320", "filesize_320", "timelength_320", "privilege_320", "", ""},
		{"flac", "hash_flac", "filesize_flac", "timelength_flac", "privilege_flac", "bitrate_flac", ""},
		{"high", "hash_high", "filesize_high", "timelength_high", "privilege_high", "bitrate_high", ""},
		{"super", "hash_super", "filesize_super", "timelength_super", "privilege_super", "bitrate_super", "extname_super"},
		{"dolby_448", "hash_dolby_448", "filesize_dolby_448", "timelength_dolby_448", "privilege_dolby_448", "bitrate_dolby_448", ""},
		{"dolby_640", "hash_dolby_640", "filesize_dolby_640", "timelength_dolby_640", "privilege_dolby_640", "bitrate_dolby_640", ""},
		{"dolby_768", "hash_dolby_768", "filesize_dolby_768", "timelength_dolby_768", "privilege_dolby_768", "bitrate_dolby_768", ""},
		{"multichannel", "hash_multichannel", "filesize_multichannel", "timelength_multichannel", "privilege_multichannel", "bitrate_multichannel", ""},
		{"vinylrecord", "hash_vinylrecord", "filesize_vinylrecord", "timelength_vinylrecord", "privilege_vinylrecord", "bitrate_vinylrecord", ""},
	}
	out := make([]catalog.Slot, 0, len(specs))
	for _, s := range specs {
		slot := catalog.Slot{
			Quality:    s.quality,
			Hash:       strPtr(aifree.Text(audio[s.hash])),
			SizeBytes:  aifree.U64(audio[s.size]),
			DurationMS: aifree.U64(audio[s.duration]),
			Privilege:  aifree.U32(audio[s.privilege]),
		}
		if s.bitrate != "" {
			slot.BitRateBPS = aifree.U64(audio[s.bitrate])
		}
		if s.ext != "" {
			slot.Extension = strPtr(aifree.Text(audio[s.ext]))
		}
		out = append(out, slot)
	}
	return out
}

func firstNonEmpty(values ...string) string {
	for _, v := range values {
		if v != "" {
			return v
		}
	}
	return ""
}

func firstNonNilU64(values ...*uint64) *uint64 {
	for _, v := range values {
		if v != nil {
			return v
		}
	}
	return nil
}

func strPtr(s string) *string { return &s }
