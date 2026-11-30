package kmr_audio_mv

import (
	"encoding/json"

	"probe/apierr"
	"probe/domain"
	"probe/domain/jsonutil"
)

var rowKeys = []string{
	"is_publish", "is_ugc", "is_short", "is_other", "__status", "video_id",
	"album_audio_id", "mv_name", "singer", "hdpic", "desc", "publish_time",
	"duration", "play_times", "collection_total", "download_total", "is_recommend",
	"remark", "authors", "tags", "h264", "h265", "mkv",
}

var authorKeys = []string{"author_id", "author_name", "sizable_avatar"}
var tagKeys = []string{"tag_id", "tag_name"}

// Convert 是纯函数：原始响应 → []Video。对齐 kmr_audio_mv.rs:77-152 与
// util/video.rs:131-191（合并 h264/h265/mkv，保留 provider 扩展）。
func Convert(raw []byte) ([]Video, error) {
	var w wire
	if err := jsonutil.Decode(raw, &w); err != nil {
		return nil, apierr.Decode()
	}
	if failure := apierr.Success(w.Status, w.ErrorCode); failure != nil {
		return nil, failure
	}
	var groups [][]jsonResource
	if len(w.Data) > 0 {
		if err := jsonutil.Decode(w.Data, &groups); err != nil {
			return nil, apierr.Decode()
		}
	}
	videos := make([]Video, 0)
	for _, group := range groups {
		for _, res := range group {
			video, err := convertRow(res)
			if err != nil {
				return nil, err
			}
			videos = append(videos, video)
		}
	}
	return videos, nil
}

type jsonResource = json.RawMessage

func convertRow(raw json.RawMessage) (Video, error) {
	parsed, err := jsonutil.Parse(raw)
	if err != nil {
		return Video{}, apierr.Decode()
	}
	obj, _ := parsed.(map[string]any)
	var row wireRow
	if err := jsonutil.Decode(raw, &row); err != nil {
		return Video{}, apierr.Decode()
	}

	sourceList := sources(row.H264, "H.264")
	sourceList = append(sourceList, sources(row.H265, "H.265")...)
	sourceList = append(sourceList, sources(row.Mkv, "MKV")...)

	artists := make([]Artist, 0, len(row.Authors))
	rawAuthors := list(obj["authors"])
	for i, a := range row.Authors {
		extension := map[string]any{}
		if i < len(rawAuthors) {
			extension = remaining(rawAuthors[i], authorKeys...)
		}
		artists = append(artists, Artist{
			ID: a.AuthorID, Name: a.AuthorName,
			AvatarURL: domain.CoverURL(a.SizableAvatar), Extension: extension,
		})
	}

	tags := make([]Tag, 0, len(row.Tags))
	rawTags := list(obj["tags"])
	for i, tag := range row.Tags {
		extension := map[string]any{}
		if i < len(rawTags) {
			extension = remaining(rawTags[i], tagKeys...)
		}
		tags = append(tags, Tag{TagID: tag.TagID, TagName: tag.TagName, Extension: extension})
	}

	var eligible *bool
	if row.IsPublish != nil && row.IsUGC != nil && row.IsShort != nil && row.IsOther != nil {
		value := *row.IsPublish == 1 && *row.IsUGC == 0 && *row.IsShort == 0 && *row.IsOther == 0 &&
			(row.RowStatus == nil || *row.RowStatus == 1)
		eligible = &value
	}

	return Video{
		AudioFallbackFacts: &AudioFallbackFacts{
			PublishedCode: row.IsPublish, UGCCode: row.IsUGC, ShortCode: row.IsShort,
			OtherCode: row.IsOther, StatusCode: row.RowStatus,
		},
		AudioFallbackEligible: eligible,
		ID:                    row.VideoID,
		SongID:                row.AlbumAudioID,
		Title:                 row.MvName,
		Artist:                row.Singer,
		Artists:               artists,
		CoverURL:              domain.CoverURL(row.HDPic),
		Description:           row.Desc,
		PublishedAt:           row.PublishTime,
		DurationMS:            row.Duration,
		PlayCount:             row.PlayTimes,
		CollectionCount:       row.CollectionTotal,
		DownloadCount:         row.DownloadTotal,
		RecommendationCode:    row.IsRecommend,
		Sources:               sourceList,
		Encodings: []Encoding{
			{Codec: "H.264", Facts: mapOf(obj["h264"])},
			{Codec: "H.265", Facts: mapOf(obj["h265"])},
			{Codec: "MKV", Facts: mapOf(obj["mkv"])},
		},
		Tags:      tags,
		Edition:   row.Remark,
		Extension: remaining(obj, rowKeys...),
	}, nil
}

// sources 对齐 util/video.rs:131-191：fhd → hd → qhd → sd → ld。
func sources(r wireResolutions, codec string) []Source {
	out := make([]Source, 0, 5)
	for _, slot := range []struct {
		quality string
		hash    string
		width   *uint64
		height  *uint64
		size    *uint64
		bitrate *uint64
	}{
		{"fhd", r.FHDHash, r.FHDWidth, r.FHDHeight, r.FHDFilesize, r.FHDBitrate},
		{"hd", r.HDHash, r.HDWidth, r.HDHeight, r.HDFilesize, r.HDBitrate},
		{"qhd", r.QHDHash, r.QHDWidth, r.QHDHeight, r.QHDFilesize, r.QHDBitrate},
		{"sd", r.SDHash, r.SDWidth, r.SDHeight, r.SDFilesize, r.SDBitrate},
		{"ld", r.LDHash, r.LDWidth, r.LDHeight, r.LDFilesize, r.LDBitrate},
	} {
		if slot.hash == "" {
			continue
		}
		out = append(out, Source{
			Hash: slot.hash, Quality: slot.quality, Codec: codec,
			Width: slot.width, Height: slot.height, SizeBytes: slot.size, BitRate: slot.bitrate,
		})
	}
	return out
}

func list(v any) []map[string]any {
	arr, ok := v.([]any)
	if !ok {
		return nil
	}
	out := make([]map[string]any, 0, len(arr))
	for _, e := range arr {
		obj, _ := e.(map[string]any)
		out = append(out, obj)
	}
	return out
}

func mapOf(v any) map[string]any {
	if obj, ok := v.(map[string]any); ok {
		return obj
	}
	return map[string]any{}
}

// remaining 返回 obj 删除 keys 后剩余键的副本（对齐 serde flatten 的 provider 扩展）。
func remaining(obj map[string]any, keys ...string) map[string]any {
	out := make(map[string]any, len(obj))
	for key, value := range obj {
		out[key] = value
	}
	for _, key := range keys {
		delete(out, key)
	}
	return out
}
