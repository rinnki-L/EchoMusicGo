// Package playlistsong 是公开歌单与云歌单两个曲目端点共享的纯转换层，
// 对齐 EchoMusicNext crates/echo-api/src/util/playlist_song.rs 与
// util/catalog_rights.rs 的 Facts/Metadata/display_title/display_artists。
//
// 本包只做纯函数：不访问网络、文件、时钟或全局状态。两个端点各自持有私有
// wire 结构，解码后把扁平事实填进本包的 Facts 再调用 Convert。
package playlistsong

import (
	"strconv"
	"strings"

	"probe/apierr"
	"probe/domain"
	"probe/domain/jsonutil"
)

// Singer 对齐 util/playlist_song.rs:14-23。字段为传输事实，允许文本 id。
type Singer struct {
	ID      *uint64 `json:"id"`
	Name    string  `json:"name"`
	Avatar  *string `json:"avatar"`
	Publish *uint32 `json:"publish"`
}

// FromParts 对齐 Singer::from_parts（playlist_song.rs:27-39）：云歌单作者行
// 投影到共享 singer 形状，不发明 provider 字段。
func FromParts(id *uint64, name string, avatar *string, publish *uint32) Singer {
	return Singer{ID: id, Name: name, Avatar: avatar, Publish: publish}
}

func (s Singer) detail() domain.ArtistDetail {
	var avatar *string
	if s.Avatar != nil {
		v := domain.CoverURL(*s.Avatar)
		avatar = &v
	}
	return domain.ArtistDetail{
		ID:              s.ID,
		Name:            s.Name,
		AvatarURL:       avatar,
		PublicationCode: s.Publish,
	}
}

// DisplayTitle 对齐 display_title（playlist_song.rs:52-61）：只切第一个
// " - " 分隔符，保留标题中后续分隔符；大小写不敏感地剥离已知扩展名。
func DisplayTitle(name string, _ []Singer) string {
	title := name
	if i := strings.Index(name, " - "); i >= 0 {
		title = name[i+3:]
	}
	lower := strings.ToLower(title)
	for _, ext := range [...]string{".mp3", ".flac", ".wav", ".aac", ".m4a", ".ape"} {
		if strings.HasSuffix(lower, ext) {
			return title[:len(title)-len(ext)]
		}
	}
	return title
}

// filenameArtistName 对齐 playlist_song.rs:62-70：只有当 singerinfo 全部为空
// 时才从文件名前缀推断展示用艺人，且不带可导航 id。
func filenameArtistName(name string, artists []Singer) *string {
	for _, a := range artists {
		if strings.TrimSpace(a.Name) != "" {
			return nil
		}
	}
	i := strings.Index(name, " - ")
	if i < 0 {
		return nil
	}
	artist := strings.TrimSpace(name[:i])
	if artist == "" {
		return nil
	}
	return &artist
}

// DisplayArtists 对齐 display_artists（playlist_song.rs:71-83）。
func DisplayArtists(name string, artists []Singer) []domain.ArtistRef {
	if derived := filenameArtistName(name, artists); derived != nil {
		return []domain.ArtistRef{{Name: *derived}}
	}
	out := make([]domain.ArtistRef, 0, len(artists))
	for _, a := range artists {
		out = append(out, domain.ArtistRef{ID: a.ID, Name: a.Name})
	}
	return out
}

// Facts 对齐 util/playlist_song.rs:85-112 的扁平增强字段（#[serde(flatten)]）。
// 上游 30+ key ALLOWLIST 只约束诊断信息中允许出现的字段名（decode_value 的
// fields 参数）；Go 版用私有结构 + jsonutil 宽容解码达到同等安全性质：未知键
// 被忽略，错误信息只含字段名、不含值，见报告对宽容解码的说明。
type Facts struct {
	AudioID     *uint64             `json:"audio_id"`
	Language    *string             `json:"language"`
	PublishDate *string             `json:"publish_date"`
	MediaOldCpy *uint32             `json:"media_old_cpy"`
	MVHash      *string             `json:"mvhash"`
	MVType      *uint32             `json:"mvtype"`
	MVTrack     *uint32             `json:"mvtrack"`
	Size        *uint64             `json:"size"`
	Bitrate     *uint64             `json:"bitrate"`
	ExtName     *string             `json:"extname"`
	TransParam  any                 `json:"trans_param"`
	TagMap      *map[string]*uint64 `json:"tagmap"`
	Remark      *string             `json:"remark"`
}

