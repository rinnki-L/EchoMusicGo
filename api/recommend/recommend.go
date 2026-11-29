// Package recommend 提供推荐歌曲（daily/style 等）共享的 song wire→DTO 纯函数。
//
// 对齐上游 crates/echo-api/src/util/recommendation_song.rs:158 Song::convert，
// 被 everyday_recommend / everyday_style_recommend 等端点复用。
// 本包不注册 operation、不访问网络/时钟/全局状态。
package recommend

import (
	"encoding/json"
	"strconv"
	"strings"

	"probe/api/catalog"
	"probe/apierr"
	"probe/domain"
	"probe/domain/jsonutil"
)

// Decimal 对齐 recommendation_song.rs:154 decimal() 的 u64 解析校验：
// 返回 s 能否被 Rust u64::from_str 接受。接受十进制数字（含前导 '+'，
// 与 Rust 及 jsonutil.Unsigned 一致），拒绝空串、负号、小数点、指数、
// 空白与溢出（>u64 最大值）。
func Decimal(s string) bool {
	if s == "" {
		return false
	}
	if s[0] == '+' {
		s = s[1:]
	}
	if s == "" {
		return false
	}
	for i := 0; i < len(s); i++ {
		if s[i] < '0' || s[i] > '9' {
			return false
		}
	}
	_, err := strconv.ParseUint(s, 10, 64)
	return err == nil
}

// Song 把推荐歌曲的原始响应（jsonutil.Parse 的 IR 或原始 JSON 字节）转成
// domain.DiscoverySong。对齐 recommendation_song.rs:158-295：
//
//   - 6 档音质资源 128/192/320/flac/ape/other（hash/size/duration/bitrate）；
//   - time_length 秒 ×1000（checked，溢出→nil），320 档用 timelength_320；
//   - bit_rate_bps 仅 128 档取 bitrate×1000（checked）；
//   - singerinfo→ArtistRef + ArtistDetail，id 走 decimal().ok()；
//   - trans_param 由 catalog.ApplyTrans 消费（rights + ogg 资源）；
//   - mv_hash 非空→VideoReference；tags/ips_tags→SongTag。
//
// 数字字符串一律精确解码（jsonutil），可选字段宽容；错误只来自 apierr 工厂，
// 不含响应内容/凭证。
func Song(raw any) (*domain.DiscoverySong, error) {
	var w wireSong
	switch v := raw.(type) {
	case nil:
		// 空输入按全默认字段处理。
	case []byte:
		parsed, err := jsonutil.Parse(v)
		if err != nil {
			return nil, apierr.Decode()
		}
		if err := jsonutil.FromValue(parsed, &w); err != nil {
			return nil, apierr.Decode()
		}
	case json.RawMessage:
		parsed, err := jsonutil.Parse(v)
		if err != nil {
			return nil, apierr.Decode()
		}
		if err := jsonutil.FromValue(parsed, &w); err != nil {
			return nil, apierr.Decode()
		}
	default:
		if err := jsonutil.FromValue(v, &w); err != nil {
			return nil, apierr.Decode()
		}
	}

	rights, oggResources, _ := catalog.ApplyTrans(w.TransParam)

	// 6 档资源：顺序与上游完全一致（128/192/320/flac/ape/other）。
	resources := oggResources
	resources = append(resources, qualityResources(w)...)

	artists := make([]domain.ArtistDetail, 0, len(w.Singerinfo))
	refs := make([]domain.ArtistRef, 0, len(w.Singerinfo))
	for _, s := range w.Singerinfo {
		var id *uint64
		if Decimal(s.ID) {
			v, _ := strconv.ParseUint(strings.TrimPrefix(s.ID, "+"), 10, 64)
			id = &v
		}
		var publication *uint32
		if s.IsPublish != nil && Decimal(*s.IsPublish) {
			if v, err := strconv.ParseUint(strings.TrimPrefix(*s.IsPublish, "+"), 10, 64); err == nil && v <= 0xFFFF_FFFF {
				p := uint32(v)
				publication = &p
			}
		}
		artists = append(artists, domain.ArtistDetail{
			ID: id, Name: s.Name, AvatarURL: nil, PublicationCode: publication,
		})
		refs = append(refs, domain.ArtistRef{ID: id, Name: s.Name})
	}

	videos := make([]domain.VideoReference, 0, 1)
	if w.MvHash != "" {
		videos = append(videos, domain.VideoReference{
			Hash: strPtr(w.MvHash), Kind: w.MvType,
		})
	}

	duration := mul1000(w.TimeLength)
	albumTitle := w.AlbumName
	cover := domain.CoverURL(w.SizableCover)

	return &domain.DiscoverySong{
		SongSummary: domain.SongSummary{
			ID:         w.AlbumAudioID,
			Hash:       w.Hash,
			Title:      w.Songname,
			Artists:    refs,
			AlbumID:    w.AlbumID,
			AlbumTitle: &albumTitle,
			DurationMS: duration,
			CoverURL:   cover,
			Privilege:  w.Privilege,
		},
		Metadata: domain.SongMetadata{
			AudioID:               w.Songid,
			OriginalTitle:         strPtr(w.OriAudioName),
			OfficialTitle:         strPtr(w.OfficialSongname),
			TitleSuffix:           strPtr(w.SuffixAudioName),
			AlbumAudioRemark:      w.AlbumAudioRemark,
			SourceFileName:        w.Filename,
			Language:              strPtr(w.Language),
			PublishedAt:           strPtr(w.PublishDate),
			PublicationCode:       w.IsPublishU32,
			OriginalityCode:       w.IsOriginal,
			HasAccompaniment:      boolean(w.HasAccompany),
			AccompanimentCode:     w.HasAccompany,
			RelatedGoodsExtension: w.RelateGoods,
			ProviderExtension:     nil,
			PaymentType:           w.PayType,
			FailureCode:           w.FailProcess,
			OldCopyrightCode:      w.OldCpy,
			Rights:                *rights,
			Resources:             resources,
			Videos:                videos,
			Tags:                  mapTags(w.Tags),
			IPTags:                mapIPTags(w.IpsTags),
			Recommendation: domain.RecommendationText{
				Headline:  w.RecCopyWrite,
				Detail:    w.RecSubCopyWrite,
				RankLabel: w.RankLabel,
			},
			Ranking:         nil,
			Artists:         artists,
			RelatedVersions: []domain.RelatedVersion{},
		},
	}, nil
}

