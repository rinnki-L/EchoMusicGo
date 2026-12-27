package user_follow_message

// wireMessageBody 对齐 user_follow_message.rs:38-44（object 语义：坏值→零值）。
type wireMessageBody struct {
	MsgType  *uint32 `json:"msgtype"`
	Alert    string  `json:"alert"`
	Nickname string  `json:"nickname"`
}

// wireRecord 对齐 user_follow_message.rs:46-50。
type wireRecord struct {
	MsgID   string          `json:"msgid"`
	UID     *uint64         `json:"uid"`
	AddTime *uint64         `json:"addtime"`
	Tag     string          `json:"tag"`
	Message wireMessageBody `json:"message"`
}
