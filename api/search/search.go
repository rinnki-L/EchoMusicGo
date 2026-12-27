// Package search 实现 EchoMusicNext crates/echo-api/src/module/search.rs 的
// 六种搜索端点。逐行对照 Rust 移植，不引入端点特有加密/回退。
package search

import (
	"context"
	"encoding/json"
	"net/http"
	"strconv"
	"strings"

	"probe/apierr"
	"probe/apiutil"
	"probe/domain"
	"probe/domain/jsonutil"
)

// Client 是 RequestEndpoint 的最小接口，apiutil.Client 天然满足；
// 测试可注入假实现（记录请求、返回固定响应字节）。
type Client interface {
	RequestEndpoint(ctx context.Context, id apiutil.Identity, ep apiutil.Endpoint) ([]byte, error)
}

// SearchKind / SearchQuery / SearchResults 复用 domain 的契约类型。
type (
	SearchKind    = domain.SearchKind
	SearchQuery   = domain.SearchQuery
	SearchResults = domain.SearchResults
)

const (
	KindSong    = domain.KindSong
	KindAlbum   = domain.KindAlbum
	KindAuthor  = domain.KindAuthor
	KindSpecial = domain.KindSpecial
	KindLyric   = domain.KindLyric
	KindMv      = domain.KindMv
	// KindAudiobook 走 album 搜索端点，category=2。
	KindAudiobook = domain.KindAudiobook
)

const searchRouter = "complexsearch.kugou.com"

// Execute 对齐 search.rs:628-691：只做一次请求，无回退/质量重试。
// 返回的字节是 tagged 结构 {"kind":...,"page":...} 的 JSON（domain.SearchResults
// 自身无 JSON 标签，故在本包统一按上游 serde 形状编码）。
func Execute(ctx context.Context, client Client, identity apiutil.Identity, q SearchQuery) ([]byte, error) {
	results, err := ExecuteDTO(ctx, client, identity, q)
	if err != nil {
		return nil, err
	}
	return marshalResults(results)
}

// ExecuteDTO 与 Execute 走同一条请求链，但直接返回 Convert 后的强类型结果，
// 省去 marshal→unmarshal 往返。供 services 等上层消费（见 01-architecture.md §1.2）。
func ExecuteDTO(ctx context.Context, client Client, identity apiutil.Identity, q SearchQuery) (*SearchResults, error) {
	ep, apiErr := buildEndpoint(identity, q)
	if apiErr != nil {
		return nil, apiErr
	}
	bytes, err := client.RequestEndpoint(ctx, identity, ep)
	if err != nil {
		return nil, err
	}
	return Convert(q.Kind, bytes)
}

// buildEndpoint 对齐 search.rs:633-689：入参校验 + 公共/分支参数 + path/router。
func buildEndpoint(identity apiutil.Identity, q SearchQuery) (apiutil.Endpoint, *apierr.ApiError) {
	if strings.TrimSpace(q.Keyword) == "" || q.Page == 0 || q.PageSize < 1 || q.PageSize > 100 {
		return apiutil.Endpoint{}, apierr.New(apierr.KindInput, "搜索关键词或分页参数无效")
	}
	params := map[string]string{
		"keyword":      q.Keyword,
		"page":         strconv.FormatUint(uint64(q.Page), 10),
		"pagesize":     strconv.FormatUint(uint64(q.PageSize), 10),
		"platform":     "AndroidFilter",
		"iscorrection": "1",
	}
	var path string
	switch q.Kind {
	case KindSong:
		// search.rs:646-654：显式带 userid（即使为 0）；省略会得到 error 152。
		params["userid"] = strconv.FormatUint(identity.UserID, 10)
		params["clientver"] = "201"
		params["privilegefilter"] = "0"
		params["area_code"] = "1"
		params["dopicfull"] = "1"
		// search.rs:718：歌曲搜索带 tag=em，服务端才会在命中词上打 <em>…</em>
		// 标记；缺此参数真实响应不带标记，search_text.go 的清洗/高亮区间不触发。
		params["tag"] = "em"
		path = "/v2/search/song"
	case KindAlbum, KindAudiobook:
		params["clientver"] = "201"
		if q.Kind == KindAudiobook {
			params["category"] = "2"
		} else {
			params["category"] = "1"
		}
		params["sorttype"] = "0"
		params["searchsong"] = "0"
		path = "/v1/search/album"
	case KindAuthor, KindSpecial, KindLyric, KindMv:
		params["albumhide"] = "0"
		params["nocollect"] = "0"
		switch q.Kind {
		case KindAuthor:
			path = "/v1/search/author"
		case KindSpecial:
			path = "/v1/search/special"
		case KindLyric:
			path = "/v1/search/lyric"
		case KindMv:
			path = "/v1/search/mv"
		}
	default:
		return apiutil.Endpoint{}, apierr.New(apierr.KindInput, "搜索关键词或分页参数无效")
	}
	return apiutil.Endpoint{
		Origin: apiutil.OriginGateway,
		Path:   path,
		Router: searchRouter,
		Method: http.MethodGet,
		Params: params,
	}, nil
}

