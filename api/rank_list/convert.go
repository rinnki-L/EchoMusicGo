package rank_list

import (
	"probe/api/rankcatalog"
	"probe/domain"
	"probe/domain/jsonutil"
)

// Convert 是纯函数：原始响应 → []domain.Rank。对齐 rank_list.rs:17-23。
func Convert(raw []byte) ([]domain.Rank, error) {
	_, err := jsonutil.Parse(raw)
	if err != nil {
		return nil, err
	}
	return rankcatalog.ConvertList(raw, "info")
}
