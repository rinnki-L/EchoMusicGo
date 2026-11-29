// Package search_default 对应上游 module/search_default.rs（默认搜索词）。
package search_default

import "encoding/json"

type wire struct {
	Status  uint32          `json:"status"`
	Errcode int64           `json:"errcode"`
	Data    json.RawMessage `json:"data"`
}

type wireData struct {
	Ads      []wireAd        `json:"ads"`
	Fallback json.RawMessage `json:"fallback"`
}

type wireAd struct {
	ID         *uint64 `json:"id"`
	Title      string  `json:"title"`
	MainTitle  string  `json:"main_title"`
	SubTitle   string  `json:"sub_title"`
	JumpType   string  `json:"jumpType"`
	UnifiedURL string  `json:"unifiedUrl"`
}
