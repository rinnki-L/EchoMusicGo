package ai_recommend_song

import (
	"encoding/json"

	"probe/api/catalog"
	"probe/apierr"
	"probe/domain"
	"probe/domain/jsonutil"
)

// Convert 是纯函数：原始响应 → FreeListenSongs。对齐 ai_recommend_song.rs:554-567。
func Convert(raw []byte) (*FreeListenSongs, error) {
	var w wire
	if err := jsonutil.Decode(raw, &w); err != nil {
		return nil, apierr.Decode()
	}
	if failure := apierr.Success(w.Status, w.Errcode); failure != nil {
		return nil, failure
	}
	var d wireData
	if len(w.Data) > 0 {
		if err := jsonutil.Decode(w.Data, &d); err != nil {
			return nil, apierr.Decode()
		}
	}
	songs := make([]domain.DiscoverySong, 0, len(d.List))
	for _, rawSong := range d.List {
		parsed, err := jsonutil.Parse(rawSong)
		if err != nil {
			return nil, apierr.Decode()
		}
		obj, _ := parsed.(map[string]any)
		var song wireSong
		if err := jsonutil.Decode(rawSong, &song); err != nil {
			return nil, apierr.Decode()
		}
		songs = append(songs, convertSong(song, obj))
	}
	return &FreeListenSongs{Songs: songs, CardInfo: d.CardInfo}, nil
}

func convertSong(song wireSong, rawObj map[string]any) domain.DiscoverySong {
	audio := song.AudioInfo
	rights, oggResources, _ := catalog.ApplyTrans(audio.TransParam)
	transLanguage := catalog.Language(audio.TransParam)

	resources := oggResources
	resources = append(resources, catalog.QualitySlots([]catalog.Slot{
		{Quality: "128", Hash: strPtr(audio.Hash128), SizeBytes: audio.Filesize128,
			DurationMS: audio.Timelength128, BitRateBPS: audio.Bitrate,
			Extension: strPtr(audio.Extname), Privilege: audio.Privilege128},
		{Quality: "320", Hash: strPtr(audio.Hash320), SizeBytes: audio.Filesize320,
			DurationMS: audio.Timelength320, Privilege: audio.Privilege320},
		{Quality: "flac", Hash: strPtr(audio.HashFlac), SizeBytes: audio.FilesizeFlac,
			DurationMS: audio.TimelengthFlac, BitRateBPS: audio.BitrateFlac,
			Privilege: audio.PrivilegeFlac},
		{Quality: "high", Hash: strPtr(audio.HashHigh), SizeBytes: audio.FilesizeHigh,
			DurationMS: audio.TimelengthHigh, BitRateBPS: audio.BitrateHigh,
			Privilege: audio.PrivilegeHigh},
		{Quality: "super", Hash: strPtr(audio.HashSuper), SizeBytes: audio.FilesizeSuper,
			DurationMS: audio.TimelengthSuper, BitRateBPS: audio.BitrateSuper,
			Extension: strPtr(audio.ExtnameSuper), Privilege: audio.PrivilegeSuper},
		{Quality: "dolby_448", Hash: strPtr(audio.HashDolby448), SizeBytes: audio.FilesizeDolby448,
			DurationMS: audio.TimelengthDolby448, BitRateBPS: audio.BitrateDolby448,
			Privilege: audio.PrivilegeDolby448},
		{Quality: "dolby_640", Hash: strPtr(audio.HashDolby640), SizeBytes: audio.FilesizeDolby640,
			DurationMS: audio.TimelengthDolby640, BitRateBPS: audio.BitrateDolby640,
			Privilege: audio.PrivilegeDolby640},
		{Quality: "dolby_768", Hash: strPtr(audio.HashDolby768), SizeBytes: audio.FilesizeDolby768,
			DurationMS: audio.TimelengthDolby768, BitRateBPS: audio.BitrateDolby768,
			Privilege: audio.PrivilegeDolby768},
		{Quality: "multichannel", Hash: strPtr(audio.HashMultichannel),
			SizeBytes: audio.FilesizeMultichannel, DurationMS: audio.TimelengthMultichannel,
			BitRateBPS: audio.BitrateMultichannel, Privilege: audio.PrivilegeMultichannel},
		{Quality: "vinylrecord", Hash: strPtr(audio.HashVinylrecord),
			SizeBytes: audio.FilesizeVinylrecord, DurationMS: audio.TimelengthVinylrecord,
			BitRateBPS: audio.BitrateVinylrecord, Privilege: audio.PrivilegeVinylrecord},
	})...)

	artists := make([]domain.ArtistDetail, 0, len(song.Authors))
	for _, a := range song.Authors {
		artists = append(artists, domain.ArtistDetail{
			ID: a.AuthorID, Name: a.AuthorName,
			AvatarURL: strPtr(domain.CoverURL(a.SizableAvatar)), PublicationCode: a.IsPublish,
		})
	}
	if len(artists) == 0 && song.AuthorName != "" {
		artists = append(artists, domain.ArtistDetail{Name: song.AuthorName})
	}
	id := firstNonEmpty(song.MixSongID, song.AlbumAudioID, audio.Hash)
	hash := audio.Hash
	if hash == "" {
		hash = audio.Hash128
	}
	refs := make([]domain.ArtistRef, 0, len(artists))
	for _, a := range artists {
		refs = append(refs, domain.ArtistRef{ID: a.ID, Name: a.Name})
	}
	var albumTitle *string
	if song.AlbumInfo.AlbumName != "" {
		albumTitle = &song.AlbumInfo.AlbumName
	}
	privilege := audio.Privilege
	if privilege == nil {
		privilege = audio.Privilege128
	}
	language := transLanguage
	if song.Language != "" {
		language = &song.Language
	}
	audioID := song.AudioID
	if audioID == nil {
		audioID = audio.AudioID
	}
	publishedAt := song.PublishDate
	originalTitle := song.OriAudioName
	officialTitle := song.OfficialSongname
	suffix := song.SuffixAudioName

	var curator *domain.RecommendationCurator
	if song.NickName != "" || song.UserID != nil || song.UserPic != "" {
		curator = &domain.RecommendationCurator{
			ID: song.UserID, Name: song.NickName, AvatarURL: domain.CoverURL(song.UserPic),
		}
	}
	var artwork *string
	if song.CoverPic != "" {
		artwork = strPtr(domain.CoverURL(song.CoverPic))
	} else if song.Pic != "" {
		artwork = strPtr(domain.CoverURL(song.Pic))
	}

	return domain.DiscoverySong{
		SongSummary: domain.SongSummary{
			ID: id, Hash: hash, Title: song.Songname, Artists: refs,
			AlbumID: song.AlbumInfo.AlbumID, AlbumTitle: albumTitle,
			DurationMS: audio.Timelength, CoverURL: domain.CoverURL(song.AlbumInfo.SizableCover),
			Privilege: privilege,
		},
		Metadata: domain.SongMetadata{
			AudioID:           audioID,
			OriginalTitle:     &originalTitle,
			OfficialTitle:     &officialTitle,
			TitleSuffix:       &suffix,
			SourceFileName:    song.Filename,
			Language:          language,
			PublishedAt:       &publishedAt,
			PublicationCode:   song.IsPublish,
			OriginalityCode:   song.IsOriginal,
			ProviderExtension: providerExtension(rawObj),
			PaymentType:       audio.PayType,
			FailureCode:       audio.FailProcess,
			OldCopyrightCode:  audio.OldCpy,
			Rights:            *rights,
			Resources:         resources,
			Videos:            []domain.VideoReference{},
			Tags:              []domain.SongTag{},
			IPTags:            []domain.SongTag{},
			Recommendation: domain.RecommendationText{
				Detail: song.RecInfo, Curator: curator, ArtworkURL: artwork,
			},
			Artists:         artists,
			RelatedVersions: []domain.RelatedVersion{},
		},
	}
}

