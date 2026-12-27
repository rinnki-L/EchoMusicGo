package youth_listen_rank

import (
	"encoding/json"
	"math"
	"strings"

	"probe/api/catalog"
	"probe/api/youthkit"
	"probe/apierr"
	"probe/domain"
)

// Page 对齐 youth_listen_rank.rs:18-43（lists 转为 items）。
type Page struct {
	DataDate     *uint64                `json:"data_date"`
	ServerTime   *uint64                `json:"servertime"`
	ListenTotal  *uint64                `json:"listen_total"`
	TotalWeek    *uint64                `json:"total_week"`
	TotalHistory *uint64                `json:"total_history"`
	Items        []domain.DiscoverySong `json:"items"`
}

// Convert 对齐 youth_listen_rank.rs:52-112。
func Convert(raw []byte) (*Page, *apierr.ApiError) {
	data, apiErr := youthkit.Data(raw)
	if apiErr != nil {
		return nil, apiErr
	}
	m, ok := data.(map[string]any)
	if !ok {
		return nil, apierr.Decode()
	}
	rows, err := youthkit.Rows(m["lists"])
	if err != nil {
		return nil, apierr.Decode()
	}
	items := make([]domain.DiscoverySong, 0, len(rows))
	for _, row := range rows {
		items = append(items, convertRow(row))
	}
	return &Page{
		DataDate:     youthkit.Number(m["data_date"]),
		ServerTime:   youthkit.Number(m["servertime"]),
		ListenTotal:  youthkit.Number(m["listen_total"]),
		TotalWeek:    youthkit.Number(m["total_week"]),
		TotalHistory: youthkit.Number(m["total_history"]),
		Items:        items,
	}, nil
}

func convertRow(row map[string]any) domain.DiscoverySong {
	singername := youthkit.Text(row["singername"])
	name := youthkit.Text(row["name"])
	title := strings.TrimPrefix(name, singername+" - ")
	if singername == "" {
		title = name
	}
	rights, resources, _ := catalog.ApplyTrans(row["trans_param"])
	for _, slot := range []struct{ quality, suffix string }{
		{"standard", "128"}, {"high", "320"}, {"lossless", "sq"},
	} {
		hash := youthkit.OptionalString(row["hash_"+slot.suffix])
		size := youthkit.Number(row["filesize_"+slot.suffix])
		privilege := toU32(youthkit.Number(row["privilege_"+slot.suffix]))
		if hash != nil || size != nil || privilege != nil {
			resources = append(resources, domain.AudioResource{
				Quality:   slot.quality,
				Hash:      hash,
				SizeBytes: size,
				Privilege: privilege,
			})
		}
	}
	duration := youthkit.Number(row["duration"])
	resources = append(resources, domain.AudioResource{
		Quality:     "source",
		Hash:        youthkit.OptionalString(row["hash"]),
		SizeBytes:   youthkit.Number(row["filesize"]),
		DurationMS:  duration,
		BitRateBPS:  mulThousand(youthkit.Number(row["bitrate"])),
		Extension:   youthkit.OptionalString(row["extname"]),
		Privilege:   toU32(youthkit.Number(row["privilege"])),
		PaymentType: toU32(youthkit.Number(row["pay_type"])),
		FailureCode: toU32(youthkit.Number(row["fail_process"])),
	})
	albumName := youthkit.Text(row["album_name"])
	song := domain.DiscoverySong{
		SongSummary: domain.SongSummary{
			ID:         youthkit.Text(row["album_audio_id"]),
			Hash:       youthkit.Text(row["hash"]),
			Title:      title,
			Artists:    []domain.ArtistRef{{Name: singername}},
			AlbumID:    "",
			AlbumTitle: strPtr(albumName),
			DurationMS: duration,
			CoverURL:   youthkit.Text(row["image"]),
			Privilege:  toU32(youthkit.Number(row["privilege"])),
		},
		// 已知裁剪：listen_count 未单独建模，保留在 ProviderExtension（原始 row）中；
		// 下游暂未消费该计数字段。
		Metadata: domain.SongMetadata{
			AudioID:           youthkit.Number(row["id"]),
			SourceFileName:    name,
			PaymentType:       toU32(youthkit.Number(row["pay_type"])),
			FailureCode:       toU32(youthkit.Number(row["fail_process"])),
			OldCopyrightCode:  toU32(youthkit.Number(row["old_cpy"])),
			Rights:            derefRights(rights),
			Resources:         resources,
			ProviderExtension: rawJSON(row),
		},
	}
	return song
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

func strPtr(s string) *string {
	if s == "" {
		return nil
	}
	return &s
}

func rawJSON(v any) json.RawMessage {
	b, err := json.Marshal(v)
	if err != nil {
		return nil
	}
	return b
}
