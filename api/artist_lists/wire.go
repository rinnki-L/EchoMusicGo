// Package artist_lists 对应上游 module/artist_lists.rs（歌手分类目录）。
package artist_lists

import "encoding/json"

// wire 对齐 artist_lists.rs:19 的 ErrcodeEnvelope<Value>。
type wire struct {
	Status  uint32          `json:"status"`
	Errcode int64           `json:"errcode"`
	Data    json.RawMessage `json:"data"`
}

// wireData 对齐 artist_lists.rs:20-28。
type wireData struct {
	Timestamp *uint64     `json:"timestamp"`
	Info      []wireGroup `json:"info"`
	EnuList   wireEnums   `json:"enu_list"`
}

// wireGroup 对齐 artist_lists.rs:29-35。
type wireGroup struct {
	Title  string       `json:"title"`
	Singer []wireArtist `json:"singer"`
}

// wireArtist 对齐 artist_lists.rs:36-66。
type wireArtist struct {
	SingerID   *uint64     `json:"singerid"`
	SingerName string      `json:"singername"`
	ImgURL     string      `json:"imgurl"`
	AlbumCount *uint64     `json:"albumcount"`
	SongCount  *uint64     `json:"songcount"`
	FansCount  *uint64     `json:"fanscount"`
	MvCount    *uint64     `json:"mvcount"`
	Intro      string      `json:"intro"`
	Describe   *string     `json:"descibe"`
	IsSettled  *uint32     `json:"is_settled"`
	Heat       *uint64     `json:"heat"`
	HeatOffset *int64      `json:"heatoffset"`
	SortOffset *int64      `json:"sortoffset"`
	DyCover    wireDynamic `json:"dycover"`
}

// wireDynamic 对齐 artist_lists.rs:67-71。
type wireDynamic struct {
	FirstFrameImage string `json:"first_frame_image"`
}

// wireEnums 对齐 artist_lists.rs:72-78。
type wireEnums struct {
	Types    []wireType `json:"types"`
	SexTypes []wireSex  `json:"sextypes"`
}

// wireType 对齐 artist_lists.rs:79-87。
type wireType struct {
	Key      *uint32 `json:"key"`
	Value    string  `json:"value"`
	Musician string  `json:"musician"`
}

// wireSex 对齐 artist_lists.rs:88-94。
type wireSex struct {
	Key   *uint32 `json:"key"`
	Value string  `json:"value"`
}
