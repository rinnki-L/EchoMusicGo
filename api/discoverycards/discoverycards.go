// Package discoverycards 承载概念推荐卡端点共享的请求装配与解码（不注册 operation）。
//
// 逐项对齐上游 crates/echo-api/src/util/discovery_cards.rs：
//   - 11 张概念卡（3001-3107）的 module 映射与 build 请求配方；
//   - single：单卡直连（固定签名）；tag：3103 固定卡；recommend：多卡批处理代理；
//   - 卡 3107 → /concepts/v1/ai/recommend_song，复用 util/ai_free_listen 的
//     固定身份参数与精确 body 签名；
//   - 精准解码业务码、保留未建模 provider 事实。
//
// 只做纯装配/解码，不触碰时钟：clienttime 由调用方注入（便于固定向量测试）。
package discoverycards

import (
	"context"
	"encoding/json"
	"net/http"
	"sort"
	"strconv"
	"strings"

	"probe/api/ai_recommend_song"
	"probe/api/aifree"
	"probe/apierr"
	"probe/apiutil"
	"probe/domain"
	"probe/domain/jsonutil"
)

// cardDef 对齐 discovery_cards.rs:15-27 的 CARDS（顺序即默认推荐顺序）。
type cardDef struct {
	ID     uint32
	Module string
}

var cards = []cardDef{
	{3007, "y_song_module_7"},
	{3032, "y_song_module_32"},
	{3014, "y_song_module_14"},
	{3101, "y_hot"},
	{3001, "y_song_module_1"},
	{3006, "y_song_module_6"},
	{3102, "y_tag"},
	{3004, "y_song_module_4"},
	{3005, "y_song_module_5"},
	{3103, "y_style"},
	{3107, "y_aisong"},
}

// Module 对齐 discovery_cards.rs:54-56：卡 id → 上游 module 名。
func Module(id uint32) (string, bool) {
	for _, c := range cards {
		if c.ID == id {
			return c.Module, true
		}
	}
	return "", false
}

// ModuleID 是 Module 的反查：上游 module 名 → 卡 id（批处理代理回包用）。
func ModuleID(module string) (uint32, bool) {
	for _, c := range cards {
		if c.Module == module {
			return c.ID, true
		}
	}
	return 0, false
}

// Query 对齐 discovery_cards.rs:28-45。
type Query struct {
	CardID        uint32
	Cards         any // 上游 Option<Value>：数组 / 逗号字符串 / nil
	CardSize      *uint32
	Endpoint      string
	Full          bool
	Detail        bool
	Parse         bool
	SourceMixsong string
	TagID         string
	UInfo         string
	Page          *uint32
	PageSize      *uint32
	UFeature      []string
}

// SubRequest 对齐 discovery_cards.rs:46-53。
type SubRequest struct {
	Path    string
	Params  map[string]string
	Body    []byte
	Method  string
	Headers map[string]string
	Module  string
}