// marshalResults 对齐 SearchResults 的 serde(tag="kind", content="page",
// rename_all="snake_case") 输出：{"kind":"songs","page":{...}}。
func marshalResults(results *SearchResults) ([]byte, error) {
	body, err := json.Marshal(results.Value)
	if err != nil {
		return nil, apierr.Encoding()
	}
	out, err := json.Marshal(struct {
		Kind string          `json:"kind"`
		Page json.RawMessage `json:"page"`
	}{Kind: results.Kind, Page: body})
	if err != nil {
		return nil, apierr.Encoding()
	}
	return out, nil
}

// ---------------- wire 解码 ----------------

// wireEnvelope 对齐 search.rs:30-38：status/error_code 严格，data 默认零值。
type wireEnvelope struct {
	Status    uint32 `json:"status"`
	ErrorCode int64  `json:"error_code"`
	Data      any    `json:"data"`
}

// wirePage 对齐 search.rs:39-50：可选标量 + list 宽容。
type wirePage struct {
	Page     *uint32 `json:"page"`
	PageSize *uint32 `json:"pagesize"`
	Total    *uint64 `json:"total"`
	Lists    []any   `json:"lists"`
}

// decodePage 对齐 search.rs:68-72：decode → success(status,code) → from_value(data)。
// data 为 null/缺失时 serde 默认零值（空 WirePage）。
func decodePage(bytes []byte) (wirePage, *apierr.ApiError) {
	var envelope wireEnvelope
	root, err := jsonutil.Parse(bytes)
	if err != nil {
		return wirePage{}, apierr.Decode()
	}
	if err := decodeFrom(root, &envelope); err != nil {
		return wirePage{}, apierr.Decode()
	}
	if failure := apierr.Success(envelope.Status, envelope.ErrorCode); failure != nil {
		return wirePage{}, failure
	}
	var page wirePage
	if envelope.Data != nil {
		if err := decodeFrom(envelope.Data, &page); err != nil {
			return wirePage{}, apierr.Decode()
		}
	}
	return page, nil
}

// toPage 对齐 WirePage::map（search.rs:51-67）。
func toPage[T any](page wirePage, convert func(any) (T, *apierr.ApiError)) (*domain.Page[T], *apierr.ApiError) {
	items := make([]T, 0, len(page.Lists))
	for _, row := range page.Lists {
		item, err := convert(row)
		if err != nil {
			return nil, err
		}
		items = append(items, item)
	}
	return &domain.Page[T]{
		Page:     page.Page,
		PageSize: page.PageSize,
		Total:    page.Total,
		Items:    items,
	}, nil
}

