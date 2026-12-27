package artist_follow

import (
	"context"
	"encoding/json"
	"net/http"
	"strconv"
	"time"

	"probe/api"
	"probe/api/cloudlist"
	"probe/api/socialkit"
	"probe/apierr"
	"probe/apiutil"
)

func init() {
	api.Register(api.Entry{
		Op:         api.OpArtistFollow,
		SnakeName:  "artist_follow",
		Upstream:   "module/artist_follow.rs",
		OriginHint: "gateway.kugou.com /followservice/v3/follow_singer",
		NewQuery:   func() any { return &Query{} },
		Handler: func(ctx context.Context, c api.Client, id apiutil.Identity, q any) (any, error) {
			query, ok := q.(*Query)
			if !ok {
				return nil, apierr.New(apierr.KindInput, "artist_follow 查询类型不匹配")
			}
			return Execute(ctx, c, id, *query)
		},
	})
}

// Query 对齐 artist_follow.rs:41（singer id）。
type Query struct {
	ID uint64
}

// Client 是 RequestEndpoint 的最小接口。
type Client interface {
	RequestEndpoint(ctx context.Context, id apiutil.Identity, ep apiutil.Endpoint) ([]byte, error)
}

// body 字段顺序对齐 artist_follow.rs:62。
type requestBody struct {
	Plat     uint32 `json:"plat"`
	UserID   uint64 `json:"userid"`
	SingerID uint64 `json:"singerid"`
	Source   uint32 `json:"source"`
	P        string `json:"p"`
	Params   string `json:"params"`
}

// Execute 对齐 artist_follow.rs:42-73：cloudlist id 校验 → artist_follow_envelope → POST。
func Execute(ctx context.Context, client Client, id apiutil.Identity, q Query, now ...uint64) (*FollowState, error) {
	if apiErr := socialkit.RequireAccount(id); apiErr != nil {
		return nil, apiErr
	}
	if apiErr := cloudlist.ValidID(q.ID); apiErr != nil {
		return nil, apiErr
	}
	var timestamp uint64
	if len(now) > 0 {
		timestamp = now[0]
	} else {
		timestamp = uint64(time.Now().Unix())
	}
	portrait, params, err := apiutil.ArtistFollowEnvelope(map[string]any{
		"singerid": q.ID,
		"token":    id.Token,
	}, timestamp)
	if err != nil {
		return nil, err
	}
	body, err := json.Marshal(requestBody{
		Plat:     0,
		UserID:   id.UserID,
		SingerID: q.ID,
		Source:   7,
		P:        portrait,
		Params:   params,
	})
	if err != nil {
		return nil, apierr.Encoding()
	}
	raw, err := client.RequestEndpoint(ctx, id, apiutil.Endpoint{
		Origin: apiutil.OriginGateway,
		Path:   "/followservice/v3/follow_singer",
		Method: http.MethodPost,
		Params: map[string]string{"clienttime": strconv.FormatUint(timestamp, 10)},
		Body:   body,
	})
	if err != nil {
		return nil, err
	}
	state, apiErr := Convert(raw)
	if apiErr != nil {
		return nil, apiErr
	}
	return state, nil
}