// URL 生成代理子请求的完整地址（https://gateway.kugou.com{path}?{sorted query}）。
// query 用 url.QueryEscape（空格 → '+'），与上游 form_urlencoded 一致。
func (s *SubRequest) URL() string {
	keys := make([]string, 0, len(s.Params))
	for k := range s.Params {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	parts := make([]string, 0, len(keys))
	for _, k := range keys {
		parts = append(parts, urlQueryEscape(k)+"="+urlQueryEscape(s.Params[k]))
	}
	return "https://gateway.kugou.com" + s.Path + "?" + strings.Join(parts, "&")
}

// Common 对齐 discovery_cards.rs:57-70 的 common 参数。
func Common(id apiutil.Identity, time uint64) map[string]string {
	return map[string]string{
		"area_code":  "1",
		"mid":        id.MID,
		"userid":     strconv.FormatUint(id.UserID, 10),
		"uuid":       "-",
		"platform":   "android",
		"token":      id.Token,
		"dfid":       id.DFID,
		"appid":      "3116",
		"clientver":  "11621",
		"clienttime": strconv.FormatUint(time, 10),
	}
}

// DiscoveryHeaders 是 discovery 请求固定头（对齐 discovery_cards.rs:152-158）。
func DiscoveryHeaders() map[string]string {
	return map[string]string{
		"User-Agent":   "Android16-1070-11621-130-0-DiscoveryCard-wifi",
		"Content-Type": "application/json; charset=utf-8",
	}
}

// Build 对齐 discovery_cards.rs:71-133：按卡 id 生成路径、参数、body 与签名。
// 3103 的 tag 预览（detail=false）走 tag_card；选中风格（detail=true）走单卡。
// 3107 复用 ai_free_listen 的固定身份参数与精确 body 签名。
func Build(id uint32, q Query, identity apiutil.Identity, time uint64) (*SubRequest, error) {
	module, ok := Module(id)
	if !ok {
		return nil, apierr.New(apierr.KindInput, "未知推荐卡片")
	}
	params := Common(identity, time)
	method := http.MethodPost
	var path string
	var body []byte

	switch {
	case id == 3103 && !q.Detail:
		params["ver"] = "v2"
		params["module_id"] = "1"
		path = "/youth/v1/song/tag_card_recommend"
		body = marshalBody(map[string]any{
			"source_mixsong": q.SourceMixsong, "tagid": q.TagID, "u_info": q.UInfo,
		})
	case id == 3107:
		path = "/concepts/v1/ai/recommend_song"
		page := uint32(1)
		if q.Page != nil {
			page = *q.Page
		}
		pageSize := uint32(30)
		if q.PageSize != nil {
			pageSize = *q.PageSize
		}
		body = aifree.Body(identity, page, pageSize, 2)
	default:
		params["ver"] = "v2"
		params["module_id"] = "1"
		params["card_id"] = strconv.FormatUint(uint64(id), 10)
		size := uint32(30)
		if id == 3004 || id == 3006 {
			size = 10
		}
		if q.PageSize != nil {
			size = *q.PageSize
		}
		params["pagesize"] = strconv.FormatUint(uint64(size), 10)
		path = "/youth/v1/song/single_card_recommend"
		body = marshalBody(map[string]any{
			"source_mixsong": q.SourceMixsong, "tagid": q.TagID, "u_info": q.UInfo,
		})
	}

	if id == 3107 {
		params = aifree.Params(identity, body, int64(time))
	} else {
		params["signature"] = apiutil.SignatureAndroid(params, body)
	}
	return &SubRequest{Path: path, Params: params, Body: body, Method: method, Headers: map[string]string{}, Module: module}, nil
}

// Card 对齐 discovery_cards.rs:174-184。
type Card struct {
	ID                uint32                 `json:"id"`
	Title             string                 `json:"title"`
	Description       string                 `json:"description"`
	Songs             []domain.DiscoverySong `json:"songs"`
	Items             []any                  `json:"items"`
	Groups            []CardGroup            `json:"groups"`
	Count             *uint64                `json:"count"`
	ProviderExtension any                    `json:"provider_extension"`
}

// CardGroup 对齐 discovery_cards.rs:240-258 的 group 结构。
type CardGroup struct {
	ID                any            `json:"id"`
	Title             string         `json:"title"`
	Description       string         `json:"description"`
	CoverURL          string         `json:"cover_url"`
	Color             string         `json:"color"`
	StartIndex        int            `json:"start_index"`
	SongCount         int            `json:"song_count"`
	Preview           []GroupPreview `json:"preview"`
	ProviderExtension any            `json:"provider_extension"`
}

// GroupPreview 对齐 group.preview 元素：歌曲前 3 首的摘要。
type GroupPreview struct {
	ID     string `json:"id"`
	Title  string `json:"title"`
	Artist string `json:"artist"`
}

type groupSpec struct {
	raw   map[string]any
	start int
	count int
}

// Convert 对齐 discovery_cards.rs:187-280：解码响应 data 并组装成 Card。
func Convert(id uint32, raw []byte) (*Card, error) {
	d, err := data(raw)
	if err != nil {
		return nil, err
	}
	dm := aifree.Obj(d)
	info := aifree.Obj(dm["card_info"])
	title := aifree.Text(info["card_title"])
	description := cardDescription(id, dm, info)

	rows := append([]any(nil), aifree.Arr(dm["song_list"])...)
	var specs []groupSpec
	if id == 3103 {
		for _, tag := range aifree.Arr(dm["tag_list"]) {
			tm := aifree.Obj(tag)
			if list, ok := tm["song_list"].([]any); ok {
				specs = append(specs, groupSpec{raw: tm, start: len(rows), count: len(list)})
				rows = append(rows, list...)
			}
		}
	}
	if id == 3107 {
		rows = append([]any(nil), aifree.Arr(dm["list"])...)
	}

	songs := make([]domain.DiscoverySong, 0, len(rows))
	for _, r := range rows {
		song, err := ai_recommend_song.ConvertSongValue(r)
		if err != nil {
			return nil, err
		}
		songs = append(songs, *song)
	}

	if id == 3102 {
		if _, ok := info["label_name"].(string); ok {
			specs = append(specs, groupSpec{raw: info, start: 0, count: len(songs)})
		}
	}

	groups := make([]CardGroup, 0, len(specs))
	for _, spec := range specs {
		groups = append(groups, buildGroup(spec, songs))
	}

	count := aifree.U64(dm["song_count"])

	ext := cloneMap(dm)
	delete(ext, "song_list")
	if id == 3107 {
		delete(ext, "list")
	}
	if id == 3103 {
		delete(ext, "tag_list")
	}

	return &Card{
		ID: id, Title: title, Description: description,
		Songs: songs, Items: []any{}, Groups: groups, Count: count,
		ProviderExtension: ext,
	}, nil
}

func buildGroup(spec groupSpec, songs []domain.DiscoverySong) CardGroup {
	preview := make([]GroupPreview, 0, 3)
	end := spec.start + spec.count
	if end > len(songs) {
		end = len(songs)
	}
	for i := spec.start; i < end && len(preview) < 3; i++ {
		s := songs[i]
		names := make([]string, 0, len(s.Artists))
		for _, a := range s.Artists {
			names = append(names, a.Name)
		}
		preview = append(preview, GroupPreview{ID: s.ID, Title: s.Title, Artist: strings.Join(names, " / ")})
	}
	ext := cloneMap(spec.raw)
	delete(ext, "song_list")
	cover := aifree.Text(spec.raw["top_cover_pic"])
	if cover == "" {
		cover = aifree.Text(spec.raw["cover_pic"])
	}
	cover = strings.ReplaceAll(cover, "{size}", "240")
	return CardGroup{
		ID: spec.raw["label_id"], Title: aifree.Text(spec.raw["label_name"]),
		Description: aifree.Text(spec.raw["label_desc"]), CoverURL: cover,
		Color: aifree.Text(spec.raw["label_color"]), StartIndex: spec.start,
		SongCount: spec.count, Preview: preview, ProviderExtension: ext,
	}
}

func cardDescription(id uint32, dm, info map[string]any) string {
	for _, key := range []string{"song_name", "label_desc"} {
		if s, ok := jsonutil.Text(info[key]); ok && strings.TrimSpace(s) != "" {
			return s
		}
	}
	switch id {
	case 3101:
		parts := make([]string, 0, 2)
		for _, key := range []string{"start_day", "end_day"} {
			if s, ok := jsonutil.Text(info[key]); ok && strings.TrimSpace(s) != "" {
				parts = append(parts, s)
			}
		}
		return strings.Join(parts, " — ")
	case 3103:
		parts := make([]string, 0, 3)
		for i, tag := range aifree.Arr(dm["tag_list"]) {
			if i >= 3 {
				break
			}
			if s, ok := jsonutil.Text(aifree.Obj(tag)["label_name"]); ok && strings.TrimSpace(s) != "" {
				parts = append(parts, s)
			}
		}
		return strings.Join(parts, " · ")
	}
	return ""
}

// Single 对齐 discovery_cards.rs:281-311：单卡直连。fixed 非空时强制该卡且
// detail=false（tag 路由固定 3103）。
func Single(ctx context.Context, client DiscoveryClient, identity apiutil.Identity, q Query, fixed *uint32) (*Card, error) {
	if fixed != nil {
		q.Detail = false
	}
	id := q.CardID
	if fixed != nil {
		id = *fixed
	}
	sub, err := Build(id, q, identity, nowUnix())
	if err != nil {
		return nil, err
	}
	raw, err := client.RequestDiscovery(ctx, identity, apiutil.Endpoint{
		Origin: apiutil.OriginGateway, Path: sub.Path, Method: sub.Method,
		Params: sub.Params, Body: sub.Body, Headers: DiscoveryHeaders(),
	})
	if err != nil {
		return nil, err
	}
	return Convert(id, raw)
}

// RecommendResult 对齐 discovery_cards.rs:412-418：批处理代理的最终对象。
// 上游把 responses/batch_count/remaining 直接写回最后一个 data 对象顶层，
// 其余未建模字段也保留在顶层；这里用 Extra 承接并用 MarshalJSON 扁平输出，
// 避免多套一层 provider_extension。
type RecommendResult struct {
	Responses  []any
	BatchCount int
	Remaining  []uint32
	Extra      map[string]any
}

// MarshalJSON 输出上游形状：Extra 的所有键在顶层，随后覆盖
// responses/batch_count/remaining；空数组输出 [] 而非 null。
func (r RecommendResult) MarshalJSON() ([]byte, error) {
	out := make(map[string]any, len(r.Extra)+3)
	for k, v := range r.Extra {
		out[k] = v
	}
	responses := r.Responses
	if responses == nil {
		responses = []any{}
	}
	remaining := r.Remaining
	if remaining == nil {
		remaining = []uint32{}
	}
	out["responses"] = responses
	out["batch_count"] = r.BatchCount
	out["remaining"] = remaining
	return json.Marshal(out)
}

// DiscoveryClient 只需 RequestDiscovery。
type DiscoveryClient interface {
	RequestDiscovery(ctx context.Context, id apiutil.Identity, ep apiutil.Endpoint) ([]byte, error)
}

// Recommend 对齐 discovery_cards.rs:312-419：首页概念卡多卡批处理代理。
// 第一轮走 youth_recommend（一次带全部卡），后续 full 模式走 listen 分批补卡。
func Recommend(ctx context.Context, client DiscoveryClient, identity apiutil.Identity, q Query) (*RecommendResult, error) {
	ids := recommendIDs(q)
	if len(ids) == 0 {
		return nil, apierr.New(apierr.KindInput, "推荐卡片不能为空")
	}
	size := 3
	if q.CardSize != nil {
		size = int(*q.CardSize)
	}
	if size == 0 {
		size = 3
	} else if size > 3 {
		size = 3
	}
	remaining := append([]uint32(nil), ids...)
	seenModule := make(map[string]bool)
	var responses []any
	rounds := 0
	var last any = map[string]any{}

	for len(remaining) > 0 && rounds < len(ids)+3 {
		endpoint := "listen"
		if rounds == 0 && q.Endpoint != "listen" {
			endpoint = "youth_recommend"
		}
		var batch []uint32
		if rounds == 0 && endpoint == "youth_recommend" {
			batch = append([]uint32(nil), ids...)
		} else {
			batch = append([]uint32(nil), remaining[:min(size, len(remaining))]...)
		}
		time := nowUnix()
		children := make([]any, 0, len(batch))
		for _, cid := range batch {
			sub, err := Build(cid, q, identity, time)
			if err != nil {
				return nil, err
			}
			children = append(children, map[string]any{
				"url": sub.URL(), "body": string(sub.Body), "method": sub.Method,
				"headers": "", "module": sub.Module,
			})
		}
		bodyObj := map[string]any{"requests": children}
		if endpoint == "youth_recommend" && len(q.UFeature) > 0 {
			bodyObj["ufeature"] = q.UFeature
		}
		body, err := json.Marshal(bodyObj)
		if err != nil {
			return nil, apierr.Encoding()
		}
		params := Common(identity, time)
		delete(params, "area_code")
		delete(params, "platform")
		if endpoint == "youth_recommend" {
			params["card_size"] = strconv.Itoa(size)
			ranks := make([]string, 0, len(batch))
			for _, c := range batch {
				ranks = append(ranks, strconv.FormatUint(uint64(c), 10))
			}
			params["card_rank"] = strings.Join(ranks, ",")
		}
		params["signature"] = apiutil.SignatureAndroid(params, body)
		raw, err := client.RequestDiscovery(ctx, identity, apiutil.Endpoint{
			Origin: apiutil.OriginGateway, Path: "/card/v1/pxy/" + endpoint, Method: http.MethodPost,
			Params: params, Body: body, Headers: DiscoveryHeaders(),
		})
		if err != nil {
			return nil, err
		}
		d, err := data(raw)
		if err != nil {
			return nil, err
		}
		last = d
		rounds++
		before := len(remaining)
		dmap := aifree.Obj(d)
		for _, item := range aifree.Arr(dmap["responses"]) {
			im := aifree.Obj(item)
			name := aifree.Text(im["module"])
			if !seenModule[name] {
				seenModule[name] = true
				child := cloneMap(im)
				if q.Parse {
					if s, ok := im["body"].(string); ok {
						if parsed, perr := jsonutil.Parse([]byte(s)); perr == nil {
							child["body"] = parsed
						}
					}
				}
				responses = append(responses, child)
			}
			kept := remaining[:0:0]
			for _, rid := range remaining {
				if mod, ok := Module(rid); !ok || mod != name {
					kept = append(kept, rid)
				}
			}
			remaining = kept
		}
		if !q.Full || len(remaining) == before {
			break
		}
	}

	provider := cloneMap(aifree.Obj(last))
	delete(provider, "responses")
	delete(provider, "batch_count")
	delete(provider, "remaining")
	return &RecommendResult{
		Responses:  responses,
		BatchCount: rounds,
		Remaining:  remaining,
		Extra:      provider,
	}, nil
}

// recommendIDs 对齐 discovery_cards.rs:317-331：从 q.cards 或默认全表选择卡 id，
// 去重、剔除未知卡。默认全表时若 source_mixsong 为空则排除 3007。
func recommendIDs(q Query) []uint32 {
	var ids []uint32
	switch cardsVal := q.Cards.(type) {
	case nil:
		for _, c := range cards {
			if c.ID != 3007 || q.SourceMixsong != "" {
				ids = append(ids, c.ID)
			}
		}
	case string:
		for _, part := range strings.Split(cardsVal, ",") {
			if n, err := strconv.ParseUint(strings.TrimSpace(part), 10, 32); err == nil {
				ids = append(ids, uint32(n))
			}
		}
	case []uint32:
		ids = append(ids, cardsVal...)
	case []any:
		for _, v := range cardsVal {
			if u, ok := jsonutil.Unsigned(v); ok && u <= 0xffffffff {
				ids = append(ids, uint32(u))
			}
		}
	}
	known := make([]uint32, 0, len(ids))
	for _, n := range ids {
		if _, ok := Module(n); ok {
			known = append(known, n)
		}
	}
	seen := make(map[uint32]bool, len(known))
	uniq := make([]uint32, 0, len(known))
	for _, n := range known {
		if !seen[n] {
			seen[n] = true
			uniq = append(uniq, n)
		}
	}
	return uniq
}

// data 对齐 discovery_cards.rs:163-173：解码 + 精确业务码校验，返回 data。
func data(raw []byte) (any, error) {
	v, err := jsonutil.Parse(raw)
	if err != nil {
		return nil, apierr.Decode()
	}
	m := aifree.Obj(v)
	status, _ := jsonutil.Unsigned(m["status"])
	var code int64
	if c, ok := jsonutil.Signed(m["error_code"]); ok {
		code = c
	} else if c, ok := jsonutil.Signed(m["errcode"]); ok {
		code = c
	}
	if failure := apierr.Success(uint32(status), code); failure != nil {
		return nil, failure
	}
	return m["data"], nil
}

func marshalBody(v map[string]any) []byte {
	b, _ := json.Marshal(v)
	return b
}

func cloneMap(m map[string]any) map[string]any {
	out := make(map[string]any, len(m))
	for k, v := range m {
		out[k] = v
	}
	return out
}

func urlQueryEscape(s string) string {
	// 与 url.QueryEscape 同义；单独封装便于固定向量测试。
	return queryEscape(s)
}
