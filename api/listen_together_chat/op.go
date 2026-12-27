// Package listen_together_chat 对齐上游 crates/echo-api/src/module/listen_together_chat.rs：
// 房间聊天与历史。与音乐目录独立解码：空房间返回 list:{}、非空返回 list:[...]，
// 未知形状/条目单独保留在 unmapped_items 而不是伪造展示消息或拒绝整页。
package listen_together_chat

import (
	"context"
	"encoding/json"
	"strings"
	"unicode/utf8"

	"probe/api"
	"probe/api/listentogetherkit"
	"probe/apierr"
	"probe/apiutil"
	"probe/domain"
	"probe/domain/jsonutil"
)

func init() {
	api.Register(api.Entry{
		Op:         api.OpListenTogetherChat,
		SnakeName:  "listen_together_chat",
		Upstream:   "module/listen_together_chat.rs",
		OriginHint: "gateway.kugou.com /rmservice/v1/group/chat|msg_history",
		NewQuery:   func() any { return &Query{} },
		Handler: func(ctx context.Context, c api.Client, id apiutil.Identity, q any) (any, error) {
			client, ok := c.(listentogetherkit.Client)
			if !ok {
				return nil, apierr.New(apierr.KindInternal, "listen_together_chat 缺少传输能力")
			}
			query, ok := q.(*Query)
			if !ok {
				return nil, apierr.New(apierr.KindInput, "listen_together_chat 查询类型不匹配")
			}
			dto, apiErr := Execute(ctx, client, id, *query)
			if apiErr != nil {
				return nil, apiErr
			}
			return dto, nil
		},
	})
}

// Action 对齐 listen_together_chat.rs:11-21。
type Action string

const (
	ActionSend    Action = "send"
	ActionHistory Action = "history"
)

// Query 对齐 listen_together_chat.rs:11-21 的联合枚举。
type Query struct {
	Action    Action
	RoomID    string
	Text      string
	Nickname  string
	AvatarURL string
	MaxID     string
}

// Execute 对齐 listen_together_chat.rs:117-179。
func Execute(ctx context.Context, client listentogetherkit.Client, id apiutil.Identity, q Query) (any, *apierr.ApiError) {
	auth, apiErr := listentogetherkit.Auth(id)
	if apiErr != nil {
		return nil, apiErr
	}
	auth["biz"] = "1009"
	var path string
	history := false
	switch q.Action {
	case ActionSend:
		if strings.TrimSpace(q.Text) == "" || utf8.RuneCountInString(q.Text) > 200 {
			return nil, apierr.New(apierr.KindInput, "消息需为1至200个字符")
		}
		auth["groupid"] = q.RoomID
		auth["message"] = map[string]any{
			"msgtype":  801,
			"nickname": q.Nickname,
			"img":      q.AvatarURL,
			"alert":    strings.TrimSpace(q.Text),
		}
		path = "/rmservice/v1/group/chat"
	case ActionHistory:
		auth["groupid"] = q.RoomID
		auth["maxid"] = q.MaxID
		auth["pagesize"] = "50"
		path = "/rmservice/v1/group/msg_history"
		history = true
	default:
		return nil, apierr.New(apierr.KindInput, "listen_together_chat 未知操作")
	}
	raw, apiErr := listentogetherkit.Request(ctx, client, id, path, listentogetherkit.MethodPost, nil, auth)
	if apiErr != nil {
		return nil, apiErr
	}
	data, apiErr := listentogetherkit.Data(raw)
	if apiErr != nil {
		return nil, apiErr
	}
	if history {
		return convert(data)
	}
	return &domain.ListenTogetherCommandResult{MessageID: messageID(data)}, nil
}

// Convert 导出给测试：从完整响应字节解析聊天历史页。
func Convert(raw []byte) (*domain.ListenTogetherChatPage, *apierr.ApiError) {
	data, apiErr := listentogetherkit.Data(raw)
	if apiErr != nil {
		return nil, apiErr
	}
	return convert(data)
}

func messageID(data any) string {
	obj, ok := data.(map[string]any)
	if !ok {
		return ""
	}
	v, ok := obj["msgid"]
	if !ok || v == nil {
		return ""
	}
	if s, ok := v.(string); ok {
		return s
	}
	if encoded, err := json.Marshal(v); err == nil {
		return string(encoded)
	}
	return ""
}

var messageConsumedKeys = []string{"msgid", "uid", "addtime", "is_online", "type", "message"}

func convert(data any) (*domain.ListenTogetherChatPage, *apierr.ApiError) {
	obj, ok := data.(map[string]any)
	if !ok {
		return nil, apierr.Decode()
	}
	unmapped := []any{}
	var rows []any
	switch list := obj["list"].(type) {
	case []any:
		rows = list
	case map[string]any:
		if len(list) == 0 {
			rows = nil
		} else {
			unmapped = append(unmapped, list)
		}
	case nil:
		rows = nil
	default:
		unmapped = append(unmapped, list)
	}
	items := []domain.ListenTogetherChatMessage{}
	for _, raw := range rows {
		m, ok := raw.(map[string]any)
		if !ok {
			unmapped = append(unmapped, raw)
			continue
		}
		msg, apiErr := decodeMessage(m)
		if apiErr != nil {
			unmapped = append(unmapped, raw)
			continue
		}
		items = append(items, *msg)
	}
	endedCode := jsonutil.OptionalUint32(obj["is_end"])
	return &domain.ListenTogetherChatPage{
		Items:         items,
		UnmappedItems: unmapped,
		Ended:         boolPtr(endedCode),
		EndedCode:     endedCode,
	}, nil
}

var contentConsumedKeys = []string{"alert", "nickname", "img", "msgtype"}

func decodeMessage(m map[string]any) (*domain.ListenTogetherChatMessage, *apierr.ApiError) {
	var w struct {
		MsgID    string  `json:"msgid"`
		UID      string  `json:"uid"`
		AddTime  *uint64 `json:"addtime"`
		IsOnline *uint32 `json:"is_online"`
		Type     *uint32 `json:"type"`
	}
	if e := jsonutil.FromValue(m, &w); e != nil {
		return nil, apierr.Decode()
	}
	content, _ := m["message"].(map[string]any)
	var alert, nickname, img string
	var msgtype *uint32
	if content != nil {
		alert, _ = content["alert"].(string)
		nickname, _ = content["nickname"].(string)
		img, _ = content["img"].(string)
		msgtype = jsonutil.OptionalUint32(content["msgtype"])
	}
	ext := listentogetherkit.Remaining(m, messageConsumedKeys...)
	if ext == nil {
		ext = map[string]any{}
	}
	if extra := listentogetherkit.Remaining(content, contentConsumedKeys...); extra != nil {
		ext["message"] = extra
	}
	var avatar *string
	if img != "" {
		v := domain.CoverURL(img)
		avatar = &v
	}
	return &domain.ListenTogetherChatMessage{
		ID:              w.MsgID,
		Author:          domain.ListenTogetherProfile{ID: w.UID, Name: nickname, AvatarURL: avatar},
		Text:            alert,
		SentAtSeconds:   w.AddTime,
		KindCode:        w.Type,
		MessageTypeCode: msgtype,
		OnlineCode:      w.IsOnline,
		Extension:       ext,
	}, nil
}

func boolPtr(code *uint32) *bool {
	if code == nil {
		return nil
	}
	switch *code {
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
