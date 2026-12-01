package video_detail

import (
	"encoding/json"

	"probe/apierr"
	"probe/domain"
	"probe/domain/jsonutil"
)

// Convert 对齐 video_detail.rs:180-303（convert）：decode_envelope(error_code) + success，
// data 是视频行列表；每行解析出 h264/h265/mkv 三组分辨率并合并成 sources。
func Convert(raw []byte) ([]Video, error) {
	var env struct {
		Status    uint32            `json:"status"`
		ErrorCode int64             `json:"error_code"`
		Data      []json.RawMessage `json:"data"`
	}
	if err := jsonutil.Decode(raw, &env); err != nil {
		return nil, apierr.Decode()
	}
	if failure := apierr.Success(env.Status, env.ErrorCode); failure != nil {
		return nil, failure
	}
	out := make([]Video, 0, len(env.Data))
	for _, rawRow := range env.Data {
		row, err := convertRow(rawRow)
		if err != nil {
			return nil, err
		}
		out = append(out, row)
	}
	return out, nil
}

func convertRow(raw []byte) (Video, error) {
	root, err := jsonutil.Parse(raw)
	if err != nil {
		return Video{}, apierr.Decode()
	}
	obj, ok := root.(map[string]any)
	if !ok {
		return Video{}, apierr.Decode()
	}
	h264 := resolutions(obj, "", "")
	h265 := resolutions(obj, "", "_265")
	mkv := resolutions(obj, "mkv_", "")

	var sources []Source
	sources = append(sources, h264.sources("H.264")...)
	sources = append(sources, h265.sources("H.265")...)
	sources = append(sources, mkv.sources("MKV")...)

	artists := make([]Artist, 0)
	if list, ok := obj["authors"].([]any); ok {
		for _, a := range list {
			m, ok := a.(map[string]any)
			if !ok {
				continue
			}
			artists = append(artists, Artist{
				ID:        optUint(m, "author_id"),
				Name:      textOf(m, "author_name"),
				AvatarURL: coverURL(textOf(m, "sizable_avatar")),
			})
		}
	}

	ext := map[string]any{}
	for k, v := range obj {
		if knownVideoKey(k) {
			continue
		}
		ext[k] = v
	}

	return Video{
		ID:                 optUint(obj, "video_id"),
		SongID:             optUint(obj, "album_audio_id"),
		Title:              textOf(obj, "video_name"),
		Artist:             textOf(obj, "author_name"),
		Artists:            artists,
		CoverURL:           coverURL(textOf(obj, "hdpic")),
		Description:        textOf(obj, "intro"),
		PublishedAt:        textOf(obj, "publish_date"),
		DurationMS:         optUint(obj, "timelength"),
		PlayCount:          optUint(obj, "play_times"),
		CollectionCount:    optUint(obj, "collection_total"),
		DownloadCount:      optUint(obj, "download_total"),
		RecommendationCode: optUint32(obj, "is_recommend"),
		Sources:            sources,
		Encodings: []Encoding{
			{Codec: "H.264", Facts: h264},
			{Codec: "H.265", Facts: h265},
			{Codec: "MKV", Facts: mkv},
		},
		Tags:      []Tag{},
		Edition:   textOf(obj, "remark"),
		Extension: ext,
	}, nil
}

func resolutions(obj map[string]any, prefix, suffix string) Resolutions {
	get := func(quality, field string) *uint64 {
		return optUint(obj, prefix+quality+"_"+field+suffix)
	}
	getS := func(quality string) string {
		return textOf(obj, prefix+quality+"_hash"+suffix)
	}
	return Resolutions{
		LdHash: getS("ld"), LdWidth: get("ld", "width"), LdHeight: get("ld", "height"), LdFilesize: get("ld", "filesize"), LdBitrate: get("ld", "bitrate"),
		SdHash: getS("sd"), SdWidth: get("sd", "width"), SdHeight: get("sd", "height"), SdFilesize: get("sd", "filesize"), SdBitrate: get("sd", "bitrate"),
		HdHash: getS("hd"), HdWidth: get("hd", "width"), HdHeight: get("hd", "height"), HdFilesize: get("hd", "filesize"), HdBitrate: get("hd", "bitrate"),
		FhdHash: getS("fhd"), FhdWidth: get("fhd", "width"), FhdHeight: get("fhd", "height"), FhdFilesize: get("fhd", "filesize"), FhdBitrate: get("fhd", "bitrate"),
		QhdHash: getS("qhd"), QhdWidth: get("qhd", "width"), QhdHeight: get("qhd", "height"), QhdFilesize: get("qhd", "filesize"), QhdBitrate: get("qhd", "bitrate"),
	}
}

// sources 对齐 util/video.rs:148-...：按 fhd,hd,qhd,sd,ld 顺序，仅非空 hash 入列。
func (r Resolutions) sources(codec string) []Source {
	out := make([]Source, 0, 5)
	add := func(hash, quality string, w, h, size, bitrate *uint64) {
		if hash == "" {
			return
		}
		out = append(out, Source{Hash: hash, Quality: quality, Codec: codec, Width: w, Height: h, SizeBytes: size, BitRate: bitrate})
	}
	add(r.FhdHash, "fhd", r.FhdWidth, r.FhdHeight, r.FhdFilesize, r.FhdBitrate)
	add(r.HdHash, "hd", r.HdWidth, r.HdHeight, r.HdFilesize, r.HdBitrate)
	add(r.QhdHash, "qhd", r.QhdWidth, r.QhdHeight, r.QhdFilesize, r.QhdBitrate)
	add(r.SdHash, "sd", r.SdWidth, r.SdHeight, r.SdFilesize, r.SdBitrate)
	add(r.LdHash, "ld", r.LdWidth, r.LdHeight, r.LdFilesize, r.LdBitrate)
	return out
}

var knownVideoKeys = map[string]bool{
	"video_id": true, "album_audio_id": true, "hdpic": true, "play_times": true,
	"collection_total": true, "download_total": true, "is_recommend": true, "remark": true,
	"authors": true, "video_name": true, "author_name": true, "intro": true, "publish_date": true,
	"timelength": true,
}

func knownVideoKey(k string) bool {
	if knownVideoKeys[k] {
		return true
	}
	// 分辨率键（含 h265 的 _265 后缀与 mkv_ 前缀）不算 extension。
	return hasResPrefix(k)
}

func hasResPrefix(k string) bool {
	for _, q := range []string{"ld_", "sd_", "hd_", "fhd_", "qhd_", "mkv_"} {
		if len(k) >= len(q) && k[:len(q)] == q {
			return true
		}
	}
	return false
}

func textOf(obj map[string]any, key string) string {
	s, _ := jsonutil.Text(obj[key])
	return s
}

func optUint(obj map[string]any, key string) *uint64   { return jsonutil.OptionalUint(obj[key]) }
func optUint32(obj map[string]any, key string) *uint32 { return jsonutil.OptionalUint32(obj[key]) }

func coverURL(v string) string {
	if v == "" {
		return ""
	}
	return domain.CoverURL(v)
}