// Convert 对齐 search.rs:538-627：按 kind 解码并转成 domain.SearchResults。
func Convert(kind SearchKind, bytes []byte) (*SearchResults, error) {
	switch kind {
	case KindSong:
		page, err := decodePage(bytes)
		if err != nil {
			return nil, err
		}
		p, err := toPage(page, convertSongRow)
		if err != nil {
			return nil, err
		}
		return &SearchResults{Kind: domain.ResultsSongs, Value: p}, nil
	case KindAlbum, KindAudiobook:
		page, err := decodePage(bytes)
		if err != nil {
			return nil, err
		}
		p, err := toPage(page, convertAlbumRow)
		if err != nil {
			return nil, err
		}
		return &SearchResults{Kind: domain.ResultsAlbums, Value: p}, nil
	case KindAuthor:
		page, err := decodePage(bytes)
		if err != nil {
			return nil, err
		}
		p, err := toPage(page, convertAuthorRow)
		if err != nil {
			return nil, err
		}
		return &SearchResults{Kind: domain.ResultsArtists, Value: p}, nil
	case KindSpecial:
		page, err := decodePage(bytes)
		if err != nil {
			return nil, err
		}
		p, err := toPage(page, convertSpecialRow)
		if err != nil {
			return nil, err
		}
		return &SearchResults{Kind: domain.ResultsPlaylists, Value: p}, nil
	case KindLyric:
		page, err := decodePage(bytes)
		if err != nil {
			return nil, err
		}
		p, err := toPage(page, convertLyricRow)
		if err != nil {
			return nil, err
		}
		return &SearchResults{Kind: domain.ResultsLyrics, Value: p}, nil
	case KindMv:
		page, err := decodePage(bytes)
		if err != nil {
			return nil, err
		}
		p, err := toPage(page, convertMvRow)
		if err != nil {
			return nil, err
		}
		return &SearchResults{Kind: domain.ResultsMvs, Value: p}, nil
	default:
		return nil, apierr.New(apierr.KindInput, "搜索关键词或分页参数无效")
	}
}

// ---------------- wire 行类型与转换 ----------------

// wireSinger 对齐 search.rs:73-79。
type wireSinger struct {
	ID   *uint64 `json:"id"`
	Name string  `json:"name"`
}

func artists(singers []wireSinger) []domain.ArtistRef {
	out := make([]domain.ArtistRef, 0, len(singers))
	for _, s := range singers {
		out = append(out, domain.ArtistRef{ID: s.ID, Name: s.Name})
	}
	return out
}

func milliseconds(seconds *uint64) *uint64 {
	if seconds == nil {
		return nil
	}
	value, ok := multiplyChecked(*seconds, 1000)
	if !ok {
		return nil
	}
	return &value
}

func multiplyChecked(value, factor uint64) (uint64, bool) {
	if value != 0 && value > ^uint64(0)/factor {
		return 0, false
	}
	return value * factor, true
}

// boolean 对齐 util/numeric.rs:6-12：0→false，1→true，其余→nil。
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

// wireQuality 对齐 search.rs:92-102（嵌套 HQ/SQ/Res 对象）。
type wireQuality struct {
	Hash        string  `json:"Hash"`
	FileSize    *uint64 `json:"FileSize"`
	BitRate     *uint64 `json:"BitRate"`
	Duration    *uint64 `json:"Duration"`
	ExtName     string  `json:"ExtName"`
	Privilege   *uint32 `json:"Privilege"`
	PayType     *uint32 `json:"PayType"`
	FailProcess *uint32 `json:"FailProcess"`
}

// wireFacts 对齐 search.rs:147-318：扁平字段 + trans_param + 嵌套对象。
type wireFacts struct {
	AlbumPrivilege *uint32 `json:"AlbumPrivilege"`
	PayType        *uint32 `json:"PayType"`
	OldCpy         *uint32 `json:"OldCpy"`
	FailProcess    *uint32 `json:"FailProcess"`
	IsOriginal     *uint32 `json:"IsOriginal"`

	HQFileHash    string  `json:"HQFileHash"`
	HQFileSize    *uint64 `json:"HQFileSize"`
	HQBitrate     *uint64 `json:"HQBitrate"`
	HQDuration    *uint64 `json:"HQDuration"`
	HQExtName     string  `json:"HQExtName"`
	HQPrivilege   *uint32 `json:"HQPrivilege"`
	HQPayType     *uint32 `json:"HQPayType"`
	HQFailProcess *uint32 `json:"HQFailProcess"`

	SQFileHash    string  `json:"SQFileHash"`
	SQFileSize    *uint64 `json:"SQFileSize"`
	SQBitrate     *uint64 `json:"SQBitrate"`
	SQDuration    *uint64 `json:"SQDuration"`
	SQExtName     string  `json:"SQExtName"`
	SQPrivilege   *uint32 `json:"SQPrivilege"`
	SQPayType     *uint32 `json:"SQPayType"`
	SQFailProcess *uint32 `json:"SQFailProcess"`

	ResFileHash string  `json:"ResFileHash"`
	ResFileSize *uint64 `json:"ResFileSize"`
	ResBitrate  *uint64 `json:"ResBitrate"`
	ResDuration *uint64 `json:"ResDuration"`

	TransParam any         `json:"trans_param"`
	HQ         wireQuality `json:"HQ"`
	SQ         wireQuality `json:"SQ"`
	Res        wireQuality `json:"Res"`
}

