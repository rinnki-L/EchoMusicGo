package youth_playhistory_get

import (
	"math"
	"strings"

	"probe/api/catalog"
	"probe/api/youthkit"
	"probe/apierr"
	"probe/domain"
)

// Page 对齐 youth_playhistory_get.rs:17-39（songs 转为 items）。
type Page struct {
	UserID  string            `json:"user_id"`
	Cursor  *string           `json:"cursor"`
	HasMore *bool             `json:"has_more"`
	Items   []PlayHistoryItem `json:"items"`
}

// PlayHistoryItem 是页面行的可用视图。上游把 pc/ot/op 放在 metadata 里，
// 这里显式提到条目上，供服务层直接读播放次数/时间/墓碑标记。
type PlayHistoryItem struct {
	Song           domain.DiscoverySong
	PlayCount      *uint64
	PlayedAt       *uint64 // 毫秒（上游 ot*1000）
	CloudOperation *uint32
}

// Convert 对齐 youth_playhistory_get.rs:73-118。
func Convert(raw []byte) (*Page, *apierr.ApiError) {
	data, apiErr := youthkit.Data(raw)
	if apiErr != nil {
		return nil, apiErr
	}
	m, ok := data.(map[string]any)
	if !ok {
		return nil, apierr.Decode()
	}
	rows, err := youthkit.Rows(m["songs"])
	if err != nil {
		return nil, apierr.Decode()
	}
	items := make([]PlayHistoryItem, 0, len(rows))
	for _, row := range rows {
		items = append(items, convertRow(row))
	}
	return &Page{
		UserID:  youthkit.Text(m["userid"]),
		Cursor:  youthkit.OptionalString(m["bp"]),
		HasMore: optionalBool(m["has_more"]),
		Items:   items,
	}, nil
}

