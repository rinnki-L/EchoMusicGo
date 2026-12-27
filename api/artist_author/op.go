// Package artist_author 实现歌手创作者资料（合作歌手）端点（上游 module/artist_author.rs）。
package artist_author

import (
	"context"
	"encoding/json"
	"strconv"
	"strings"

	"probe/api"
	"probe/api/detail"
	"probe/apierr"
	"probe/apiutil"
)

func init() {
	api.Register(api.Entry{
		Op: api.OpArtistAuthor, SnakeName: "artist_author",
		Upstream: "module/artist_author.rs", OriginHint: "gateway.kugou.com (web)",
		NewQuery: func() any { return &Query{} },
		Handler: func(ctx context.Context, c api.Client, id apiutil.Identity, q any) (any, error) {
			query, ok := q.(*Query)
			if !ok {
				return nil, apierr.New(apierr.KindInput, "artist_author 查询类型不匹配")
			}
			return Execute(ctx, c, id, *query)
		},
	})
}

type Query struct{ ArtistID uint64 }

type Collaborator struct {
	ID     *uint64         `json:"id"`
	Name   json.RawMessage `json:"name"`
	Avatar string          `json:"avatar_url"`
	Roles  json.RawMessage `json:"roles"`
	Songs  *uint64         `json:"songs"`
}

type Profile struct {
	ID                *uint64         `json:"id"`
	Birthday          json.RawMessage `json:"birthday"`
	Nickname          json.RawMessage `json:"nickname"`
	Summary           json.RawMessage `json:"summary"`
	Debut             json.RawMessage `json:"debut"`
	Constellation     json.RawMessage `json:"constellation"`
	CollaboratorCount *uint64         `json:"collaborator_count"`
	Collaborators     []Collaborator  `json:"collaborators"`
	ProviderExtension json.RawMessage `json:"provider_extension"`
}

type Profiles struct {
	Profiles []Profile `json:"profiles"`
}

// Convert 对齐 artist_author.rs:11-48。
func Convert(raw []byte) (*Profiles, error) {
	d, err := detail.Data(raw)
	if err != nil {
		return nil, err
	}
	profiles := make([]Profile, 0)
	for _, a := range detail.Rows(d) {
		am := detail.Obj(a)
		base := detail.Obj(am["base"])
		extra := detail.Obj(am["extra"])
		other := detail.Obj(am["other"])
		collabs := make([]Collaborator, 0)
		for _, p := range detail.Rows(am["author_cooperate"]) {
			pm := detail.Obj(p)
			pb := detail.Obj(pm["base"])
			po := detail.Obj(pm["other"])
			collabs = append(collabs, Collaborator{
				ID: detail.Number(pb["author_id"]), Name: detail.Raw(pb["author_name"]),
				Avatar: domainCover(detail.Text(pb["avatar"])), Roles: detail.Raw(po["identity_desc"]),
				Songs: detail.Number(po["cooperate_audio_total"]),
			})
		}
		profiles = append(profiles, Profile{
			ID: detail.Number(base["author_id"]), Birthday: detail.Raw(base["birthday"]),
			Nickname: detail.Raw(extra["othername"]), Summary: detail.Raw(extra["short_intro"]),
			Debut: detail.Raw(other["debut"]), Constellation: detail.Raw(other["constellation"]),
			CollaboratorCount: detail.Number(am["cooperate_author_total"]), Collaborators: collabs,
			ProviderExtension: detail.Raw(am),
		})
	}
	return &Profiles{Profiles: profiles}, nil
}

func domainCover(t string) string { return strings.ReplaceAll(t, "{size}", "240") }

// Execute 对齐 artist_author.rs:50-66：POST /kmrservicep2/v2/author（web 网关）。
func Execute(ctx context.Context, client detail.Client, id apiutil.Identity, q Query) (*Profiles, error) {
	body, _ := json.Marshal(map[string]any{
		"data":  []map[string]string{{"author_id": strconv.FormatUint(q.ArtistID, 10)}},
		"query": "authorPage",
	})
	raw, err := detail.Read(ctx, client, id, apiutil.OriginWebGateway, "/kmrservicep2/v2/author", nil, body)
	if err != nil {
		return nil, err
	}
	return Convert(raw)
}
