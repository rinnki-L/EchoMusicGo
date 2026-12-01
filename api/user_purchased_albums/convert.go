package user_purchased_albums

import (
	"encoding/json"
	"strings"

	"probe/apierr"
	"probe/domain"
	"probe/domain/jsonutil"
)

// Convert 是纯函数：原始响应 → 一页已购专辑。对齐 user_purchased_albums.rs:46-82。
func Convert(raw []byte, page, pageSize uint32) (*domain.Page[PurchasedAlbum], error) {
	var env jsonutil.Envelope[json.RawMessage]
	if err := jsonutil.Decode(raw, &env); err != nil {
		return nil, apierr.Decode()
	}
	if env.Status != 1 && env.ErrorCode == 20017 {
		return nil, apierr.Authentication(20017)
	}
	if failure := apierr.Success(env.Status, env.ErrorCode); failure != nil {
		return nil, failure
	}
	root, err := jsonutil.Parse(env.Data)
	if err != nil {
		return nil, apierr.Decode()
	}
	obj, ok := root.(map[string]any)
	if !ok {
		return nil, apierr.Decode()
	}
	var d wireData
	if err := jsonutil.FromValue(obj, &d); err != nil {
		return nil, apierr.Decode()
	}
	rawGoods, _ := obj["goods"].([]any)

	items := make([]PurchasedAlbum, 0, len(d.Goods))
	for i, row := range d.Goods {
		var rowMap map[string]any
		if i < len(rawGoods) {
			rowMap, _ = rawGoods[i].(map[string]any)
		}
		artists := make([]domain.ArtistRef, 0, 1)
		if row.SingerName != "" {
			artists = append(artists, domain.ArtistRef{Name: row.SingerName})
		}
		var albumID *uint64
		if row.AlbumID != nil && *row.AlbumID > 0 {
			albumID = row.AlbumID
		}
		items = append(items, PurchasedAlbum{
			AlbumSummary: domain.AlbumSummary{
				ID:          albumID,
				Title:       row.AlbumName,
				Artists:     artists,
				CoverURL:    strings.ReplaceAll(row.Cover, "{size}", "400"),
				SongCount:   nil,
				PublishedAt: "",
			},
			PublicationCode:   row.IsPublish,
			ProviderExtension: encodeValues(collectUnknown(rowMap, rowKnownKeys)),
		})
	}
	return &domain.Page[PurchasedAlbum]{
		Page:     &page,
		PageSize: &pageSize,
		Total:    d.Total,
		Items:    items,
	}, nil
}

func collectUnknown(obj map[string]any, known []string) map[string]any {
	out := map[string]any{}
	for key, value := range obj {
		found := false
		for _, k := range known {
			if k == key {
				found = true
				break
			}
		}
		if !found {
			out[key] = value
		}
	}
	return out
}

func encodeValues(src map[string]any) map[string]json.RawMessage {
	out := make(map[string]json.RawMessage, len(src))
	for key, value := range src {
		encoded, err := json.Marshal(value)
		if err != nil {
			continue
		}
		out[key] = encoded
	}
	return out
}