func convertRow(row map[string]any) PlayHistoryItem {
	raw, _ := row["info"].(map[string]any)
	if raw == nil {
		raw = map[string]any{}
	}
	rights, resources, _ := catalog.ApplyTrans(raw["trans_param"])
	resources = append(resources, domain.AudioResource{
		Quality:    "source",
		Hash:       youthkit.OptionalString(raw["hash"]),
		SizeBytes:  youthkit.Number(raw["size"]),
		DurationMS: youthkit.Number(raw["timelen"]),
		BitRateBPS: mulThousand(youthkit.Number(raw["bitrate"])),
		Privilege:  toU32(youthkit.Number(raw["privilege"])),
	})
	for _, item := range objectList(raw["relate_goods"]) {
		quality := "related"
		switch level := youthkit.Number(item["level"]); {
		case level != nil && *level == 2:
			quality = "standard"
		case level != nil && *level == 4:
			quality = "high"
		case level != nil && *level == 5:
			quality = "lossless"
		case level != nil && *level == 6:
			quality = "hires"
		}
		download := findDownload(raw["download"], youthkit.Text(item["hash"]))
		var paymentType, failureCode, downloadStatus *uint32
		if download != nil {
			paymentType = toU32(youthkit.Number(download["pay_type"]))
			failureCode = toU32(youthkit.Number(download["fail_process"]))
			downloadStatus = toU32(youthkit.Number(download["status"]))
		}
		resources = append(resources, domain.AudioResource{
			Quality:        quality,
			Hash:           youthkit.OptionalString(item["hash"]),
			SizeBytes:      youthkit.Number(item["size"]),
			BitRateBPS:     mulThousand(youthkit.Number(item["bitrate"])),
			Privilege:      toU32(youthkit.Number(item["privilege"])),
			PaymentType:    paymentType,
			FailureCode:    failureCode,
			DownloadStatus: downloadStatus,
		})
	}

	artists := make([]domain.ArtistDetail, 0)
	for _, a := range objectList(raw["singerinfo"]) {
		artists = append(artists, domain.ArtistDetail{
			ID:              youthkit.Number(a["id"]),
			Name:            youthkit.Text(a["name"]),
			AvatarURL:       optStr(youthkit.OptionalString(a["avatar"])),
			PublicationCode: toU32(youthkit.Number(a["publish"])),
		})
	}
	singername := youthkit.Text(raw["singername"])
	if len(artists) == 0 && singername != "" {
		artists = append(artists, domain.ArtistDetail{Name: singername})
	}
	artistRefs := make([]domain.ArtistRef, 0, len(artists))
	for _, a := range artists {
		artistRefs = append(artistRefs, domain.ArtistRef{ID: a.ID, Name: a.Name})
	}

	videos := make([]domain.VideoReference, 0)
	for _, mv := range objectList(raw["mvdata"]) {
		videos = append(videos, domain.VideoReference{
			Hash: youthkit.OptionalString(mv["id"]),
			Kind: toU32(youthkit.Number(mv["typ"])),
		})
	}

	albumTitle := ""
	if album, ok := raw["albuminfo"].(map[string]any); ok {
		albumTitle = youthkit.Text(album["name"])
	}
	timelen := youthkit.Number(raw["timelen"])
	song := domain.DiscoverySong{
		SongSummary: domain.SongSummary{
			ID:         youthkit.Text(row["mxid"]),
			Hash:       youthkit.Text(raw["hash"]),
			Title:      youthkit.Text(raw["name"]),
			Artists:    artistRefs,
			AlbumID:    youthkit.Text(raw["album_id"]),
			AlbumTitle: optStr(youthkit.OptionalString(albumTitle)),
			DurationMS: timelen,
			CoverURL:   youthkit.Text(raw["cover"]),
			Privilege:  toU32(youthkit.Number(raw["privilege"])),
		},
		Metadata: domain.SongMetadata{
			AudioID:          youthkit.Number(raw["audio_id"]),
			PaymentType:      nil,
			FailureCode:      nil,
			OldCopyrightCode: toU32(youthkit.Number(raw["media_old_cpy"])),
			Rights:           derefRights(rights),
			Resources:        resources,
			Videos:           videos,
			Artists:          artists,
		},
	}
	playedAt := youthkit.Number(row["ot"])
	if playedAt != nil {
		if *playedAt > math.MaxUint64/1000 {
			playedAt = nil
		} else {
			v := *playedAt * 1000
			playedAt = &v
		}
	}
	return PlayHistoryItem{
		Song:           song,
		PlayCount:      youthkit.Number(row["pc"]),
		PlayedAt:       playedAt,
		CloudOperation: toU32(youthkit.Number(row["op"])),
	}
}

func optionalBool(v any) *bool {
	if b, ok := v.(bool); ok {
		return &b
	}
	return nil
}

func objectList(v any) []map[string]any {
	arr, ok := v.([]any)
	if !ok {
		return nil
	}
	out := make([]map[string]any, 0, len(arr))
	for _, e := range arr {
		if obj, ok := e.(map[string]any); ok {
			out = append(out, obj)
		}
	}
	return out
}

func findDownload(v any, hash string) map[string]any {
	for _, item := range objectList(v) {
		if youthkit.Text(item["hash"]) == hash {
			return item
		}
	}
	return nil
}

func toU32(v *uint64) *uint32 {
	if v == nil || *v > math.MaxUint32 {
		return nil
	}
	out := uint32(*v)
	return &out
}

func mulThousand(v *uint64) *uint64 {
	if v == nil {
		return nil
	}
	if *v > math.MaxUint64/1000 {
		return nil
	}
	out := *v * 1000
	return &out
}

func derefRights(r *domain.CatalogRights) domain.CatalogRights {
	if r == nil {
		return domain.CatalogRights{}
	}
	return *r
}

func optStr(s *string) *string {
	if s == nil {
		return nil
	}
	trimmed := strings.TrimSpace(*s)
	return &trimmed
}