// wireSong 逐字段照抄 recommendation_song.rs:9-105 的 Song wire。
type wireSong struct {
	AlbumAudioID     string          `json:"album_audio_id"`
	AlbumID          string          `json:"album_id"`
	Hash             string          `json:"hash"`
	Songname         string          `json:"songname"`
	AlbumName        string          `json:"album_name"`
	TimeLength       *uint64         `json:"time_length"`
	SizableCover     string          `json:"sizable_cover"`
	Privilege        *uint32         `json:"privilege"`
	RelateGoods      json.RawMessage `json:"relate_goods"`
	Singerinfo       []wireSinger    `json:"singerinfo"`
	Songid           *uint64         `json:"songid"`
	OriAudioName     string          `json:"ori_audio_name"`
	OfficialSongname string          `json:"official_songname"`
	SuffixAudioName  string          `json:"suffix_audio_name"`
	AlbumAudioRemark string          `json:"album_audio_remark"`
	Filename         string          `json:"filename"`
	Language         string          `json:"language"`
	PublishDate      string          `json:"publish_date"`
	IsPublishU32     *uint32         `json:"is_publish"`
	IsOriginal       *uint32         `json:"is_original"`
	HasAccompany     *uint32         `json:"has_accompany"`
	PayType          *uint32         `json:"pay_type"`
	FailProcess      *uint32         `json:"fail_process"`
	OldCpy           *uint32         `json:"old_cpy"`
	Hash128          string          `json:"hash_128"`
	Hash192          string          `json:"hash_192"`
	Hash320          string          `json:"hash_320"`
	HashFlac         string          `json:"hash_flac"`
	HashApe          string          `json:"hash_ape"`
	HashOther        string          `json:"hash_other"`
	Filesize128      *uint64         `json:"filesize_128"`
	Filesize192      *uint64         `json:"filesize_192"`
	Filesize320      *uint64         `json:"filesize_320"`
	FilesizeFlac     *uint64         `json:"filesize_flac"`
	FilesizeApe      *uint64         `json:"filesize_ape"`
	FilesizeOther    *uint64         `json:"filesize_other"`
	Timelength320    *uint64         `json:"timelength_320"`
	Bitrate          *uint64         `json:"bitrate"`
	Extname          string          `json:"extname"`
	MvHash           string          `json:"mv_hash"`
	MvType           *uint32         `json:"mv_type"`
	TransParam       any             `json:"trans_param"`
	Tags             []wireTag       `json:"tags"`
	IpsTags          any             `json:"ips_tags"`
	RecCopyWrite     string          `json:"rec_copy_write"`
	RecSubCopyWrite  string          `json:"rec_sub_copy_write"`
	RankLabel        *string         `json:"rank_label"`
}

