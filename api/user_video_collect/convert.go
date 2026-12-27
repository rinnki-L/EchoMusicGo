package user_video_collect

import (
	"encoding/json"
	"errors"
	"strings"

	"probe/api/videokit"
	"probe/apierr"
	"probe/apiutil"
	"probe/domain"
	"probe/domain/jsonutil"
)

const codeAuthError int64 = 20017

var errNotList = errors.New("jsonutil: 收藏视频 info 应为列表")

// Convert 是纯函数：对齐 user_video_collect.rs:236-262。
func Convert(raw []byte, page, pageSize uint32) (*VideoPage, *apierr.ApiError) {
	var env jsonutil.Envelope[any]
	if err := apiutil.Decode(raw, &env); err != nil {
		return nil, apierr.Decode()
	}
	if env.Status != 1 && env.ErrorCode == codeAuthError {
		return nil, apierr.Authentication(codeAuthError)
	}
	if failure := apierr.Success(env.Status, env.ErrorCode); failure != nil {
		return nil, failure
	}
	if env.Data == nil {
		return nil, apierr.Decode()
	}
	obj, ok := env.Data.(map[string]any)
	if !ok {
		return nil, apierr.Decode()
	}
	var d wireData
	if err := jsonutil.FromValue(obj, &d); err != nil {
		return nil, apierr.Decode()
	}
	rows, err := decodeInfo(d.Info)
	if err != nil {
		return nil, apierr.Decode()
	}
	items := make([]VideoSummary, 0, len(rows))
	for _, rowObj := range rows {
		summary, convErr := convertRow(rowObj)
		if convErr != nil {
			return nil, apierr.Decode()
		}
		items = append(items, summary)
	}
	p, size := page, pageSize
	return &VideoPage{
		Page: domain.Page[VideoSummary]{
			Page:     &p,
			PageSize: &size,
			Total:    d.Ctotal,
			Items:    items,
		},
		Revision: d.Ver,
	}, nil
}

// decodeInfo 对齐 response::list::<Row>：null/空对象 → 空；元素必须是对象。
func decodeInfo(info any) ([]map[string]any, error) {
	if info == nil {
		return []map[string]any{}, nil
	}
	if m, ok := info.(map[string]any); ok && len(m) == 0 {
		return []map[string]any{}, nil
	}
	arr, ok := info.([]any)
	if !ok {
		return nil, errNotList
	}
	out := make([]map[string]any, len(arr))
	for i, element := range arr {
		obj, ok := element.(map[string]any)
		if !ok {
			return nil, errNotList
		}
		out[i] = obj
	}
	return out, nil
}

func convertRow(element map[string]any) (VideoSummary, error) {
	var row wireRow
	if err := jsonutil.FromValue(element, &row); err != nil {
		return VideoSummary{}, err
	}
	videokit.FillExtension(element, &row)

	firstArtist := ""
	var relateID *string
	var relateExt map[string]json.RawMessage
	var related *VideoRelatedSong
	if rsObj, ok := row.RelateSong.(map[string]any); ok {
		if idText, ok := jsonutil.Text(rsObj["id"]); ok && idText != "" {
			relateID = &idText
		}
		relateExt = leftover(rsObj, "id", "relate_songs")
		if songs, ok := rsObj["relate_songs"].([]any); ok && len(songs) > 0 {
			if firstObj, ok := songs[0].(map[string]any); ok {
				var wrs wireRelatedSong
				if err := jsonutil.FromValue(firstObj, &wrs); err == nil {
					videokit.FillExtension(firstObj, &wrs)
					firstArtist = wrs.AuthorName
					related = relatedSongFrom(wrs)
				}
			}
		}
	}

	artist := firstArtist
	if row.Provider != "" {
		artist = row.Provider
	}

	id := row.VideoID
	if id == nil {
		id = row.VideoIDBefore
	}
	cover := ""
	if row.Hdpic != "" {
		cover = strings.ReplaceAll(row.Hdpic, "{size}", "400")
	}
	var authorAvatar *string
	if row.UserPic != "" {
		value := domain.CoverURL(row.UserPic)
		authorAvatar = &value
	}

	ext := map[string]json.RawMessage{}
	for k, v := range row.Extension {
		ext[k] = v
	}
	if len(relateExt) > 0 {
		if b, err := json.Marshal(relateExt); err == nil {
			ext["relate_song"] = b
		}
	}
	var providerExt json.RawMessage
	if len(ext) > 0 {
		if b, err := json.Marshal(ext); err == nil {
			providerExt = b
		}
	}

	return VideoSummary{
		ID:                id,
		PreviousID:        row.VideoIDBefore,
		Title:             row.VideoName,
		Artist:            artist,
		Provider:          row.Provider,
		CoverURL:          cover,
		PreviewSizeBytes:  row.Picsize,
		DurationMS:        row.Timelength,
		CollectedAtSecond: row.CollectTime,
		Published:         row.IsPublish,
		Short:             row.IsShort,
		AuthorID:          row.UserID,
		AuthorAvatarURL:   authorAvatar,
		Remark:            row.Remark,
		Intro:             row.Intro,
		RelateSongID:      relateID,
		RelatedSong:       related,
		Variants:          variantsFrom(row),
		ProviderExtension: providerExt,
	}, nil
}