// 扁平音质字段 + 嵌套对象 → AudioResource（search.rs:104-142, 328-377）。
func pushQuality(resources *[]domain.AudioResource, quality, hash string, size, duration, bitrate *uint64,
	extension *string, privilege, payment, failure *uint32) {
	var hashPtr *string
	if hash != "" {
		hashPtr = &hash
	}
	if hashPtr == nil && size == nil && duration == nil && bitrate == nil && extension == nil {
		return
	}
	for _, r := range *resources {
		if r.Quality == quality && equalStringPtr(r.Hash, hashPtr) {
			return
		}
	}
	var bitRateBPS *uint64
	if bitrate != nil {
		if v, ok := multiplyChecked(*bitrate, 1000); ok {
			bitRateBPS = &v
		}
	}
	*resources = append(*resources, domain.AudioResource{
		Quality:     quality,
		Hash:        hashPtr,
		SizeBytes:   size,
		DurationMS:  milliseconds(duration),
		BitRateBPS:  bitRateBPS,
		Extension:   extension,
		Privilege:   privilege,
		PaymentType: payment,
		FailureCode: failure,
	})
}

func equalStringPtr(a, b *string) bool {
	if a == nil || b == nil {
		return a == b
	}
	return *a == *b
}

func nonEmpty(value string) *string {
	if value == "" {
		return nil
	}
	return &value
}

// intoMetadata 对齐 search.rs:323-386。
func (f wireFacts) intoMetadata() domain.CatalogSongFacts {
	rights, resources := convertTransParam(f.TransParam)
	pushQuality(&resources, "320", f.HQFileHash, f.HQFileSize, f.HQDuration, f.HQBitrate,
		nonEmpty(f.HQExtName), f.HQPrivilege, f.HQPayType, f.HQFailProcess)
	pushQuality(&resources, "flac", f.SQFileHash, f.SQFileSize, f.SQDuration, f.SQBitrate,
		nonEmpty(f.SQExtName), f.SQPrivilege, f.SQPayType, f.SQFailProcess)
	pushQuality(&resources, "high", f.ResFileHash, f.ResFileSize, f.ResDuration, f.ResBitrate,
		nil, nil, nil, nil)
	for _, entry := range []struct {
		quality string
		value   wireQuality
	}{
		{"320", f.HQ}, {"flac", f.SQ}, {"high", f.Res},
	} {
		pushQuality(&resources, entry.quality, entry.value.Hash, entry.value.FileSize,
			entry.value.Duration, entry.value.BitRate, nonEmpty(entry.value.ExtName),
			entry.value.Privilege, entry.value.PayType, entry.value.FailProcess)
	}
	return domain.CatalogSongFacts{
		PaymentType:      f.PayType,
		FailureCode:      f.FailProcess,
		OldCopyrightCode: f.OldCpy,
		OriginalityCode:  f.IsOriginal,
		Rights:           rights,
		Resources:        resources,
	}
}

// privilege 对齐 search.rs:320-322：AlbumPrivilege 优先，回退到行级 Privilege。
func (f wireFacts) privilege(fallback *uint32) *uint32 {
	if f.AlbumPrivilege != nil {
		return f.AlbumPrivilege
	}
	return fallback
}

// wireSong 对齐 search.rs:388-452（含 OriSongName/Suffix/Auxiliary/TagContent/TagDetails）。
type wireSong struct {
	AudioID       *uint64      `json:"Audioid"`
	ID            string       `json:"MixSongID"`
	Hash          string       `json:"FileHash"`
	Title         string       `json:"SongName"`
	Singers       []wireSinger `json:"Singers"`
	AlbumID       string       `json:"AlbumID"`
	AlbumTitle    string       `json:"AlbumName"`
	Duration      *uint64      `json:"Duration"`
	Image         string       `json:"Image"`
	Privilege     *uint32      `json:"Privilege"`
	OriginalTitle string       `json:"OriSongName"`
	Suffix        string       `json:"Suffix"`
	Auxiliary     string       `json:"Auxiliary"`
	TagContent    string       `json:"TagContent"`
	TagDetails    any          `json:"TagDetails"`
	wireFacts
}

