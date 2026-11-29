// Package user_playlist 对应上游 crates/echo-api/src/module/user_playlist.rs，
// 实现「我的歌单」端点。wire 字段照抄上游响应，容错交给 jsonutil。
package user_playlist

// 信封用 domain/jsonutil 的 Envelope[any]：status/error_code 严格解码，
// data 保留原始 IR，由 convert 再填进 wireData（对齐 user_playlist.rs:11）。

// wireData 对齐 user_playlist.rs:12-26。
type wireData struct {
	Info         any     `json:"info"`
	UserID       *uint64 `json:"userid"`
	TotalVer     *uint64 `json:"total_ver"`
	ListCount    *uint64 `json:"list_count"`
	CollectCount *uint64 `json:"collect_count"`
	AlbumCount   *uint64 `json:"album_count"`
}

// wireItem 对齐 user_playlist.rs:27-78。r#type 在 JSON 中是 "type"。
type wireItem struct {
	ListID           *uint64 `json:"listid"`
	GlobalCollection string  `json:"global_collection_id"`
	ListCreateGID    string  `json:"list_create_gid"`
	Name             string  `json:"name"`
	Intro            *string `json:"intro"`
	Tags             *string `json:"tags"`
	Pic              string  `json:"pic"`
	ListCreateUserID *uint64 `json:"list_create_userid"`
	ListCreateName   string  `json:"list_create_username"`
	CreatorListID    *uint64 `json:"list_create_listid"`
	Count            *uint64 `json:"count"`
	ListVer          *uint64 `json:"list_ver"`
	Sort             *int64  `json:"sort"`
	Source           *uint32 `json:"source"`
	Type             *uint32 `json:"type"`
	IsEdit           *uint32 `json:"is_edit"`
	IsPri            *uint32 `json:"is_pri"`
	IsPublish        *uint32 `json:"is_publish"`
	IsDel            *uint32 `json:"is_del"`
	IsDrop           *uint32 `json:"is_drop"`
	IsCustomPic      *uint32 `json:"is_custom_pic"`
	IsDef            *uint32 `json:"is_def"`
	CreateTime       *uint64 `json:"create_time"`
	UpdateTime       *uint64 `json:"update_time"`
}
