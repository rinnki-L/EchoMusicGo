// Package user_follow_chat 对应上游 crates/echo-api/src/module/user_follow_chat.rs：
// 发送私信文本（POST /v1/chat/send，msg.mobile.kugou.com）。
package user_follow_chat

// Data 对齐 user_follow_chat.rs:27-36：发送回执（msgid/tag/addtime）。
type Data struct {
	MsgID   string  `json:"msgid"`
	Tag     string  `json:"tag"`
	AddTime *uint64 `json:"addtime"`
}
