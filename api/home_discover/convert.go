package home_discover

import (
	"encoding/json"
	"strconv"

	"probe/api/catalog"
	"probe/api/songfacts"
	"probe/apierr"
	"probe/domain"
	"probe/domain/jsonutil"
)

// Convert 是纯函数：原始响应 → DiscoverRecommendations。对齐 home_discover.rs:275-297：
// 仅 item_type=="song" 且 song_info 为对象时映射，其余原样保留到 unmapped_items。
func Convert(raw []byte) (*DiscoverRecommendations, error) {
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
	out := &DiscoverRecommendations{
		Items:         make([]DiscoverItem, 0, len(d.Items)),
		UnmappedItems: make([]json.RawMessage, 0),
	}
	for _, rawItem := range d.Items {
		parsed, err := jsonutil.Parse(rawItem)
		if err != nil {
			return nil, apierr.Decode()
		}
		obj, _ := parsed.(map[string]any)
		itemType, _ := jsonutil.Text(obj["item_type"])
		info, hasInfo := obj["song_info"]
		infoObj, infoIsObject := info.(map[string]any)
		if itemType != "song" || !hasInfo || !infoIsObject {
			out.UnmappedItems = append(out.UnmappedItems, rawItem)
			continue
		}
		var item wireItem
		if err := jsonutil.Decode(rawItem, &item); err != nil {
			return nil, apierr.Decode()
		}
		out.Items = append(out.Items, convertItem(item, infoObj))
	}
	return out, nil
}

func convertItem(item wireItem, rawInfo map[string]any) DiscoverItem {
	info := item.SongInfo
	rights, oggResources, _ := catalog.ApplyTrans(info.TransParam)

	resources := oggResources
	resources = append(resources, catalog.QualitySlots([]catalog.Slot{
		{
			Quality: "128", Hash: strPtr(info.Hash128),
			SizeBytes: info.Filesize128, DurationMS: info.Timelength128,
		},
		{
			Quality: "320", Hash: strPtr(info.Hash320),
			SizeBytes: info.Filesize320, DurationMS: info.Timelength320,
		},
		{
			Quality: "flac", Hash: strPtr(info.HashFlac),
			SizeBytes: info.FilesizeFlac, DurationMS: info.TimelengthFlac,
		},
	})...)

	id := info.MixSongID
	if id == "" {
		if info.AlbumAudioID != nil {
			id = strconv.FormatUint(*info.AlbumAudioID, 10)
		}
	}
	hash := info.Hash128
	if hash == "" {
		hash = info.Hash320
	}
	artists := make([]domain.ArtistRef, 0)
	artistDetails := make([]domain.ArtistDetail, 0)
	if info.AuthorName != "" {
		artistDetails = append(artistDetails, domain.ArtistDetail{Name: info.AuthorName})
		artists = append(artists, domain.ArtistRef{Name: info.AuthorName})
	}
	var albumTitle *string
	if info.AlbumName != "" {
		albumTitle = &info.AlbumName
	}
	albumID := ""
	if info.OriAlbumID != nil {
		albumID = strconv.FormatUint(*info.OriAlbumID, 10)
	}
	duration := info.Timelength128
	if duration == nil {
		duration = info.Timelength320
	}
	var startTime *string
	if item.Extra != nil && item.Extra.StartTime != "" {
		startTime = &item.Extra.StartTime
	}

	return DiscoverItem{
		ItemID:    item.ItemID,
		AlgPath:   item.AlgPath,
		StartTime: startTime,
		Song: domain.DiscoverySong{
			SongSummary: domain.SongSummary{
				ID:         id,
				Hash:       hash,
				Title:      info.Songname,
				Artists:    artists,
				AlbumID:    albumID,
				AlbumTitle: albumTitle,
				DurationMS: duration,
				CoverURL:   domain.CoverURL(info.AlbumCover),
				Privilege:  info.Privilege,
			},
			Metadata: domain.SongMetadata{
				AudioID:           info.AudioID,
				Language:          catalog.Language(info.TransParam),
				OriginalityCode:   rights.OriginalityCode,
				HasAccompaniment:  songfacts.Boolean(info.HasObbligato),
				AccompanimentCode: info.HasObbligato,
				ProviderExtension: providerExtension(rawInfo),
				PaymentType:       info.PayType,
				FailureCode:       info.FailProcess,
				Rights:            *rights,
				Resources:         resources,
				Videos:            []domain.VideoReference{},
				Tags:              []domain.SongTag{},
				IPTags:            []domain.SongTag{},
				Artists:           artistDetails,
				RelatedVersions:   []domain.RelatedVersion{},
			},
		},
	}
}

// providerExtension 对齐 home_discover.rs:143-151：剔除已映射的 flat keys 与
// trans_param 消耗键，剩余 provider 键原样保留；空对象 → nil。
func providerExtension(rawInfo map[string]any) json.RawMessage {
	jsonutil.DropConsumedKeys(rawInfo, "", songInfoKeys...)
	jsonutil.DropConsumedKeys(rawInfo, "trans_param", catalog.ConsumedKeys...)
	if len(rawInfo) == 0 {
		return nil
	}
	encoded, err := json.Marshal(rawInfo)
	if err != nil {
		return nil
	}
	return encoded
}

func strPtr(s string) *string { return &s }
