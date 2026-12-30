package rank_top

import (
	"probe/api/rankcatalog"
	"probe/domain"
	"probe/domain/jsonutil"
)

// Convert 是纯函数：原始响应 → []domain.Rank。对齐 rank_top.rs:17-23。
func Convert(raw []byte) ([]domain.Rank, error) {
	_, err := jsonutil.Parse(raw)
	if err != nil {
		return nil, err
	}
	return rankcatalog.ConvertList(raw, "list")
}