func convertSongRow(row any) (domain.SearchSong, *apierr.ApiError) {
	var s wireSong
	if err := decodeFrom(row, &s); err != nil {
		return domain.SearchSong{}, apierr.Decode()
	}
	original := s.IsOriginal
	privilege := s.privilege(s.Privilege)
	metadata := s.intoMetadata()

	// 对齐 search.rs:567-618：canonical title 与展示 title 分开。
	canonicalTitle := parseSearchText(s.Title)
	presentationTitle := canonicalTitle
	if strings.TrimSpace(s.OriginalTitle) != "" {
		presentationTitle = parseSearchText(s.OriginalTitle)
	}
	suffix := parseSearchText(s.Suffix)
	if suffix.Text != "" && strings.HasSuffix(presentationTitle.Text, suffix.Text) {
		suffix = domain.Text{Highlights: []domain.Range{}}
	}
	artistTexts := make([]domain.Text, 0, len(s.Singers))
	artistRefs := make([]domain.ArtistRef, 0, len(s.Singers))
	for _, singer := range s.Singers {
		parsed := parseSearchText(singer.Name)
		artistTexts = append(artistTexts, parsed)
		artistRefs = append(artistRefs, domain.ArtistRef{ID: singer.ID, Name: parsed.Text})
	}
	album := parseSearchText(s.AlbumTitle)
	tagDetails := json.RawMessage("null")
	if s.TagDetails != nil {
		if b, err := json.Marshal(s.TagDetails); err == nil {
			tagDetails = b
		}
	}
	albumTitle := album.Text
	return domain.SearchSong{
		SearchPresentation: domain.SongPresentation{
			Title:      presentationTitle,
			Suffix:     suffix,
			Auxiliary:  parseSearchText(s.Auxiliary),
			Artists:    artistTexts,
			Album:      album,
			TagContent: s.TagContent,
			TagDetails: tagDetails,
		},
		AudioID: s.AudioID,
		SongSummary: domain.SongSummary{
			ID:         s.ID,
			Hash:       s.Hash,
			Title:      canonicalTitle.Text,
			Artists:    artistRefs,
			AlbumID:    s.AlbumID,
			AlbumTitle: &albumTitle,
			DurationMS: milliseconds(s.Duration),
			CoverURL:   domain.CoverURL(s.Image),
			Privilege:  privilege,
		},
		Metadata:     metadata,
		Original:     boolean(original),
		OriginalCode: original,
	}, nil
}

// wireAlbum 对齐 search.rs:426-440。
type wireAlbum struct {
	AlbumID     *uint64      `json:"albumid"`
	AlbumName   string       `json:"albumname"`
	Singers     []wireSinger `json:"singers"`
	Img         string       `json:"img"`
	SongCount   *uint32      `json:"songcount"`
	PublishTime string       `json:"publish_time"`
}

func convertAlbumRow(row any) (domain.AlbumSummary, *apierr.ApiError) {
	var a wireAlbum
	if err := decodeFrom(row, &a); err != nil {
		return domain.AlbumSummary{}, apierr.Decode()
	}
	return domain.AlbumSummary{
		ID:          a.AlbumID,
		Title:       a.AlbumName,
		Artists:     artists(a.Singers),
		CoverURL:    domain.CoverURL(a.Img),
		SongCount:   a.SongCount,
		PublishedAt: a.PublishTime,
	}, nil
}

// wireAuthor 对齐 search.rs:441-461。
type wireAuthor struct {
	ID     *uint64 `json:"AuthorId"`
	Name   string  `json:"AuthorName"`
	Avatar string  `json:"Avatar"`
	Albums *uint64 `json:"AlbumCount"`
	Songs  *uint64 `json:"AudioCount"`
	Fans   *uint64 `json:"FansNum"`
}

