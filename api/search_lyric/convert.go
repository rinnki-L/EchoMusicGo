package search_lyric

import (
	"probe/apierr"
	"probe/domain/jsonutil"
)

// Convert 是纯函数：原始响应 → []Candidate。对齐 search_lyric.rs:108-140。
func Convert(raw []byte) ([]Candidate, error) {
	var w wire
	if err := jsonutil.Decode(raw, &w); err != nil {
		return nil, apierr.Decode()
	}
	// status==404 且候选为空 → 空数组（上游特例）。
	if w.Status == 404 && len(w.Candidates) == 0 {
		return []Candidate{}, nil
	}
	if w.Status != 200 {
		return nil, apierr.New(apierr.KindBusiness, "歌词搜索失败")
	}
	out := make([]Candidate, 0, len(w.Candidates))
	for _, c := range w.Candidates {
		var wordTimed, scrollable *bool
		if c.Krctype != nil {
			v := *c.Krctype == 1
			if *c.Krctype == 1 || *c.Krctype == 2 {
				wordTimed = &v
			}
		}
		if c.Contenttype != nil {
			v := *c.Contenttype == 0 || *c.Contenttype == 1
			if *c.Contenttype == 0 || *c.Contenttype == 1 || *c.Contenttype == 2 {
				scrollable = &v
			}
		}
		out = append(out, Candidate{
			SourceID: c.ID, AccessKey: c.AccessKey, Artist: c.Singer, Nickname: c.Nickname,
			Title: c.Song, DurationMS: c.Duration, SourceLabel: c.ProductFrom, Language: c.Language,
			WordTimed: wordTimed, Score: c.Score, Scrollable: scrollable,
			SourceFormatCode: c.Krctype, ContentTypeCode: c.Contenttype,
		})
	}
	return out, nil
}
