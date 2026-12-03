package user_cloud

import (
	"encoding/json"
	"strconv"

	"probe/api/playlistsong"
	"probe/apierr"
	"probe/apiutil"
	"probe/domain"
	"probe/domain/jsonutil"
)

// emptyPage 对齐 user_cloud.rs:299-309：error_code==20010 表示「超出列表范围」，
// 返回空页 + 默认计数器，不算错误。
func emptyPage(page, pageSize uint32) *CloudFilesPage {
	p, s := page, pageSize
	return &CloudFilesPage{
		Page:     domain.Page[CloudFileTrack]{Page: &p, PageSize: &s, Total: nil, Items: []CloudFileTrack{}},
		Counters: CloudCounters{},
	}
}

// Convert 是纯函数：解密后的明文 → CloudFilesPage。对齐 user_cloud.rs:297-326。
// 判定顺序：20010（空页）→ 20017（认证）→ success → data 解码。
func Convert(raw []byte, page, pageSize uint32) (*CloudFilesPage, *apierr.ApiError) {
	var w wire
	if err := apiutil.Decode(raw, &w); err != nil {
		return nil, apierr.Coerce(err)
	}
	if w.ErrorCode == 20010 {
		return emptyPage(page, pageSize), nil
	}
	if w.Status != 1 && w.ErrorCode == 20017 {
		return nil, apierr.Authentication(20017)
	}
	if failure := apierr.Success(w.Status, w.ErrorCode); failure != nil {
		return nil, failure
	}

	parsed, perr := jsonutil.Parse(w.Data)
	if perr != nil {
		return nil, apierr.Decode()
	}
	dataObj, ok := parsed.(map[string]any)
	if !ok {
		return nil, apierr.Decode()
	}

	var counters CloudCounters
	if err := jsonutil.FromValue(dataObj, &counters); err != nil {
		return nil, apierr.Decode()
	}
	var container struct {
		List []json.RawMessage `json:"list"`
	}
	if err := jsonutil.FromValue(dataObj, &container); err != nil {
		return nil, apierr.Decode()
	}

	items := make([]CloudFileTrack, 0, len(container.List))
	for _, rawRow := range container.List {
		rowParsed, rerr := jsonutil.Parse(rawRow)
		if rerr != nil {
			return nil, apierr.Decode()
		}
		rowMap, ok := rowParsed.(map[string]any)
		if !ok {
			return nil, apierr.Decode()
		}
		var wr wireRow
		if err := jsonutil.FromValue(rowMap, &wr); err != nil {
			return nil, apierr.Decode()
		}
		items = append(items, track(&wr, rowMap))
	}

	p, s := page, pageSize
	return &CloudFilesPage{
		Page: domain.Page[CloudFileTrack]{
			Page:     &p,
			PageSize: &s,
			Total:    counters.ListCount,
			Items:    items,
		},
		Counters: counters,
	}, nil
}

// track 对齐 user_cloud.rs:186-259。
func track(row *wireRow, rowMap map[string]any) CloudFileTrack {
	singers := make([]playlistsong.Singer, 0, len(row.Authors))
	for _, author := range row.Authors {
		var avatar *string
		if author.SizableAvatar != "" {
			v := author.SizableAvatar
			avatar = &v
		}
		singers = append(singers, playlistsong.FromParts(author.AuthorID, author.AuthorName, avatar, author.IsPublish))
	}
	if len(singers) == 0 && row.AuthorName != "" {
		// authors[] 缺失时用 author_name 展示，但不发明艺人 ID（user_cloud.rs:199-207）。
		singers = append(singers, playlistsong.FromParts(nil, row.AuthorName, nil, nil))
	}

	title := playlistsong.DisplayTitle(row.Name, singers)
	artists := make([]domain.ArtistRef, 0, len(singers))
	artistDetails := make([]domain.ArtistDetail, 0, len(singers))
	for _, singer := range singers {
		artists = append(artists, domain.ArtistRef{ID: singer.ID, Name: singer.Name})
		var avatar *string
		if singer.Avatar != nil {
			v := domain.CoverURL(*singer.Avatar)
			avatar = &v
		}
		artistDetails = append(artistDetails, domain.ArtistDetail{
			ID:              singer.ID,
			Name:            singer.Name,
			AvatarURL:       avatar,
			PublicationCode: singer.Publish,
		})
	}

	// identity = album_audio_id.or(kmr_album_audio_id)（user_cloud.rs:216）。
	identity := row.AlbumAudioID
	if identity == nil {
		identity = row.KmrAlbumAudioID
	}
	var songID string
	if identity != nil {
		songID = strconv.FormatUint(*identity, 10)
	}

	var albumID string
	var albumTitle *string
	var cover string
	var albumCategory, albumPublished *uint32
	var albumPublishedAt string
	if row.AlbumInfo != nil {
		info := row.AlbumInfo
		if info.AlbumID != nil {
			albumID = strconv.FormatUint(*info.AlbumID, 10)
		}
		if info.AlbumName != "" {
			v := info.AlbumName
			albumTitle = &v
		}
		if info.SizableCover != "" {
			cover = domain.CoverURL(info.SizableCover)
		}
		albumCategory = info.Category
		albumPublished = info.IsPublish
		albumPublishedAt = info.PublishDate
	}

	return CloudFileTrack{
		Metadata:       CloudSongMetadata{Artists: artistDetails},
		SourceFileName: row.Name,
		Song: domain.SongSummary{
			ID:         songID,
			Hash:       row.Hash,
			Title:      title,
			Artists:    artists,
			AlbumID:    albumID,
			AlbumTitle: albumTitle,
			DurationMS: row.TimeLen,
			CoverURL:   cover,
			Privilege:  nil,
		},
		FileID:             row.KVid,
		AddedAtSeconds:     row.AddTime,
		SortIndex:          row.SortOrder,
		SizeBytes:          row.Size,
		BitRateBPS:         row.Bitrate,
		Extension:          row.Ext,
		HashStd:            row.HashStd,
		AudioID:            row.AudioID,
		KmrAlbumAudioID:    row.KmrAlbumAudioID,
		AlbumCategory:      albumCategory,
		AlbumPublishedCode: albumPublished,
		AlbumPublishedAt:   albumPublishedAt,
		MvID:               row.MvID,
		MvHash:             row.MvHash,
		MvType:             row.MvType,
		MvTrack:            row.MvTrack,
		ProviderExtension:  extensionOf(rowMap),
	}
}

// extensionOf 对齐 user_cloud.rs:160-184：先取行级剩余键，再叠 album_info
// 与 authors 的剩余键；空对象返回 nil（序列化成 null）。
func extensionOf(rowMap map[string]any) any {
	ext := Remaining(rowMap, rowConsumedKeys...)
	if ext == nil {
		ext = map[string]any{}
	}
	if albumMap, ok := rowMap["album_info"].(map[string]any); ok {
		if extra := Remaining(albumMap, albumConsumedKeys...); extra != nil {
			ext["album_info"] = extra
		}
	}
	if authors, ok := rowMap["authors"].([]any); ok {
		var extras []any
		for _, rawAuthor := range authors {
			authorMap, ok := rawAuthor.(map[string]any)
			if !ok {
				continue
			}
			if extra := Remaining(authorMap, authorConsumedKeys...); extra != nil {
				extras = append(extras, extra)
			}
		}
		if len(extras) > 0 {
			ext["authors"] = extras
		}
	}
	if len(ext) == 0 {
		return nil
	}
	return ext
}