func variantsFrom(row wireRow) []VideoVariant {
	return []VideoVariant{
		{Quality: "ld", Hash: nonEmpty(row.LDHash), SizeBytes: row.LDFilesize},
		{Quality: "sd", Hash: nonEmpty(row.SDHash), SizeBytes: row.SDFilesize},
		{Quality: "hd", Hash: nonEmpty(row.HDHash), SizeBytes: row.HDFilesize},
		{Quality: "fhd", Hash: nonEmpty(row.FHDHash), SizeBytes: row.FHDFilesize},
		{Quality: "qhd", Hash: nonEmpty(row.QHDHash), SizeBytes: row.QHDFilesize},
		{Quality: "mkv_sd", Hash: nonEmpty(row.MkvSDHash), SizeBytes: row.MkvSDFilesize},
		{Quality: "mkv_qhd", Hash: nonEmpty(row.MkvQHDHash), SizeBytes: row.MkvQHDFilesize},
		{Quality: "mv", Hash: nonEmpty(row.MvHash), SizeBytes: nil},
	}
}

func relatedSongFrom(w wireRelatedSong) *VideoRelatedSong {
	var labelList json.RawMessage
	if w.LabelList != nil {
		if b, err := json.Marshal(w.LabelList); err == nil {
			labelList = b
		}
	}
	var providerExt json.RawMessage
	if len(w.Extension) > 0 {
		if b, err := json.Marshal(w.Extension); err == nil {
			providerExt = b
		}
	}
	return &VideoRelatedSong{
		AlbumAudioID:      w.AlbumAudioID,
		AudioHash:         nonEmpty(w.AudioInfoHash),
		Name:              nonEmpty(w.SongName),
		Artist:            nonEmpty(w.AuthorName),
		CoverURL:          coverOrNil(w.SongCover),
		OriginalCode:      w.IsOriginalSong,
		VipCode:           w.IsVip,
		Privilege:         w.Privilege,
		LikeRate:          w.LikeRate,
		StartPositionMS:   w.StartPosition,
		LabelList:         labelList,
		ProviderExtension: providerExt,
	}
}

func nonEmpty(value string) *string {
	if value == "" {
		return nil
	}
	return &value
}

func coverOrNil(value string) *string {
	if value == "" {
		return nil
	}
	cover := domain.CoverURL(value)
	return &cover
}

// leftover 返回 obj 中未列入 consumed 的键（RawMessage 引用原 IR），无剩余返回 nil。
func leftover(obj map[string]any, consumed ...string) map[string]json.RawMessage {
	skip := make(map[string]struct{}, len(consumed))
	for _, key := range consumed {
		skip[key] = struct{}{}
	}
	var out map[string]json.RawMessage
	for key, value := range obj {
		if _, drop := skip[key]; drop {
			continue
		}
		if out == nil {
			out = map[string]json.RawMessage{}
		}
		if b, err := json.Marshal(value); err == nil {
			out[key] = b
		}
	}
	return out
}