// providerExtension 对齐 ai_recommend_song.rs:317-335。
func providerExtension(raw map[string]any) json.RawMessage {
	jsonutil.DropConsumedKeys(raw, "audio_info.trans_param", catalog.ConsumedKeys...)
	jsonutil.DropConsumedKeys(raw, "audio_info", audioKeys...)
	jsonutil.DropConsumedKeys(raw, "album_info", "album_id", "album_name", "sizable_cover")
	jsonutil.DropConsumedKeys(raw, "", songKeys...)
	if len(raw) == 0 {
		return nil
	}
	encoded, err := json.Marshal(raw)
	if err != nil {
		return nil
	}
	return encoded
}

func firstNonEmpty(values ...string) string {
	for _, v := range values {
		if v != "" {
			return v
		}
	}
	return ""
}

func strPtr(s string) *string { return &s }

// ConvertSong 对齐 ai_recommend_song.rs:584-595 convert_song，供概念发现卡片
// （util/discovery_cards.rs:224-227）复用同一首歌的转换：
// 与 Convert 不同的是 songname 为空时回退 ori_audio_name，并在存在
// suffix_audio_name 时追加 " (suffix)"。输入可为 jsonutil.Parse 的 IR、
// 原始 JSON 字节或 json.RawMessage；错误只来自 apierr 工厂。
func ConvertSong(raw any) (domain.DiscoverySong, error) {
	value := raw
	switch v := raw.(type) {
	case json.RawMessage:
		parsed, err := jsonutil.Parse(v)
		if err != nil {
			return domain.DiscoverySong{}, apierr.Decode()
		}
		value = parsed
	case []byte:
		parsed, err := jsonutil.Parse(v)
		if err != nil {
			return domain.DiscoverySong{}, apierr.Decode()
		}
		value = parsed
	}
	obj, ok := value.(map[string]any)
	if !ok {
		// Song 是结构体：serde from_value 对非对象直接报错，不能默默产出空歌。
		return domain.DiscoverySong{}, apierr.Decode()
	}
	var song wireSong
	if err := jsonutil.FromValue(value, &song); err != nil {
		return domain.DiscoverySong{}, apierr.Decode()
	}
	if song.Songname == "" {
		song.Songname = song.OriAudioName
		if song.SuffixAudioName != "" {
			song.Songname += " (" + song.SuffixAudioName + ")"
		}
	}
	return convertSong(song, obj), nil
}
