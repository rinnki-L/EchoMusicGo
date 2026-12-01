package user_purchased_songs

import (
	"encoding/json"
	"strconv"
	"strings"

	"probe/api/catalog"
	"probe/apierr"
	"probe/domain"
	"probe/domain/jsonutil"
)

// Convert 是纯函数：原始响应 → 一页已购单曲。
// 对齐 user_purchased_songs.rs:115-265。
func Convert(raw []byte, page, pageSize uint32) (*domain.Page[PurchasedSong], error) {
	var env jsonutil.Envelope[json.RawMessage]
	if err := jsonutil.Decode(raw, &env); err != nil {
		return nil, apierr.Decode()
	}
	// 上游先于 success 判定 20017：已购接口把它当认证失效，不是普通业务码。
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

	items := make([]PurchasedSong, 0, len(d.Goods))
	for i, row := range d.Goods {
		item, err := convertRow(row, rawMapAt(rawGoods, i))
		if err != nil {
			return nil, err
		}
		items = append(items, *item)
	}
	return &domain.Page[PurchasedSong]{
		Page:     &page,
		PageSize: &pageSize,
		Total:    d.Total,
		Items:    items,
	}, nil
}

func convertRow(row wireRow, rowMap map[string]any) (*PurchasedSong, error) {
	audio := row.Audio
	audioMap := nestedMap(rowMap, "audio_info")
	var transRaw any = map[string]any{}
	if audioMap != nil && audioMap["trans_param"] != nil {
		transRaw = audioMap["trans_param"]
	}

	rights, oggResources, consumed := catalog.ApplyTrans(transRaw)
	language := catalog.Language(transRaw)

	// 上游四档：hash/size/privilege 三者全空才跳过；bit_rate 只属于 128 档。
	specs := make([]catalog.Slot, 0, 4)
	for _, spec := range []catalog.Slot{
		{Quality: "128", Hash: nonEmpty(audio.Hash128), SizeBytes: audio.Filesize128, Privilege: audio.Privilege128},
		{Quality: "320", Hash: nonEmpty(audio.Hash320), SizeBytes: audio.Filesize320, Privilege: audio.Privilege320},
		{Quality: "flac", Hash: nonEmpty(audio.HashFlac), SizeBytes: audio.FilesizeFlac, Privilege: audio.PrivilegeFlac},
		{Quality: "high", Hash: nonEmpty(audio.HashHigh), SizeBytes: audio.FilesizeHigh, Privilege: audio.PrivilegeHigh},
	} {
		if spec.Hash == nil && spec.SizeBytes == nil && spec.Privilege == nil {
			continue
		}
		if spec.Quality == "128" {
			spec.BitRateBPS = audio.Bitrate
		}
		spec.PaymentType = audio.PayType
		spec.FailureCode = audio.FailProcess
		specs = append(specs, spec)
	}
	resources := append(oggResources, catalog.QualitySlots(specs)...)

	// 回退链：high → flac → 320 → 128 → 行级 hash，全空则空串。
	selected := ""
	for _, hash := range []string{audio.HashHigh, audio.HashFlac, audio.Hash320, audio.Hash128, row.Hash} {
		if hash != "" {
			selected = hash
			break
		}
	}

	artists := make([]domain.ArtistRef, 0, 1)
	details := make([]domain.ArtistDetail, 0, 1)
	if row.AuthorName != "" {
		artists = append(artists, domain.ArtistRef{Name: row.AuthorName})
		detail := domain.ArtistDetail{Name: row.AuthorName}
		if row.AuthorAvatar != "" {
			avatar := domain.CoverURL(row.AuthorAvatar)
			detail.AvatarURL = &avatar
		}
		details = append(details, detail)
	}

	albumID := audio.AlbumID
	if (albumID == nil || *albumID == 0) && row.AlbumID != nil && *row.AlbumID > 0 {
		albumID = row.AlbumID
	}
	albumTitle := nonEmptyPtr(audio.AlbumName)
	privilege := firstNonNil(audio.PrivilegeHigh, audio.PrivilegeFlac, audio.Privilege320, audio.Privilege128)

	// trans_param 的已消费键不进 provider_extension（对齐 catalog_rights::CONSUMED_KEYS）。
	transExtension := map[string]any{}
	if m, ok := transRaw.(map[string]any); ok {
		for key, value := range m {
			transExtension[key] = value
		}
		jsonutil.DropConsumedKeys(transExtension, "", consumed...)
	}

	provider := map[string]any{
		"purchase":        collectUnknown(rowMap, rowKnownKeys),
		"listed_album_id": row.AlbumID,
		"listed_hash":     row.Hash,
		"audio":           collectUnknown(audioMap, audioKnownKeys),
		"trans_param":     transExtension,
	}
	encoded := encodeValues(provider)

	return &PurchasedSong{
		SongSummary: domain.SongSummary{
			ID:         positiveID(row.AlbumAudioID),
			Hash:       selected,
			Title:      row.Songname,
			Artists:    artists,
			AlbumID:    positiveID(albumID),
			AlbumTitle: albumTitle,
			DurationMS: audio.Duration,
			CoverURL:   strings.ReplaceAll(row.AlbumCover, "{size}", "400"),
			Privilege:  privilege,
		},
		Metadata: PurchasedSongMetadata{
			CatalogSongFacts: domain.CatalogSongFacts{
				PaymentType:      audio.PayType,
				FailureCode:      audio.FailProcess,
				OldCopyrightCode: audio.OldCpy,
				OriginalityCode:  rights.OriginalityCode,
				Rights:           rights,
				Resources:        resources,
			},
			SourceFileName:    audio.Name,
			Language:          language,
			Artists:           details,
			ProviderExtension: encoded,
		},
	}, nil
}

func nonEmpty(value string) *string {
	if value == "" {
		return nil
	}
	return &value
}

func nonEmptyPtr(value string) *string {
	if value == "" {
		return nil
	}
	return &value
}

func positiveID(v *uint64) string {
	if v == nil || *v == 0 {
		return ""
	}
	return strconv.FormatUint(*v, 10)
}

func firstNonNil(values ...*uint32) *uint32 {
	for _, v := range values {
		if v != nil {
			return v
		}
	}
	return nil
}

func rawMapAt(arr []any, i int) map[string]any {
	if i >= len(arr) {
		return map[string]any{}
	}
	if m, ok := arr[i].(map[string]any); ok {
		return m
	}
	return map[string]any{}
}

func nestedMap(parent map[string]any, key string) map[string]any {
	if parent == nil {
		return map[string]any{}
	}
	if m, ok := parent[key].(map[string]any); ok {
		return m
	}
	return map[string]any{}
}

func collectUnknown(obj map[string]any, known []string) map[string]any {
	out := map[string]any{}
	for key, value := range obj {
		if contains(known, key) {
			continue
		}
		out[key] = value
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

func contains(list []string, needle string) bool {
	for _, item := range list {
		if item == needle {
			return true
		}
	}
	return false
}
