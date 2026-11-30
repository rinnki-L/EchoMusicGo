// Package top_ip 对应上游 module/top_ip.rs（每日推荐 IP 歌单）。
package top_ip

import "encoding/json"

type wire struct {
	Status    uint32          `json:"status"`
	ErrorCode int64           `json:"error_code"`
	Data      json.RawMessage `json:"data"`
}

type wireData struct {
	List []wireItem `json:"list"`
}

type wireItem struct {
	Kind  *uint32   `json:"type"`
	Title string    `json:"title"`
	Image string    `json:"sizable_image_url"`
	Extra wireExtra `json:"extra"`
}

type wireExtra struct {
	GlobalCollectionID *string `json:"global_collection_id"`
	GlobalSpecialID    *string `json:"global_special_id"`
	SpecialID          *uint64 `json:"specialid"`
	SUID               *uint64 `json:"suid"`
	PlayCount          *uint64 `json:"play_count"`
}