type wireSinger struct {
	ID        string  `json:"id"`
	Name      string  `json:"name"`
	IsPublish *string `json:"is_publish"`
}

type wireTag struct {
	TagID    string `json:"tag_id"`
	TagName  string `json:"tag_name"`
	ParentID string `json:"parent_id"`
}

type wireIpTag struct {
	IPID *string `json:"ip_id"`
	Name *string `json:"name"`
	PID  *string `json:"pid"`
}

// qualityResources 组装 6 档资源，对齐 recommendation_song.rs:161-197。
func qualityResources(w wireSong) []domain.AudioResource {
	slots := []struct {
		quality string
		hash    string
		size    *uint64
		seconds *uint64
		ext     *string
		rate    *uint64
	}{
		{"128", w.Hash128, w.Filesize128, w.TimeLength, strPtr(w.Extname), w.Bitrate},
		{"192", w.Hash192, w.Filesize192, nil, nil, nil},
		{"320", w.Hash320, w.Filesize320, w.Timelength320, nil, nil},
		{"flac", w.HashFlac, w.FilesizeFlac, nil, nil, nil},
		{"ape", w.HashApe, w.FilesizeApe, nil, nil, nil},
		{"other", w.HashOther, w.FilesizeOther, nil, nil, nil},
	}
	out := make([]domain.AudioResource, 0, len(slots))
	for _, s := range slots {
		r := domain.AudioResource{
			Quality:    s.quality,
			Hash:       strPtr(s.hash),
			SizeBytes:  s.size,
			DurationMS: mul1000(s.seconds),
			Extension:  s.ext,
		}
		if s.quality == "128" {
			r.BitRateBPS = mul1000(s.rate)
		}
		out = append(out, r)
	}
	return out
}

func mapTags(tags []wireTag) []domain.SongTag {
	out := make([]domain.SongTag, 0, len(tags))
	for _, t := range tags {
		id, name, parent := t.TagID, t.TagName, t.ParentID
		out = append(out, domain.SongTag{ID: &id, Name: &name, ParentID: &parent})
	}
	return out
}

// mapIPTags 对齐上游 untagged enum IpTags：List(Vec<IpTag>) 或 Entry(IpTag)；
// 空条目（三字段全 nil）→ 空集合。null / 空对象 → 空集合。
func mapIPTags(v any) []domain.SongTag {
	switch t := v.(type) {
	case []any:
		out := make([]domain.SongTag, 0, len(t))
		for _, e := range t {
			var tag wireIpTag
			if err := jsonutil.FromValue(e, &tag); err == nil {
				out = append(out, domain.SongTag{ID: tag.IPID, Name: tag.Name, ParentID: tag.PID})
			}
		}
		return out
	case map[string]any:
		var tag wireIpTag
		if err := jsonutil.FromValue(t, &tag); err != nil || (tag.IPID == nil && tag.Name == nil && tag.PID == nil) {
			return []domain.SongTag{}
		}
		return []domain.SongTag{{ID: tag.IPID, Name: tag.Name, ParentID: tag.PID}}
	default:
		return []domain.SongTag{}
	}
}

// boolean 对齐 numeric.rs:6 boolean：0→false，1→true，其余→nil。
func boolean(v *uint32) *bool {
	if v == nil {
		return nil
	}
	switch *v {
	case 0:
		b := false
		return &b
	case 1:
		b := true
		return &b
	default:
		return nil
	}
}

func mul1000(v *uint64) *uint64 {
	if v == nil {
		return nil
	}
	if *v > ^uint64(0)/1000 {
		return nil // checked_mul 溢出 → nil
	}
	m := *v * 1000
	return &m
}

func strPtr(s string) *string { return &s }