// RelatedResource 对齐 playlist_song.rs:137-149。
type RelatedResource struct {
	Hash      string  `json:"hash"`
	Size      *uint64 `json:"size"`
	Bitrate   *uint64 `json:"bitrate"`
	Privilege *uint32 `json:"privilege"`
	Level     *uint32 `json:"level"`
}

// Download 对齐 playlist_song.rs:150-160。
type Download struct {
	Hash        string  `json:"hash"`
	Status      *uint32 `json:"status"`
	PayType     *uint32 `json:"pay_type"`
	FailProcess *uint32 `json:"fail_process"`
}

// Metadata 对齐 playlist_song.rs:113-136 的 Metadata。
// 子结构复用 domain 现有 DTO；端点独有字段（album_details_id / genre_map /
// related_resources / downloads 等）留在本共享包，不污染 domain/。
type Metadata struct {
	AudioID            *uint64                `json:"audio_id"`
	AlbumDetailsID     *uint64                `json:"album_details_id"`
	Language           *string                `json:"language"`
	PublishedAt        *string                `json:"published_at"`
	SourceFileName     string                 `json:"source_file_name"`
	FilenameArtistName *string                `json:"filename_artist_name"`
	TitleSuffix        *string                `json:"title_suffix"`
	AlbumAudioRemark   *string                `json:"album_audio_remark"`
	OldCopyrightCode   *uint32                `json:"old_copyright_code"`
	PaymentType        *uint32                `json:"payment_type"`
	FailureCode        *uint32                `json:"failure_code"`
	PublicationCode    *uint32                `json:"publication_code"`
	HasAccompaniment   *bool                  `json:"has_accompaniment"`
	Rights             *domain.CatalogRights  `json:"rights"`
	Resources          []domain.AudioResource `json:"resources"`
	Videos             []domain.VideoReference `json:"videos"`
	Artists            []domain.ArtistDetail  `json:"artists"`
	GenreMap           *map[string]*uint64    `json:"genre_map"`
	RelatedResources   []RelatedResource      `json:"related_resources"`
	Downloads          []Download             `json:"downloads"`
	AccompanimentCode  *uint32                `json:"accompaniment_code"`
}

