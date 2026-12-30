// Package rankcatalog 承载排行榜端点的共享 DTO 转换（对齐 util/rank_catalog.rs）。
// Rank 类型已上移到 domain（见 domain/cards.go），使 ui 可不依赖 api 直接引用。
package rankcatalog

import (
	"encoding/json"
	"probe/apierr"
	"probe/domain"
	"probe/domain/jsonutil"
)

// WireRank 对齐 rank_catalog.rs:8-18（wire 私有字段）。
type WireRank struct {
	RankID            *uint64 `json:"rankid"`
	RankName          string  `json:"rankname"`
	ImgURL            string  `json:"imgurl"`
	Intro             string  `json:"intro"`
	UpdateFrequency   string  `json:"update_frequency"`
	RankType          *uint32 `json:"ranktype"`
	RankIDPublishDate *string `json:"rank_id_publish_date"`
}

// ConvertList 把通用响应的 data 里指定键（list/info）的 WireRank 列表转成 []domain.Rank。
func ConvertList(raw []byte, key string) ([]domain.Rank, error) {
	var env struct {
		Status  uint32          `json:"status"`
		Errcode int64           `json:"errcode"`
		Data    json.RawMessage `json:"data"`
	}
	if err := jsonutil.Decode(raw, &env); err != nil {
		return nil, apierr.Decode()
	}
	if failure := apierr.Success(env.Status, env.Errcode); failure != nil {
		return nil, failure
	}
	root, err := jsonutil.Parse(env.Data)
	if err != nil {
		return nil, apierr.Decode()
	}
	obj, _ := root.(map[string]any)
	items := []WireRank{}
	if obj != nil {
		if v, ok := obj[key]; ok {
			b, _ := json.Marshal(v)
			jsonutil.Decode(b, &items)
		}
	}
	out := make([]domain.Rank, 0, len(items))
	for _, w := range items {
		out = append(out, domain.Rank{ID: w.RankID, Title: w.RankName,
			CoverURL: domain.CoverURL(w.ImgURL), Description: w.Intro,
			UpdateFrequency: w.UpdateFrequency, PublishedAt: w.RankIDPublishDate, Category: w.RankType})
	}
	return out, nil
}
