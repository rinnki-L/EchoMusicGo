package audio_match

import (
	"encoding/json"
	"math"

	"probe/api/catalog"
	"probe/apierr"
	"probe/domain"
	"probe/domain/jsonutil"
)

// Convert 是纯函数：原始响应字节 → 识别候选列表。对齐上游 audio_match.rs:125-270。
//
// 解码纪律（沿用本仓库既有约定）：
//   - envelope.status 必须是 1，否则 business(error_code)（上游只看 status，不看 code）；
//   - data 走 recognition_list 归一：数组原样、null/空对象→空、其它→单元素；
//   - 单条候选用 jsonutil 逐字段宽容解码（text/optional/number），坏行整体报错；
//   - trans_param 由 catalog.ApplyTrans 消费生成 rights + ogg 资源；
//   - hash_128/192/320/flac/high/super/ape/other 逐档补 AudioResource；
//   - Confidence = 1 - clamp(distance,0,1)，缺 distance 则 nil；结果按置信度降序。
func Convert(raw []byte) ([]RecognitionMatch, error) {
	parsed, err := jsonutil.Parse(raw)
	if err != nil {
		return nil, apierr.Decode()
	}
	envelope, ok := parsed.(map[string]any)
	if !ok {
		return nil, apierr.Decode()
	}
	status, ok := jsonutil.Unsigned(envelope["status"])
	if !ok {
		return nil, apierr.Decode()
	}
	if status != 1 {
		var code int64
		if decoded, ok := jsonutil.Signed(envelope["error_code"]); ok {
			code = decoded
		}
		return nil, apierr.Business(code)
	}
	rows, err := recognitionList(envelope["data"])
	if err != nil {
		return nil, err
	}
	out := make([]RecognitionMatch, 0, len(rows))
	for _, element := range rows {
		row, ok := element.(map[string]any)
		if !ok {
			return nil, apierr.Decode()
		}
		match, err := convertCandidate(row)
		if err != nil {
			return nil, err
		}
		out = append(out, match)
	}
	// 对齐上游 sort_by(b.confidence.partial_cmp(&a.confidence))：
	// 有置信度的降序在前，nil 置信度排在最后，相等时保持原序（Stable）。
	sortByConfidence(out)
	return out, nil
}

// recognitionList 对齐上游 audio_match.rs:23-36 的 recognition_list：
// 数组→原样，null→空，空对象→空，其它（含非空对象/标量）→单元素。
func recognitionList(v any) ([]any, error) {
	switch t := v.(type) {
	case nil:
		return []any{}, nil
	case []any:
		return t, nil
	case map[string]any:
		if len(t) == 0 {
			return []any{}, nil
		}
		return []any{t}, nil
	default:
		return []any{t}, nil
	}
}

