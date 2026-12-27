package video_detail

import (
	"encoding/json"
	"errors"

	"probe/api/videokit"
	"probe/apierr"
	"probe/domain"
	"probe/domain/jsonutil"
)

// errNotList 仅内部判定，不进入 ApiError 文本。
var errNotList = errors.New("jsonutil: 视频 data 应为列表")

// Convert 是纯函数：对齐 video_detail.rs:97-190。
// status/error_code 走信封语义（error_code 缺省 0）；data 按 response::list<Row>
// 归一；每行整理成 videokit.Video（源列表 + 编码列表 + 封面）。
func Convert(raw []byte) ([]videokit.Video, error) {
	status, code, data, apiErr := videokit.DecodeEnvelope(raw)
	if apiErr != nil {
		return nil, apiErr
	}
	if failure := apierr.Success(status, code); failure != nil {
		return nil, failure
	}
	rows, err := decodeRows(data)
	if err != nil {
		return nil, apierr.Decode()
	}
	videos := make([]videokit.Video, 0, len(rows))
	for _, row := range rows {
		video, convErr := convertRow(row)
		if convErr != nil {
			return nil, apierr.Decode()
		}
		videos = append(videos, video)
	}
	return videos, nil
}

// decodeRows 对齐 response::list::<Row>：null/空对象 → 空；数组元素必须是对象。
func decodeRows(data any) ([]wireRow, error) {
	if data == nil {
		return []wireRow{}, nil
	}
	if m, ok := data.(map[string]any); ok && len(m) == 0 {
		return []wireRow{}, nil
	}
	arr, ok := data.([]any)
	if !ok {
		return nil, errNotList
	}
	rows := make([]wireRow, len(arr))
	for i, element := range arr {
		obj, ok := element.(map[string]any)
		if !ok {
			return nil, errNotList
		}
		var row wireRow
		if err := jsonutil.FromValue(element, &row); err != nil {
			return nil, err
		}
		videokit.FillExtension(obj, &row)
		rows[i] = row
	}
	return rows, nil
}

// convertRow 对齐 video_detail.rs:98-188 的 map 分支。
func convertRow(row wireRow) (videokit.Video, error) {
	artists, err := videokit.ArtistsFromList(row.Authors)
	if err != nil {
		return videokit.Video{}, err
	}
	h265 := videokit.Resolutions{
		LDHash: row.LDHash265, LDWidth: row.LDWidth265, LDHeight: row.LDHeight265, LDFilesize: row.LDFilesize265, LDBitrate: row.LDBitrate265,
		SDHash: row.SDHash265, SDWidth: row.SDWidth265, SDHeight: row.SDHeight265, SDFilesize: row.SDFilesize265, SDBitrate: row.SDBitrate265,
		HDHash: row.HDHash265, HDWidth: row.HDWidth265, HDHeight: row.HDHeight265, HDFilesize: row.HDFilesize265, HDBitrate: row.HDBitrate265,
		FHDHash: row.FHDHash265, FHDWidth: row.FHDWidth265, FHDHeight: row.FHDHeight265, FHDFilesize: row.FHDFilesize265, FHDBitrate: row.FHDBitrate265,
		QHDHash: row.QHDHash265, QHDWidth: row.QHDWidth265, QHDHeight: row.QHDHeight265, QHDFilesize: row.QHDFilesize265, QHDBitrate: row.QHDBitrate265,
	}
	mkv := videokit.Resolutions{
		LDHash: row.MkvLDHash, LDWidth: row.MkvLDWidth, LDHeight: row.MkvLDHeight, LDFilesize: row.MkvLDFilesize, LDBitrate: row.MkvLDBitrate,
		SDHash: row.MkvSDHash, SDWidth: row.MkvSDWidth, SDHeight: row.MkvSDHeight, SDFilesize: row.MkvSDFilesize, SDBitrate: row.MkvSDBitrate,
		HDHash: row.MkvHDHash, HDWidth: row.MkvHDWidth, HDHeight: row.MkvHDHeight, HDFilesize: row.MkvHDFilesize, HDBitrate: row.MkvHDBitrate,
		FHDHash: row.MkvFHDHash, FHDWidth: row.MkvFHDWidth, FHDHeight: row.MkvFHDHeight, FHDFilesize: row.MkvFHDFilesize, FHDBitrate: row.MkvFHDBitrate,
		QHDHash: row.MkvQHDHash, QHDWidth: row.MkvQHDWidth, QHDHeight: row.MkvQHDHeight, QHDFilesize: row.MkvQHDFilesize, QHDBitrate: row.MkvQHDBitrate,
	}
	sources := make([]videokit.Source, 0)
	sources = append(sources, row.Resolutions.Sources("H.264")...)
	sources = append(sources, h265.Sources("H.265")...)
	sources = append(sources, mkv.Sources("MKV")...)
	encodings := []videokit.Encoding{
		{Codec: "H.264", Facts: row.Resolutions},
		{Codec: "H.265", Facts: h265},
		{Codec: "MKV", Facts: mkv},
	}
	extension := row.Extension
	if extension == nil {
		extension = map[string]json.RawMessage{}
	}
	return videokit.Video{
		AudioFallbackFacts:    nil,
		AudioFallbackEligible: nil,
		ID:                    row.VideoID,
		SongID:                row.AlbumAudioID,
		Title:                 row.VideoName,
		Artist:                row.AuthorName,
		Artists:               artists,
		CoverURL:              domain.CoverURL(row.Hdpic),
		Description:           row.Intro,
		PublishedAt:           row.PublishDate,
		DurationMS:            row.Timelength,
		PlayCount:             row.PlayTimes,
		CollectionCount:       row.CollectionTotal,
		DownloadCount:         row.DownloadTotal,
		RecommendationCode:    row.IsRecommend,
		Sources:               sources,
		Encodings:             encodings,
		Tags:                  []videokit.Tag{},
		Edition:               row.Remark,
		Extension:             extension,
	}, nil
}
