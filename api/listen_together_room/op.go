// Package listen_together_room 对齐上游 crates/echo-api/src/module/listen_together_room.rs：
// 房间原生操作（创建/状态/加入/信息/心跳/离开/解散/聊天开关）。一次请求的
// action 语义由 Query.Action 选择，与上游 tag="action" 的枚举一一对应。
//
// 会话凭证（access_token）不回域：convertSession 绝不把它带进 domain 响应。
package listen_together_room

import (
	"context"
	"encoding/json"
	"strings"

	"probe/api"
	"probe/api/listentogetherkit"
	"probe/apierr"
	"probe/apiutil"
	"probe/domain"
	"probe/domain/jsonutil"
)

func init() {
	api.Register(api.Entry{
		Op:         api.OpListenTogetherRoom,
		SnakeName:  "listen_together_room",
		Upstream:   "module/listen_together_room.rs",
		OriginHint: "gateway.kugou.com /rmservice/v1/group/*",
		NewQuery:   func() any { return &Query{} },
		Handler: func(ctx context.Context, c api.Client, id apiutil.Identity, q any) (any, error) {
			client, ok := c.(listentogetherkit.Client)
			if !ok {
				return nil, apierr.New(apierr.KindInternal, "listen_together_room 缺少传输能力")
			}
			query, ok := q.(*Query)
			if !ok {
				return nil, apierr.New(apierr.KindInput, "listen_together_room 查询类型不匹配")
			}
			dto, apiErr := Execute(ctx, client, id, *query)
			if apiErr != nil {
				return nil, apiErr
			}
			return dto, nil
		},
	})
}

// Action 对齐上游 tag="action" 的 snake_case 取值。
type Action string

const (
	ActionCreate     Action = "create"
	ActionStatus     Action = "status"
	ActionJoin       Action = "join"
	ActionState      Action = "state"
	ActionHeartbeat  Action = "heartbeat"
	ActionLeave      Action = "leave"
	ActionDismiss    Action = "dismiss"
	ActionUpdateChat Action = "update_chat"
)

// Query 对齐 listen_together_room.rs:10-37 的 Query 枚举。
type Query struct {
	Action   Action
	Name     string
	Privacy  uint8
	Capacity uint32
	RoomID   string
	Enabled  bool
}

// Execute 对齐 listen_together_room.rs:106-176。
func Execute(ctx context.Context, client listentogetherkit.Client, id apiutil.Identity, q Query) (*domain.ListenTogetherRoomSession, *apierr.ApiError) {
	raw, apiErr := send(ctx, client, id, q)
	if apiErr != nil {
		return nil, apiErr
	}
	data, apiErr := listentogetherkit.Data(raw)
	if apiErr != nil {
		return nil, apiErr
	}
	return convertSession(data)
}

// send 装配并发送请求，返回原始响应字节（供 Execute 与测试复用）。
func send(ctx context.Context, client listentogetherkit.Client, id apiutil.Identity, q Query) ([]byte, *apierr.ApiError) {
	var path string
	var params map[string]string
	var body any
	switch q.Action {
	case ActionCreate:
		auth, apiErr := listentogetherkit.Auth(id)
		if apiErr != nil {
			return nil, apiErr
		}
		if q.Name == "" || strings.TrimSpace(q.Name) == "" || (q.Privacy != 1 && q.Privacy != 2) || q.Capacity == 0 {
			return nil, apierr.New(apierr.KindInput, "请填写房间名并选择有效权限")
		}
		bg, err := json.Marshal(map[string]any{
			"bg_img":       "https://youthimgbssdl.kugou.com/6e9cdcef8d163d06225d8cbeaa2f1ece.JPEG",
			"room_bg_type": "2",
		})
		if err != nil {
			return nil, apierr.Encoding()
		}
		pass := map[string]any{
			"room_privacy":    q.Privacy,
			"cp_notice":       1,
			"room_bg_content": string(bg),
		}
		if q.Privacy == 1 {
			pass["global_collection_id"] = ""
		}
		auth["biz"] = "1009"
		auth["introduction"] = strings.TrimSpace(q.Name)
		auth["pass_through_data"] = pass
		if q.Privacy == 2 {
			auth["capacity"] = q.Capacity
		}
		path, body = "/rmservice/v1/group/create", auth
	case ActionState:
		params = map[string]string{"biz": "1009"}
		path, body = "/rmservice/v1/group/info", map[string]any{"groupid": q.RoomID}
	case ActionUpdateChat:
		chat := 2
		if q.Enabled {
			chat = 1
		}
		path = "/rmservice/v1/group/update_info"
		body = map[string]any{"groupid": q.RoomID, "biz": "1009", "switch": map[string]any{"chat": chat}}
	default:
		var groupPath string
		join := false
		switch q.Action {
		case ActionStatus:
			groupPath = "/rmservice/v1/user/get_status"
		case ActionJoin:
			groupPath, join = "/rmservice/v1/group/join", true
		case ActionHeartbeat:
			groupPath = "/rmservice/v1/group/heartbeat"
		case ActionLeave:
			groupPath = "/rmservice/v1/group/leave"
		case ActionDismiss:
			groupPath = "/rmservice/v1/group/dismiss"
		default:
			return nil, apierr.New(apierr.KindInput, "listen_together_room 未知操作")
		}
		auth, apiErr := listentogetherkit.Auth(id)
		if apiErr != nil {
			return nil, apiErr
		}
		auth["biz"] = "1009"
		auth["groupid"] = q.RoomID
		if join {
			auth["pass_through_data"] = map[string]any{"cp_notice": 1}
		}
		path, body = groupPath, auth
	}
	return listentogetherkit.Request(ctx, client, id, path, listentogetherkit.MethodPost, params, body)
}

