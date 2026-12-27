package kmr_audio_mv

import (
	"encoding/json"
	"errors"

	"probe/api/videokit"
	"probe/apierr"
	"probe/domain"
	"probe/domain/jsonutil"
)

var errNotList = errors.New("jsonutil: MV 列表 data 形状不符")

// Convert 是纯函数：对齐 kmr_audio_mv.rs:84-168。
// data 是 Vec<Vec<Row>>（上游外层 list，内层 Vec<Row>），flatten 后逐行整理。
func Convert(raw []byte) ([]videokit.Video, error) {
	status, code, data, apiErr := videokit.DecodeEnvelope(raw)
	if apiErr != nil {
		return nil, apiErr
	}
	if failure := apierr.Success(status, code); failure != nil {
		return nil, failure
	}
	rows, derr := decodeRows(data)
	if derr != nil {
		return nil, apierr.Decode()
	}
	videos := make([]videokit.Video, 0, len(rows))
	for _, row := range rows {
		video, err := convertRow(row)
		if err != nil {
			return nil, apierr.Decode()
		}
		videos = append(videos, video)
	}
	return videos, nil
}

// decodeRows 接受两种形状：上游 Vec<Vec<Row>>（数组套数组），以及常见的
// 扁平数组（数组套对象）。两种都逐行严格解码（元素必须为对象）。
func decodeRows(data any) ([]wireRow, error) {
	if data == nil {
		return []wireRow{}, nil
	}
	if m, ok := data.(map[string]any); ok {
		if len(m) == 0 {
			return []wireRow{}, nil
		}
		return nil, errNotList
	}
	arr, ok := data.([]any)
	if !ok {
		return nil, errNotList
	}
	rows := make([]wireRow, 0, len(arr))
	for _, element := range arr {
		switch value := element.(type) {
		case []any:
			for _, inner := range value {
				row, err := decodeRow(inner)
				if err != nil {
					return nil, err
				}
				rows = append(rows, row)
			}
		case map[string]any:
			row, err := decodeRow(value)
			if err != nil {
				return nil, err
			}
			rows = append(rows, row)
		default:
			return nil, errNotList
		}
	}
	return rows, nil
}

func decodeRow(element any) (wireRow, error) {
	obj, ok := element.(map[string]any)
	if !ok {
		return wireRow{}, errNotList
	}
	var row wireRow
	if err := jsonutil.FromValue(element, &row); err != nil {
		return wireRow{}, err
	}
	videokit.FillExtension(obj, &row)
	return row, nil
}

// convertRow 对齐 kmr_audio_mv.rs:98-165 的 map 分支。
func convertRow(row wireRow) (videokit.Video, error) {
	artists, err := videokit.ArtistsFromList(row.Authors)
	if err != nil {
		return videokit.Video{}, err
	}
	tags, err := videokit.TagsFromList(row.Tags)
	if err != nil {
		return videokit.Video{}, err
	}
	h264 := videokit.ObjectResolutions(row.H264)
	h265 := videokit.ObjectResolutions(row.H265)
	mkv := videokit.ObjectResolutions(row.Mkv)
	sources := make([]videokit.Source, 0)
	sources = append(sources, h264.Sources("H.264")...)
	sources = append(sources, h265.Sources("H.265")...)
	sources = append(sources, mkv.Sources("MKV")...)
	encodings := []videokit.Encoding{
		{Codec: "H.264", Facts: h264},
		{Codec: "H.265", Facts: h265},
		{Codec: "MKV", Facts: mkv},
	}
	eligible, facts := eligibility(row)
	extension := row.Extension
	if extension == nil {
		extension = map[string]json.RawMessage{}
	}
	return videokit.Video{
		AudioFallbackFacts:    facts,
		AudioFallbackEligible: eligible,
		ID:                    row.VideoID,
		SongID:                row.AlbumAudioID,
		Title:                 row.MvName,
		Artist:                row.Singer,
		Artists:               artists,
		CoverURL:              domain.CoverURL(row.Hdpic),
		Description:           row.Desc,
		PublishedAt:           row.PublishTime,
		DurationMS:            row.Duration,
		PlayCount:             row.PlayTimes,
		CollectionCount:       row.CollectionTotal,
		DownloadCount:         row.DownloadTotal,
		RecommendationCode:    row.IsRecommend,
		Sources:               sources,
		Encodings:             encodings,
		Tags:                  tags,
		Edition:               row.Remark,
		Extension:             extension,
	}, nil
}

// eligibility 对齐 kmr_audio_mv.rs:113-134：
// 四个 is_* 全存在才给出 eligible 布尔；__status 缺省视为通过（is_none_or ==1）。
func eligibility(row wireRow) (*bool, *videokit.AudioFallbackFacts) {
	facts := &videokit.AudioFallbackFacts{
		PublishedCode: row.IsPublish,
		UgcCode:       row.IsUgc,
		ShortCode:     row.IsShort,
		OtherCode:     row.IsOther,
		StatusCode:    row.RowStatus,
	}
	if row.IsPublish == nil || row.IsUgc == nil || row.IsShort == nil || row.IsOther == nil {
		return nil, facts
	}
	ok := *row.IsPublish == 1 && *row.IsUgc == 0 && *row.IsShort == 0 && *row.IsOther == 0
	if row.RowStatus != nil && *row.RowStatus != 1 {
		ok = false
	}
	return &ok, facts
}
