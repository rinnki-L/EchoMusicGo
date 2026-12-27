package everyday_history

import "probe/domain"

// Day 对齐 everyday_history.rs:21-31 的 Day：历史日推目录的一项。
// date 是 yyyymmdd；history_name 是服务端不透明标识（选日取曲目时原样回传）；
// title 是展示文案。
type Day struct {
	Date        string `json:"date"`
	HistoryName string `json:"history_name"`
	Title       string `json:"title"`
}

// History 对齐 everyday_history.rs:44-49 的 History（untagged 二选一）：
// List 模式只填 Days，Song 模式只填 Songs。
type History struct {
	Days  []Day                  `json:"days,omitempty"`
	Songs []domain.DiscoverySong `json:"songs,omitempty"`
}