// convertSession 对齐 listen_together_room.rs:63-104。
func convertSession(data any) (*domain.ListenTogetherRoomSession, *apierr.ApiError) {
	var w wireSession
	obj, isObj := data.(map[string]any)
	if isObj {
		if e := jsonutil.FromValue(obj, &w); e != nil {
			return nil, apierr.Decode()
		}
		if sw, ok := obj["switch"].(map[string]any); ok {
			w.Switch.Chat = jsonutil.OptionalUint32(sw["chat"])
			w.Switch.Extension = listentogetherkit.Remaining(sw, "chat")
		}
		w.Extension = listentogetherkit.Remaining(obj, sessionConsumedKeys...)
	}
	var ownerProfile *domain.ListenTogetherProfile
	if w.OwnerUID != "" {
		var avatar *string
		if w.Img != "" {
			v := domain.CoverURL(w.Img)
			avatar = &v
		}
		ownerProfile = &domain.ListenTogetherProfile{ID: w.OwnerUID, Name: w.Nickname, AvatarURL: avatar}
	}
	ext := w.Extension
	if len(w.Switch.Extension) > 0 {
		if ext == nil {
			ext = map[string]any{}
		}
		ext["switch"] = w.Switch.Extension
	}
	return &domain.ListenTogetherRoomSession{
		RoomID:       w.GroupID,
		Owner:        ownerBool(w.IsOwner),
		OwnerCode:    w.IsOwner,
		JoinedAtSec:  w.JoinTime,
		HeartbeatSec: w.HeartbeatInterval,
		ActiveCode:   w.RoomState,
		Capacity:     w.MaxMemberNum,
		OwnerProfile: ownerProfile,
		Name:         w.Introduction,
		ChatCode:     w.Switch.Chat,
		Extension:    ext,
	}, nil
}

var sessionConsumedKeys = []string{
	"groupid", "is_owner", "join_time", "heartbeat_interval", "room_state",
	"max_member_num", "owner_uid", "nickname", "img", "introduction", "switch", "access_token",
}

type wireSwitch struct {
	Chat      *uint32
	Extension map[string]any
}

type wireSession struct {
	GroupID           string         `json:"groupid"`
	IsOwner           *uint32        `json:"is_owner"`
	JoinTime          *uint64        `json:"join_time"`
	HeartbeatInterval *uint64        `json:"heartbeat_interval"`
	RoomState         *uint32        `json:"room_state"`
	MaxMemberNum      *uint64        `json:"max_member_num"`
	OwnerUID          string         `json:"owner_uid"`
	Nickname          string         `json:"nickname"`
	Img               string         `json:"img"`
	Introduction      string         `json:"introduction"`
	Switch            wireSwitch     `json:"switch"`
	Extension         map[string]any `json:"-"`
}

// Convert 导出给测试：从完整响应字节解析房间会话。
func Convert(raw []byte) (*domain.ListenTogetherRoomSession, *apierr.ApiError) {
	data, apiErr := listentogetherkit.Data(raw)
	if apiErr != nil {
		return nil, apiErr
	}
	return convertSession(data)
}

func ownerBool(code *uint32) *bool {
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
