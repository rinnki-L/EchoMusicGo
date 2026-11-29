// Package search_lyric 对应上游 crates/echo-api/src/module/search_lyric.rs（歌词候选搜索）。
package search_lyric

type wire struct {
	Status     uint32          `json:"status"`
	Candidates []wireCandidate `json:"candidates"`
}

type wireCandidate struct {
	ID           string  `json:"id"`
	AccessKey    string  `json:"accesskey"`
	Singer       string  `json:"singer"`
	Nickname     string  `json:"nickname"`
	Song         string  `json:"song"`
	Duration     *uint64 `json:"duration"`
	ProductFrom  string  `json:"product_from"`
	Language     string  `json:"language"`
	Krctype      *uint32 `json:"krctype"`
	Score        *uint32 `json:"score"`
	Contenttype  *uint32 `json:"contenttype"`
}
