// Package artist_info 实现歌手资料端点（上游 module/artist_info.rs）。
package artist_info

import (
	"context"
	"encoding/json"
	"strconv"
	"strings"
	"time"

	"probe/api"
	"probe/api/detail"
	"probe/apierr"
	"probe/apiutil"
)

func init() {
	api.Register(api.Entry{
		Op: api.OpArtistInfo, SnakeName: "artist_info",
		Upstream: "module/artist_info.rs", OriginHint: "gateway.kugou.com (web)",
		NewQuery: func() any { return &Query{} },
		Handler: func(ctx context.Context, c api.Client, id apiutil.Identity, q any) (any, error) {
			query, ok := q.(*Query)
			if !ok {
				return nil, apierr.New(apierr.KindInput, "artist_info 查询类型不匹配")
			}
			return Execute(ctx, c, id, *query)
		},
	})
}

type Query struct{ ArtistID uint64 }

type Section struct {
	Title   string `json:"title"`
	Content string `json:"content"`
}

type Listener struct {
	Label        json.RawMessage `json:"label"`
	Count        *uint64         `json:"count"`
	IdentityCode json.RawMessage `json:"identity_code"`
	OwnerCode    json.RawMessage `json:"owner_code"`
}

type ArtistInfo struct {
	Sections          []Section       `json:"sections"`
	ID                *uint64         `json:"id"`
	Name              json.RawMessage `json:"name"`
	AvatarURL         string          `json:"avatar_url"`
	Monthly           *uint64         `json:"monthly"`
	Yearly            *uint64         `json:"yearly"`
	Listeners         []Listener      `json:"listeners"`
	Songs             *uint64         `json:"songs"`
	Albums            *uint64         `json:"albums"`
	Videos            *uint64         `json:"videos"`
	IdentityCode      json.RawMessage `json:"identity_code"`
	Alias             json.RawMessage `json:"alias"`
	Biography         json.RawMessage `json:"biography"`
	Profile           json.RawMessage `json:"profile"`
	ProviderExtension json.RawMessage `json:"provider_extension"`
}

// Convert 对齐 artist_info.rs:11-49。
func Convert(raw []byte) (*ArtistInfo, error) {
	d, err := detail.Data(raw)
	if err != nil {
		return nil, err
	}
	m := detail.Obj(d)
	listeners := make([]Listener, 0)
	for _, x := range detail.Rows(m["month_listener_list"]) {
		xm := detail.Obj(x)
		listeners = append(listeners, Listener{
			Label: detail.Raw(xm["text"]), Count: detail.Number(xm["listener"]),
			IdentityCode: detail.Raw(xm["identity"]), OwnerCode: detail.Raw(xm["is_owner"]),
		})
	}
	sections := make([]Section, 0)
	for _, item := range detail.Rows(m["long_intro"]) {
		im := detail.Obj(item)
		content := strings.TrimSpace(detail.Text(im["content"]))
		if content == "" {
			continue
		}
		sections = append(sections, Section{Title: detail.Text(im["title"]), Content: content})
	}
	delete(m, "long_intro")
	out := &ArtistInfo{
		Sections: sections, ID: detail.Number(m["singerid"]), Name: detail.Raw(m["singername"]),
		AvatarURL: domainCover(detail.Text(m["imgurl"])),
		Monthly:   detail.Number(m["month_listener"]), Yearly: detail.Number(m["year_listener"]),
		Listeners: listeners, Songs: detail.Number(m["songcount"]), Albums: detail.Number(m["albumcount"]),
		Videos: detail.Number(m["mvcount"]), IdentityCode: detail.Raw(m["identity"]),
		Alias: detail.Raw(m["alias"]), Biography: detail.Raw(m["mix_intro"]), Profile: detail.Raw(m["profile"]),
		ProviderExtension: detail.Raw(m),
	}
	return out, nil
}

func domainCover(t string) string { return strings.ReplaceAll(t, "{size}", "240") }

// Execute 对齐 artist_info.rs:51-80：GET /mobiles/api/v3/singer/info（web 网关）。
func Execute(ctx context.Context, client detail.Client, id apiutil.Identity, q Query) (*ArtistInfo, error) {
	params := map[string]string{
		"singerid": strconv.FormatUint(q.ArtistID, 10), "version": "1",
		"clienttime":          strconv.FormatInt(time.Now().UnixMilli(), 10),
		"with_listener_index": "1", "with_long_intro": "1", "with_res_tag": "0",
	}
	raw, err := detail.Read(ctx, client, id, apiutil.OriginWebGateway, "/mobiles/api/v3/singer/info", params, nil)
	if err != nil {
		return nil, err
	}
	return Convert(raw)
}