// convertCandidate 对齐 audio_match.rs:125-263 的单条候选映射。
func convertCandidate(row map[string]any) (RecognitionMatch, error) {
	mixSongID := deref(textField(row, "mixsongid"))
	songName := deref(textField(row, "songname"))
	singerName := deref(textField(row, "singername"))
	albumID := deref(textField(row, "album_id"))

	// 艺人：authors 优先；空且 singername 非空时回退为实名一条（:183-196）。
	artists := make([]domain.ArtistRef, 0)
	authorRows, err := recognitionList(row["authors"])
	if err != nil {
		return RecognitionMatch{}, err
	}
	for _, element := range authorRows {
		author, ok := element.(map[string]any)
		if !ok {
			return RecognitionMatch{}, apierr.Decode()
		}
		artists = append(artists, domain.ArtistRef{
			ID:   jsonutil.OptionalUint(author["author_id"]),
			Name: deref(textField(author, "author_name")),
		})
	}
	if len(artists) == 0 && singerName != "" {
		artists = append(artists, domain.ArtistRef{Name: singerName})
	}
	detailed := make([]domain.ArtistDetail, 0, len(artists))
	for _, artist := range artists {
		detailed = append(detailed, domain.ArtistDetail{ID: artist.ID, Name: artist.Name})
	}

	// 专辑名：album 列表里 albumid == album_id 的第一条（:178-182）。
	var albumTitle *string
	albumRows, err := recognitionList(row["album"])
	if err != nil {
		return RecognitionMatch{}, err
	}
	for _, element := range albumRows {
		album, ok := element.(map[string]any)
		if !ok {
			return RecognitionMatch{}, apierr.Decode()
		}
		if deref(textField(album, "albumid")) == albumID {
			title := deref(textField(album, "albumname"))
			albumTitle = &title
			break
		}
	}

	// 权益：res_privilege 里 type=="audio" 的第一条（:134-141）。
	var paymentType, failureCode, oldCopyright *uint32
	var transRaw any
	rightsRows, err := recognitionList(row["res_privilege"])
	if err != nil {
		return RecognitionMatch{}, err
	}
	for _, element := range rightsRows {
		rights, ok := element.(map[string]any)
		if !ok {
			return RecognitionMatch{}, apierr.Decode()
		}
		if deref(textField(rights, "type")) == "audio" {
			paymentType = jsonutil.OptionalUint32(rights["pay_type"])
			failureCode = jsonutil.OptionalUint32(rights["fail_process"])
			oldCopyright = jsonutil.OptionalUint32(rights["old_cpy"])
			transRaw = rights["trans_param"]
			break
		}
	}
	catalogRights, resources, _ := catalog.ApplyTrans(transRaw)

	// 八档音质资源（:142-176）：hash/size/duration/bitrate 任一存在即补一条。
	resources = append(resources, suffixResources(row)...)

	durationMS := numberField(row, "timelength_128")
	providerExtension, _ := json.Marshal(row)

	metadata := domain.SongMetadata{
		AudioID:           jsonutil.OptionalUint(row["songid"]),
		TitleSuffix:       textField(row, "songNameSuffix"),
		AlbumAudioRemark:  deref(textField(row, "remark")),
		SourceFileName:    songName,
		PublishedAt:       textField(row, "publish_date"),
		PublicationCode:   jsonutil.OptionalUint32(row["is_publish"]),
		OriginalityCode:   jsonutil.OptionalUint32(row["is_original"]),
		ProviderExtension: providerExtension,
		PaymentType:       paymentType,
		FailureCode:       failureCode,
		OldCopyrightCode:  oldCopyright,
		Rights:            *catalogRights,
		Resources:         resources,
		Videos:            []domain.VideoReference{},
		Tags:              []domain.SongTag{},
		IPTags:            []domain.SongTag{},
		Recommendation:    domain.RecommendationText{},
		Artists:           detailed,
		RelatedVersions:   []domain.RelatedVersion{},
	}

	song := domain.DiscoverySong{
		SongSummary: domain.SongSummary{
			ID:         mixSongID,
			Hash:       deref(textField(row, "hash_hit")),
			Title:      songName,
			Artists:    artists,
			AlbumID:    albumID,
			AlbumTitle: albumTitle,
			DurationMS: durationMS,
			CoverURL:   domain.CoverURL(deref(textField(row, "union_cover"))),
			Privilege:  jsonutil.OptionalUint32(row["privilege"]),
		},
		Metadata: metadata,
	}

	// dist 为 nil 或非有限值时不冒创置信度（:206-209）。
	distance := jsonutil.OptionalFloat(row["dist"])
	var confidence *float64
	if distance != nil {
		clamped := math.Max(0, math.Min(1, *distance))
		score := 1 - clamped
		confidence = &score
	}

	return RecognitionMatch{
		Song:       song,
		Distance:   distance,
		Confidence: confidence,
		TimeOffset: jsonutil.OptionalInt(row["timeoffset"]),
	}, nil
}

// suffixResources 组装 hash_/filesize_/timelength_/bitrate_ 八档资源（:143-176）。
func suffixResources(row map[string]any) []domain.AudioResource {
	slots := []struct {
		suffix  string
		quality string
		ext     *string
	}{
		{"128", "standard", strPtr("mp3")},
		{"192", "192", strPtr("mp3")},
		{"320", "higher", strPtr("mp3")},
		{"flac", "flac", strPtr("flac")},
		{"high", "hi_res", strPtr("flac")},
		{"super", "master", nil},
		{"ape", "ape", strPtr("ape")},
		{"other", "other", nil},
	}
	out := make([]domain.AudioResource, 0, len(slots))
	for _, slot := range slots {
		hash := textField(row, "hash_"+slot.suffix)
		size := numberField(row, "filesize_"+slot.suffix)
		durationMS := numberField(row, "timelength_"+slot.suffix)
		var bitRate *uint64
		if raw := numberField(row, "bitrate_"+slot.suffix); raw != nil {
			if *raw <= math.MaxUint64/1000 {
				value := *raw * 1000
				bitRate = &value
			}
		}
		if hash == nil && size == nil && durationMS == nil && bitRate == nil {
			continue
		}
		out = append(out, domain.AudioResource{
			Quality:    slot.quality,
			Hash:       hash,
			SizeBytes:  size,
			DurationMS: durationMS,
			BitRateBPS: bitRate,
			Extension:  slot.ext,
		})
	}
	return out
}

func sortByConfidence(matches []RecognitionMatch) {
	// 插入式稳定排序，避免引入额外依赖；候选量很小（multi_result 少量）。
	for i := 1; i < len(matches); i++ {
		for j := i; j > 0 && confidenceLess(matches[j], matches[j-1]); j-- {
			matches[j], matches[j-1] = matches[j-1], matches[j]
		}
	}
}

// confidenceLess 报告 a 是否应排在 b 之前：有分在前、分高在前，nil 最后。
func confidenceLess(a, b RecognitionMatch) bool {
	if a.Confidence == nil {
		return false
	}
	if b.Confidence == nil {
		return true
	}
	return *a.Confidence > *b.Confidence
}

func textField(row map[string]any, key string) *string {
	return jsonutil.OptionalText(row[key])
}

func numberField(row map[string]any, key string) *uint64 {
	return jsonutil.OptionalUint(row[key])
}

func deref(value *string) string {
	if value == nil {
		return ""
	}
	return *value
}

func strPtr(value string) *string { return &value }
