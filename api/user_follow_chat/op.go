package user_follow_chat

import (
	"context"
	"encoding/json"
	"net/http"
	"strings"
	"unicode/utf16"

	"probe/api"
	"probe/api/cloudlist"
	"probe/api/socialkit"
	"probe/apierr"
	"probe/apiutil"
)

func init() {
	api.Register(api.Entry{
		Op:         api.OpUserFollowChat,
		SnakeName:  "user_follow_chat",
		Upstream:   "module/user_follow_chat.rs",
		OriginHint: "gateway.kugou.com /v1/chat/send (x-router msg.mobile.kugou.com)",
		NewQuery:   func() any { return &Query{} },
		Handler: func(ctx context.Context, c api.Client, id apiutil.Identity, q any) (any, error) {
			query, ok := q.(*Query)
			if !ok {
				return nil, apierr.New(apierr.KindInput, "user_follow_chat 查询类型不匹配")
			}
			return Execute(ctx, c, id, *query)
		},
	})
}

// Query 对齐 user_follow_chat.rs:14-20（deny_unknown_fields）。
type Query struct {
	Target   uint64
	Tag      *string
	Text     string
	Nickname string
}

// Client 是 RequestEndpoint 的最小接口。
type Client interface {
	RequestEndpoint(ctx context.Context, id apiutil.Identity, ep apiutil.Endpoint) ([]byte, error)
}

type chatMessage struct {
	MsgType      uint32 `json:"msgtype"`
	Alert        string `json:"alert"`
	Nickname     string `json:"nickname"`
	Source       uint32 `json:"source"`
	FollowSource uint32 `json:"follow_source"`
	Nt           string `json:"nt"`
}

type sendBody struct {
	Message chatMessage `json:"message"`
	Tag     string      `json:"tag,omitempty"`
	TUID    uint64      `json:"tuid,omitempty"`
}

// Execute 对齐 user_follow_chat.rs:44-88：账号/目标校验 → 200 字限制 → POST /v1/chat/send。
// body 序列化后按上游做 "/" → "\/" 替换。
func Execute(ctx context.Context, client Client, id apiutil.Identity, q Query, now ...uint64) (*Data, error) {
	if apiErr := socialkit.RequireAccount(id); apiErr != nil {
		return nil, apiErr
	}
	if apiErr := cloudlist.ValidID(q.Target); apiErr != nil {
		return nil, apiErr
	}
	if strings.TrimSpace(q.Text) == "" || len(utf16.Encode([]rune(q.Text))) > 200 {
		return nil, apierr.New(apierr.KindInput, "私信最多200字")
	}
	sb := sendBody{Message: chatMessage{
		MsgType: 201, Alert: q.Text, Nickname: q.Nickname, Source: 0, FollowSource: 0, Nt: "",
	}}
	if q.Tag != nil && *q.Tag != "" {
		sb.Tag = *q.Tag
	} else {
		sb.TUID = q.Target
	}
	encoded, err := json.Marshal(sb)
	if err != nil {
		return nil, apierr.Encoding()
	}
	body := []byte(strings.ReplaceAll(string(encoded), "/", `\/`))
	raw, err := client.RequestEndpoint(ctx, id, apiutil.Endpoint{
		Origin: apiutil.OriginGateway,
		Path:   "/v1/chat/send",
		Router: "msg.mobile.kugou.com",
		Method: http.MethodPost,
		Params: map[string]string{},
		Body:   body,
		Headers: map[string]string{
			"KG-RC":        "1",
			"KG-THash":     "5d816a0",
			"KG-Rec":       "1",
			"KG-RF":        "B9EDA08A64250DEFFBCADDEE00F8F25F",
			"User-Agent":   "Android15-AndroidPhone-11440-201-0-ChatSend-wifi",
			"Content-Type": "text/plain; charset=UTF-8",
		},
	})
	if err != nil {
		return nil, err
	}
	data, apiErr := Convert(raw)
	if apiErr != nil {
		return nil, apiErr
	}
	return data, nil
}
