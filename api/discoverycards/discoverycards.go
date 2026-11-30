// Package discoverycards 实现概念发现代理管线（上游 util/discovery_cards.rs）。
//
// 对齐上游的三件事：固定卡片表（:15-27）、子请求签名配方（:57-124）、
// 代理推荐/单卡管线（:272-410）。三个端点（recommend/single/tag）只做薄封装，
// 本包不注册 operation、不访问网络之外的全局状态（时钟仅取 unix 秒）。
package discoverycards

import (
	"context"
	"encoding/json"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"time"

	"probe/apierr"
	"probe/apiutil"
	"probe/domain/jsonutil"
)

const (
	gatewayURL      = "https://gateway.kugou.com"
	discoveryUA     = "Android16-1070-11621-130-0-DiscoveryCard-wifi"
	discoveryType   = "application/json; charset=utf-8"
	fixedClientver  = "11621"
	fixedAppID      = "3116"
	tagCardID       = 3103
	aiRecommendCard = 3107
)

// cards 对齐 discovery_cards.rs:15-27（顺序即默认推荐顺序）。
var cards = []struct {
	id     uint32
	module string
}{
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

// Module 对齐 discovery_cards.rs:54-56。
func Module(id uint32) (string, bool) {
	for _, card := range cards {
		if card.id == id {
			return card.module, true
		}
	}
	return "", false
}

// Query 对齐 discovery_cards.rs:28-45。Cards 对应 Option<Value>：
// 可传 nil、[]uint32、[]any（数字）或 "3001,3002" 字符串；其他形态按默认表。
type Query struct {
	CardID        uint32
	Cards         any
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

// Client 只声明本管线用到的传输模式（apiutil.Client 天然满足）。
type Client interface {
	RequestDiscovery(ctx context.Context, id apiutil.Identity, ep apiutil.Endpoint) ([]byte, error)
}

// apiutil.Client 必须满足本管线用到的传输模式。
var _ Client = (*apiutil.Client)(nil)

// common 对齐 discovery_cards.rs:57-70：固定概念协议身份集合。
func common(identity apiutil.Identity, unix uint64) map[string]string {
	return map[string]string{
		"area_code":  "1",
		"mid":        identity.MID,
		"userid":     strconv.FormatUint(identity.UserID, 10),
		"uuid":       "-",
		"platform":   "android",
		"token":      identity.Token,
		"dfid":       identity.DFID,
		"appid":      fixedAppID,
		"clientver":  fixedClientver,
		"clienttime": strconv.FormatUint(unix, 10),
	}
}

// subCardBody 对齐 discovery_cards.rs:82/101 的 tag/single 子请求体。
// 字段顺序即序列化顺序，body 原文进入签名。
type subCardBody struct {
	SourceMixsong string `json:"source_mixsong"`
	TagID         string `json:"tagid"`
	UInfo         string `json:"u_info"`
}

// aiBody 对齐 discovery_cards.rs:87 的数字分页体。
type aiBody struct {
	Page     uint32 `json:"page"`
	PageSize uint32 `json:"pagesize"`
	Source   uint32 `json:"source"`
}

// Build 对齐 discovery_cards.rs:71-124：签名覆盖 params（不含 signature）与
// 精确 body 字节；子请求 URL 的 query 由 params 排序生成。
func Build(id uint32, q Query, identity apiutil.Identity, unix uint64) (*SubRequest, error) {
	module, ok := Module(id)
	if !ok {
		return nil, apierr.New(apierr.KindInput, "未知推荐卡片")
	}
	params := common(identity, unix)
	var path string
	var body []byte
	var err error

	switch {
	case id == tagCardID && !q.Detail:
		params["ver"] = "v2"
		params["module_id"] = "1"
		path = "/youth/v1/song/tag_card_recommend"
		body, err = marshalBody(subCardBody{SourceMixsong: q.SourceMixsong, TagID: q.TagID, UInfo: q.UInfo})
	case id == aiRecommendCard:
		page := uint32(1)
		if q.Page != nil {
			page = *q.Page
		}
		size := uint32(6)
		if q.PageSize != nil {
			size = *q.PageSize
		}
		path = "/concepts/v1/ai/recommend_song"
		body, err = marshalBody(aiBody{Page: page, PageSize: size, Source: 1})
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
		body, err = marshalBody(subCardBody{SourceMixsong: q.SourceMixsong, TagID: q.TagID, UInfo: q.UInfo})
	}
	if err != nil {
		return nil, err
	}
	params["signature"] = apiutil.SignatureAndroid(params, body)
	return &SubRequest{
		URL:     gatewayURL + path + "?" + encodeQuery(params),
		Body:    string(body),
		Method:  http.MethodPost,
		Headers: "",
		Module:  module,
		path:    path,
		params:  params,
	}, nil
}

func marshalBody(value any) ([]byte, error) {
	encoded, err := json.Marshal(value)
	if err != nil {
		return nil, apierr.Encoding()
	}
	return encoded, nil
}

// encodeQuery 以排序后的 key 生成 query 串（与上游 url.query_pairs_mut 的
// BTreeMap 顺序一致）。
func encodeQuery(params map[string]string) string {
	values := url.Values{}
	for key, value := range params {
		values.Set(key, value)
	}
	return values.Encode()
}

// Send 对齐 discovery_cards.rs:125-153：request_discovery（cloud + clear_defaults）
// 不注入任何传输默认值，只发端点自带 params/body/headers。
func Send(ctx context.Context, client Client, identity apiutil.Identity, path string, params map[string]string, body []byte, method string) ([]byte, error) {
	ep := apiutil.Endpoint{
		Origin: apiutil.OriginGateway,
		Path:   path,
		Method: method,
		Params: params,
		Body:   body,
		Headers: map[string]string{
			"User-Agent":   discoveryUA,
			"Content-Type": discoveryType,
		},
	}
	return client.RequestDiscovery(ctx, identity, ep)
}

// FetchSingle 对齐 discovery_cards.rs:272-302：single/tag 共用一条直连请求。
// fixed 非 nil 时固定 card_id 并强制 detail=false（tag 入口）。
func FetchSingle(ctx context.Context, client Client, identity apiutil.Identity, q Query, fixed *uint32) ([]byte, error) {
	if fixed != nil {
		q.Detail = false
	}
	id := q.CardID
	if fixed != nil {
		id = *fixed
	}
	sub, err := Build(id, q, identity, uint64(time.Now().Unix()))
	if err != nil {
		return nil, err
	}
	return Send(ctx, client, identity, sub.path, sub.params, []byte(sub.Body), sub.Method)
}

// Recommend 对齐 discovery_cards.rs:303-410：首轮 youth_recommend，full 时按
// card_size 分批补 listen；保留每个原始子响应与业务错误。
func Recommend(ctx context.Context, client Client, identity apiutil.Identity, q Query) ([]byte, error) {
	ids := cardIDs(q)
	if len(ids) == 0 {
		return nil, apierr.New(apierr.KindInput, "推荐卡片不能为空")
	}
	size := uint32(3)
	if q.CardSize != nil {
		size = *q.CardSize
		if size == 0 {
			size = 3
		}
		if size > 3 {
			size = 3
		}
	}

	remaining := append([]uint32(nil), ids...)
	seen := map[string]bool{}
	responses := make([]any, 0)
	rounds := 0
	var last any
	for len(remaining) > 0 && rounds < len(ids)+3 {
		endpoint := "listen"
		if rounds == 0 && q.Endpoint != "listen" {
			endpoint = "youth_recommend"
		}
		var batch []uint32
		if rounds == 0 && endpoint == "youth_recommend" {
			batch = append([]uint32(nil), ids...)
		} else {
			n := int(size)
			if n > len(remaining) {
				n = len(remaining)
			}
			batch = append([]uint32(nil), remaining[:n]...)
		}

		unix := uint64(time.Now().Unix())
		children := make([]SubRequest, 0, len(batch))
		for _, id := range batch {
			child, err := Build(id, q, identity, unix)
			if err != nil {
				return nil, err
			}
			children = append(children, *child)
		}
		payload := map[string]any{"requests": children}
		if endpoint == "youth_recommend" && len(q.UFeature) > 0 {
			payload["ufeature"] = q.UFeature
		}
		body, err := json.Marshal(payload)
		if err != nil {
			return nil, apierr.Encoding()
		}

		params := common(identity, unix)
		delete(params, "area_code")
		delete(params, "platform")
		if endpoint == "youth_recommend" {
			params["card_size"] = strconv.FormatUint(uint64(size), 10)
			ranks := make([]string, 0, len(batch))
			for _, id := range batch {
				ranks = append(ranks, strconv.FormatUint(uint64(id), 10))
			}
			params["card_rank"] = strings.Join(ranks, ",")
		}
		params["signature"] = apiutil.SignatureAndroid(params, body)

		raw, err := Send(ctx, client, identity, "/card/v1/pxy/"+endpoint, params, body, http.MethodPost)
		if err != nil {
			return nil, err
		}
		last, err = Data(raw)
		if err != nil {
			return nil, err
		}
		rounds++
		before := len(remaining)
		if list, ok := asArray(get(last, "responses")); ok {
			for _, item := range list {
				name, _ := asString(get(item, "module"))
				if !seen[name] {
					seen[name] = true
					child := cloneObject(item)
					if q.Parse {
						if text, ok := asString(get(item, "body")); ok {
							if parsed, parseErr := jsonutil.Parse([]byte(text)); parseErr == nil {
								setKey(child, "body", parsed)
							}
						}
					}
					responses = append(responses, child)
				}
				remaining = retainWithoutModule(remaining, name)
			}
		}
		if !q.Full || len(remaining) == before {
			break
		}
	}

	output, ok := last.(map[string]any)
	if !ok {
		output = map[string]any{}
	}
	output["responses"] = responses
	output["batch_count"] = rounds
	output["remaining"] = remaining
	return json.Marshal(output)
}

// cardIDs 对齐 discovery_cards.rs:308-322：显式列表优先，字符串按逗号拆分，
// 其余用默认卡片表（source_mixsong 为空时不推荐 3007），最后剔除未知/重复。
func cardIDs(q Query) []uint32 {
	var ids []uint32
	defaultIDs := func() {
		for _, card := range cards {
			if card.id != 3007 || q.SourceMixsong != "" {
				ids = append(ids, card.id)
			}
		}
	}
	switch value := q.Cards.(type) {
	case []uint32:
		ids = append(ids, value...)
	case []any:
		for _, item := range value {
			if number, ok := asU64(item); ok && number <= 0xFFFF_FFFF {
				ids = append(ids, uint32(number))
			}
		}
	case string:
		for _, part := range strings.Split(value, ",") {
			if number, err := strconv.ParseUint(strings.TrimSpace(part), 10, 32); err == nil {
				ids = append(ids, uint32(number))
			}
		}
	default:
		defaultIDs()
	}
	seen := map[uint32]bool{}
	out := ids[:0]
	for _, id := range ids {
		if _, ok := Module(id); !ok || seen[id] {
			continue
		}
		seen[id] = true
		out = append(out, id)
	}
	if out == nil {
		out = []uint32{}
	}
	return out
}

func retainWithoutModule(ids []uint32, module string) []uint32 {
	out := ids[:0]
	for _, id := range ids {
		if known, ok := Module(id); ok && known == module {
			continue
		}
		out = append(out, id)
	}
	return out
}
