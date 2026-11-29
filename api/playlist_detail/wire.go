// Package playlist_detail 对应上游 crates/echo-api/src/module/playlist_detail.rs，
// 实现公开歌单详情端点。wire 字段照抄上游响应，容错交给 jsonutil。
package playlist_detail

// 信封用 jsonutil.Envelope[any]：Envelope 对齐 playlist_detail.rs:11 Wire。
// status/error_code 严格解码，data 保留原始 IR。

type wireItem struct {
	GlobalCollectionID string     `json:"global_collection_id"`
	SpecialID          *uint64    `json:"specialid"`
	Name               string     `json:"name"`
	Intro              string     `json:"intro"`
	Pic                string     `json:"pic"`
	ListCreateUserID   *uint64    `json:"list_create_userid"`
	ListCreateListID   *uint64    `json:"list_create_listid"`
	ListCreateUsername string     `json:"list_create_username"`
	CreateUserPic      string     `json:"create_user_pic"`
	Count              *uint64    `json:"count"`
	ListVer            *uint64    `json:"list_ver"`
	PublishDate        string     `json:"publish_date"`
	CollectTotal       *uint64    `json:"collect_total"`
	IsPri              *uint32    `json:"is_pri"`
	IsPublish          *uint32    `json:"is_publish"`
	Tags               *string    `json:"tags"`
	CreateTime         *uint64    `json:"create_time"`
	UpdateTime         *uint64    `json:"update_time"`
	ListCreateGID      *string    `json:"list_create_gid"`
	Source             *uint32    `json:"source"`
	IsCustomPic        *uint32    `json:"is_custom_pic"`
	IsDef              *uint32    `json:"is_def"`
	MusiclibTags       *[]wireTag `json:"musiclib_tags"`
}

type wireTag struct {
	TagID    *uint64 `json:"tag_id"`
	ParentID *uint64 `json:"parent_id"`
	TagName  string  `json:"tag_name"`
}