func convertAuthorRow(row any) (domain.ArtistSummary, *apierr.ApiError) {
	var a wireAuthor
	if err := decodeFrom(row, &a); err != nil {
		return domain.ArtistSummary{}, apierr.Decode()
	}
	return domain.ArtistSummary{
		ID:         a.ID,
		Name:       a.Name,
		AvatarURL:  a.Avatar,
		AlbumCount: a.Albums,
		SongCount:  a.Songs,
		Fans:       a.Fans,
	}, nil
}

// wireSpecial 对齐 search.rs:462-480。
type wireSpecial struct {
	SpecialID   *uint64 `json:"specialid"`
	SpecialName string  `json:"specialname"`
	GID         string  `json:"gid"`
	SUID        string  `json:"suid"`
	Nickname    string  `json:"nickname"`
	Img         string  `json:"img"`
	SongCount   *uint32 `json:"song_count"`
	PlayCount   string  `json:"play_count"`
}

func convertSpecialRow(row any) (domain.PlaylistSummary, *apierr.ApiError) {
	var s wireSpecial
	if err := decodeFrom(row, &s); err != nil {
		return domain.PlaylistSummary{}, apierr.Decode()
	}
	var playCount *uint64
	if n, err := strconv.ParseUint(strings.TrimSpace(s.PlayCount), 10, 64); err == nil {
		playCount = &n
	}
	return domain.PlaylistSummary{
		ID:          s.SpecialID,
		GlobalID:    s.GID,
		Title:       s.SpecialName,
		CreatorID:   s.SUID,
		CreatorName: s.Nickname,
		CoverURL:    s.Img,
		SongCount:   s.SongCount,
		PlayCount:   playCount,
	}, nil
}

// wireLyric 对齐 search.rs:481-516（MixSongID 数字或字符串都走 text 语义）。
type wireLyric struct {
	ID        string       `json:"MixSongID"`
	Hash      string       `json:"FileHash"`
	Title     string       `json:"SongName"`
	Singers   []wireSinger `json:"Singers"`
	AlbumID   string       `json:"AlbumID"`
	Duration  *uint64      `json:"TimeLength"`
	Image     string       `json:"Image"`
	Privilege *uint32      `json:"Privilege"`
	LyricID   *uint64      `json:"LyricID"`
	Excerpt   string       `json:"Lyric"`
	wireFacts
}

func convertLyricRow(row any) (domain.LyricHit, *apierr.ApiError) {
	var s wireLyric
	if err := decodeFrom(row, &s); err != nil {
		return domain.LyricHit{}, apierr.Decode()
	}
	privilege := s.privilege(s.Privilege)
	metadata := s.intoMetadata()
	return domain.LyricHit{
		Song: domain.SongSummary{
			ID:         s.ID,
			Hash:       s.Hash,
			Title:      s.Title,
			Artists:    artists(s.Singers),
			AlbumID:    s.AlbumID,
			AlbumTitle: nil,
			DurationMS: milliseconds(s.Duration),
			CoverURL:   domain.CoverURL(s.Image),
			Privilege:  privilege,
		},
		Metadata: metadata,
		LyricID:  s.LyricID,
		Excerpt:  s.Excerpt,
	}, nil
}

// wireMv 对齐 search.rs:517-537。
type wireMv struct {
	ID        *uint64      `json:"MvID"`
	Hash      string       `json:"MvHash"`
	Title     string       `json:"MvName"`
	Singers   []wireSinger `json:"Singers"`
	Duration  *uint64      `json:"Duration"`
	Thumbnail string       `json:"Pic"`
}

func convertMvRow(row any) (domain.MvSummary, *apierr.ApiError) {
	var m wireMv
	if err := decodeFrom(row, &m); err != nil {
		return domain.MvSummary{}, apierr.Decode()
	}
	// search.rs:682-687：Pic 是 provider MV 图片命名空间里的文件名。
	coverURL := ""
	if m.Thumbnail != "" {
		coverURL = "https://imge.kugou.com/mvhdpic/400/" + m.Thumbnail
	}
	return domain.MvSummary{
		ID:            m.ID,
		Hash:          m.Hash,
		Title:         m.Title,
		Artists:       artists(m.Singers),
		DurationMS:    milliseconds(m.Duration),
		ThumbnailFile: m.Thumbnail,
		CoverURL:      coverURL,
	}, nil
}
