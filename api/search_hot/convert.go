package search_hot

import (
	"probe/apierr"
	"probe/domain"
	"probe/domain/jsonutil"
)

// Convert 是纯函数：原始响应字节 → []domain.HotSearchGroup。
// 对齐 search_hot.rs:37-60。
func Convert(raw []byte) ([]domain.HotSearchGroup, error) {
	var env wireEnvelope
	if err := jsonutil.Decode(raw, &env); err != nil {
		return nil, apierr.Decode()
	}
	if failure := apierr.Success(env.Status, env.Errcode); failure != nil {
		return nil, failure
	}
	if env.Data == nil {
		return []domain.HotSearchGroup{}, nil
	}
	var d wireData
	if err := jsonutil.FromValue(env.Data, &d); err != nil {
		return nil, apierr.Decode()
	}
	out := make([]domain.HotSearchGroup, 0, len(d.List))
	for _, g := range d.List {
		keywords := make([]domain.HotKeyword, 0, len(g.Keywords))
		for _, w := range g.Keywords {
			keywords = append(keywords, domain.HotKeyword{
				Keyword: w.Keyword, Reason: w.Reason, Kind: w.Kind, Icon: w.Icon,
				JumpURL: w.JumpURL, JSONURL: w.JSONURL,
			})
		}
		out = append(out, domain.HotSearchGroup{Title: g.Name, Keywords: keywords})
	}
	return out, nil
}