func boolean(value *uint32) *bool {
	if value == nil {
		return nil
	}
	switch *value {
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

func multiplyChecked(value, factor uint64) (uint64, bool) {
	if value != 0 && value > ^uint64(0)/factor {
		return 0, false
	}
	return value * factor, true
}

func quality(level *uint32) string {
	if level != nil {
		switch *level {
		case 2:
			return "128"
		case 4:
			return "320"
		case 5:
			return "flac"
		case 6:
			return "high"
		case 7:
			return "level_7"
		}
	}
	return "unspecified"
}

// Convert 对齐 Facts::convert（playlist_song.rs:161-318）。
func (f Facts) Convert(hash, title string, duration *uint64, artists []Singer,
	related []RelatedResource, downloads []Download,
	payment, failure, publication, accompaniment *uint32,
) (Metadata, *apierr.ApiError) {
	rights, resources, titleSuffix := ConvertTransParam(f.TransParam)

	baseDownload := findDownload(downloads, hash)
	for _, item := range related {
		download := findDownload(downloads, item.Hash)
		var bitRateBPS *uint64
		if item.Bitrate != nil {
			if v, ok := multiplyChecked(*item.Bitrate, 1000); ok {
				bitRateBPS = &v
			}
		}
		var extension *string
		if item.Hash == hash {
			extension = f.ExtName
		}
		resources = append(resources, domain.AudioResource{
			Quality:        quality(item.Level),
			Hash:           stringPtr(item.Hash),
			SizeBytes:      item.Size,
			DurationMS:     durationOf(item.Hash == hash, duration),
			BitRateBPS:     bitRateBPS,
			Extension:      extension,
			Privilege:      item.Privilege,
			// 上游 playlist_song.rs:243-249：相关资源条目只取
			// download.and_then(...)，不回退入参。
			PaymentType:    downloadField(download, func(d *Download) *uint32 { return d.PayType }),
			FailureCode:    downloadField(download, func(d *Download) *uint32 { return d.FailProcess }),
			DownloadStatus: statusOf(download),
		})
	}

	if f.Size != nil || f.Bitrate != nil || f.ExtName != nil || baseDownload != nil {
		q := "unspecified"
		if f.Bitrate != nil {
			q = strconv.FormatUint(*f.Bitrate, 10)
		}
		var bitRateBPS *uint64
		if f.Bitrate != nil {
			v, ok := multiplyChecked(*f.Bitrate, 1000)
			if !ok {
				return Metadata{}, apierr.NumericOverflow()
			}
			bitRateBPS = &v
		}
		resources = append(resources, domain.AudioResource{
			Quality:        q,
			Hash:           stringPtr(hash),
			SizeBytes:      f.Size,
			DurationMS:     duration,
			BitRateBPS:     bitRateBPS,
			Extension:      f.ExtName,
			Privilege:      nil,
			// 上游 playlist_song.rs:257-283：这条资源的 payment/failure
			// 直接用入参，只有 download_status 取 base_download。
			PaymentType:    payment,
			FailureCode:    failure,
			DownloadStatus: statusOf(baseDownload),
		})
	}

	var videos []domain.VideoReference
	if f.MVHash != nil || f.MVType != nil || f.MVTrack != nil {
		videos = []domain.VideoReference{{
			Hash:  f.MVHash,
			Kind:  f.MVType,
			Track: trackOf(f.MVTrack),
		}}
	}

	artistDetails := make([]domain.ArtistDetail, 0, len(artists))
	for _, a := range artists {
		artistDetails = append(artistDetails, a.detail())
	}

	if resources == nil {
		resources = []domain.AudioResource{}
	}
	if videos == nil {
		videos = []domain.VideoReference{}
	}
	if related == nil {
		related = []RelatedResource{}
	}
	if downloads == nil {
		downloads = []Download{}
	}

	return Metadata{
		AudioID:            f.AudioID,
		Language:           languageOf(f.Language),
		PublishedAt:        f.PublishDate,
		SourceFileName:     title,
		FilenameArtistName: filenameArtistName(title, artists),
		TitleSuffix:        titleSuffix,
		AlbumAudioRemark:   f.Remark,
		OldCopyrightCode:   f.MediaOldCpy,
		// 上游 playlist_song.rs:286-307：Metadata 级是
		// payment.or_else(base_download.pay_type)，即显式入参优先。
		PaymentType:        preferArg(payment, baseDownload, func(d *Download) *uint32 { return d.PayType }),
		FailureCode:        preferArg(failure, baseDownload, func(d *Download) *uint32 { return d.FailProcess }),
		PublicationCode:    publication,
		HasAccompaniment:   boolean(accompaniment),
		Rights:             rights,
		Resources:          resources,
		Videos:             videos,
		Artists:            artistDetails,
		GenreMap:           f.TagMap,
		RelatedResources:   related,
		Downloads:          downloads,
		AccompanimentCode:  accompaniment,
	}, nil
}

func stringPtr(s string) *string {
	if s == "" {
		return nil
	}
	return &s
}

func durationOf(same bool, duration *uint64) *uint64 {
	if same {
		return duration
	}
	return nil
}

func findDownload(downloads []Download, hash string) *Download {
	for i := range downloads {
		if downloads[i].Hash == hash {
			return &downloads[i]
		}
	}
	return nil
}

// preferArg 实现上游 `arg.or_else(|| download.and_then(f))`：显式入参优先，
// 入参缺失才回退到 download 对应字段。
func preferArg(arg *uint32, d *Download, f func(*Download) *uint32) *uint32 {
	if arg != nil {
		return arg
	}
	return downloadField(d, f)
}

// downloadField 实现上游 `download.and_then(f)`：只取 download 字段，
// 没有 download 或字段缺失都返回 nil，不回退任何入参。
func downloadField(d *Download, f func(*Download) *uint32) *uint32 {
	if d == nil {
		return nil
	}
	return f(d)
}

func statusOf(d *Download) *uint32 {
	if d != nil {
		return d.Status
	}
	return nil
}

func trackOf(v *uint32) *string {
	if v == nil {
		return nil
	}
	s := strconv.FormatUint(uint64(*v), 10)
	return &s
}

// languageOf 对齐上游 response::optional：只有 null 映射成 None，
// 空串是合法的 Some("")，不能归一成 nil。
func languageOf(v *string) *string {
	return v
}

// wireTransParam 对齐 util/catalog_rights.rs:43-102 的 WireTrans。
type wireTransParam struct {
	QualityMap     *domain.QualityMap   `json:"qualitymap"`
	Classification *map[string]*uint64  `json:"classmap"`
	IPMap          *domain.EncodedMap   `json:"ipmap"`
	CpyAttr0       *uint64              `json:"cpy_attr0"`
	CpyMap         *string              `json:"cpy_map"`
	CpyGrade       *uint32              `json:"cpy_grade"`
	CpyLevel       *uint32              `json:"cpy_level"`
	Display        *uint64              `json:"display"`
	DisplayRate    *uint32              `json:"display_rate"`
	PayBlockTpl    *uint32              `json:"pay_block_tpl"`
	AppidBlock     *string              `json:"appid_block"`
	MusicpackAdv   *uint32              `json:"musicpack_advance"`
	IsOriginal     *uint32              `json:"is_original"`
	HashOffset     *domain.PreviewRange `json:"hash_offset"`
	HashMultitrack *string              `json:"hash_multitrack"`
	UnionCover     *string              `json:"union_cover"`
	Ogg128Hash     *string              `json:"ogg_128_hash"`
	Ogg128Size     *uint64              `json:"ogg_128_filesize"`
	Ogg320Hash     *string              `json:"ogg_320_hash"`
	Ogg320Size     *uint64              `json:"ogg_320_filesize"`
	SongnameSuffix *string              `json:"songname_suffix"`
	AudioPrivilege *uint32              `json:"audio_privilege"`
	FreeForAd      *uint32              `json:"free_for_ad"`
	FreeLimited    *uint32              `json:"free_limited"`
	VoiceAd        *wireVoiceAd         `json:"voice_ad"`
	Language       string               `json:"language"`
}

type wireVoiceAd struct {
	StartMS  *uint64 `json:"start_ms"`
	FileSize *uint64 `json:"filesize"`
	Hash     *string `json:"hash"`
}

func nonEmptyPreview(p *domain.PreviewRange) *domain.PreviewRange {
	if p != nil && p.IsEmpty() {
		return nil
	}
	return p
}

func coverURLPtr(value *string) *string {
	if value == nil {
		return nil
	}
	covered := domain.CoverURL(*value)
	return &covered
}

// ConvertTransParam 对齐 WireTrans::convert（catalog_rights.rs:118-169）。
// 对齐上游 trans_param 解码失败的宽容语义（playlist_song.rs:182-220 .ok()），
// 返回 (nil, nil, nil)；空对象也视为无数据。
func ConvertTransParam(raw any) (*domain.CatalogRights, []domain.AudioResource, *string) {
	if raw == nil {
		return nil, []domain.AudioResource{}, nil
	}
	if obj, ok := raw.(map[string]any); ok && len(obj) == 0 {
		return nil, []domain.AudioResource{}, nil
	}
	// 上游 playlist_song.rs:182-220：非对象 trans_param 走
	// decode_value::<WireTrans>(...).ok() → None，rights 为 nil，
	// 不是零值 CatalogRights。这里显式判类型，不靠 FromValue 宽容。
	if _, ok := raw.(map[string]any); !ok {
		return nil, []domain.AudioResource{}, nil
	}
	var t wireTransParam
	if err := jsonutil.FromValue(raw, &t); err != nil {
		return nil, []domain.AudioResource{}, nil
	}
	resources := []domain.AudioResource{}
	for _, entry := range []struct {
		quality string
		hash    *string
		size    *uint64
	}{
		{"ogg_128", t.Ogg128Hash, t.Ogg128Size},
		{"ogg_320", t.Ogg320Hash, t.Ogg320Size},
	} {
		if entry.hash == nil && entry.size == nil {
			continue
		}
		extension := "ogg"
		resources = append(resources, domain.AudioResource{
			Quality:   entry.quality,
			Hash:      entry.hash,
			SizeBytes: entry.size,
			Extension: &extension,
		})
	}
	var voiceAd *domain.VoiceAd
	if t.VoiceAd != nil {
		voiceAd = &domain.VoiceAd{
			StartMS:   t.VoiceAd.StartMS,
			SizeBytes: t.VoiceAd.FileSize,
			Hash:      t.VoiceAd.Hash,
		}
	}
	rights := &domain.CatalogRights{
		QualityMap:          t.QualityMap,
		Classification:      t.Classification,
		IPMap:               t.IPMap,
		CopyrightAttributes: t.CpyAttr0,
		CopyrightScope:      t.CpyMap,
		CopyrightGrade:      t.CpyGrade,
		CopyrightLevel:      t.CpyLevel,
		DisplayCode:         t.Display,
		DisplayRate:         t.DisplayRate,
		PaymentTemplate:     t.PayBlockTpl,
		BlockedApplications: t.AppidBlock,
		OriginalityCode:     t.IsOriginal,
		AdvanceCode:         t.MusicpackAdv,
		Preview:             nonEmptyPreview(t.HashOffset),
		MultitrackHash:      t.HashMultitrack,
		CoverURL:            coverURLPtr(t.UnionCover),
		AudioPrivilege:      t.AudioPrivilege,
		FreeForAd:           t.FreeForAd,
		FreeLimited:         t.FreeLimited,
		VoiceAd:             voiceAd,
	}
	return rights, resources, t.SongnameSuffix
}
