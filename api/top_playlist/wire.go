// Package top_playlist 对应上游 module/top_playlist.rs（推荐歌单）。
package top_playlist

import "encoding/json"

type wire struct {
	Status    uint32          `json:"status"`
	ErrorCode int64           `json:"error_code"`
	Data      json.RawMessage `json:"data"`
}

type wireData struct {
	SpecialList []wirePlaylist `json:"special_list"`
}

type wirePlaylist struct {
	GlobalCollectionID string     `json:"global_collection_id"`
	SpecialName        string     `json:"specialname"`
	Nickname           string     `json:"nickname"`
	ImgURL             string     `json:"imgurl"`
	SpecialID          *uint64    `json:"specialid"`
	SUID               *uint64    `json:"suid"`
	Pic                string     `json:"pic"`
	Intro              string     `json:"intro"`
	Tags               []wireTag  `json:"tags"`
	PlayCount          *uint64    `json:"play_count"`
	CollectCount       *uint64    `json:"collectcount"`
	Publishtime        string     `json:"publishtime"`
	Source             *int64     `json:"source"`
	Kind               *uint32    `json:"kind"`
	FlexibleCover      *string    `json:"flexible_cover"`
}

type wireTag struct {
	TagID   *uint64 `json:"tag_id"`
	TagName string  `json:"tag_name"`
}
