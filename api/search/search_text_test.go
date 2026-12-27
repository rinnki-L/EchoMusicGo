package search

import (
	"encoding/json"
	"reflect"
	"testing"

	"probe/domain"
)

// TestParseSearchText 表驱动覆盖上游 util/search_text.rs 两个用例 + 边界：
// <em> 转 UTF-16 区间、实体解码、未知/不配对标记不伪造区间。
func TestParseSearchText(t *testing.T) {
	cases := []struct {
		name       string
		in         string
		wantText   string
		wantRanges []runePair
	}{
		{
			// verbatim 上游 search_text.rs:60-71。
			name:       "upstream_utf16_and_entities",
			in:         "🎵《<em>机动战士</em>Z<em>高达</em>》<em>动</em>画 &amp; &lt;b&gt;",
			wantText:   "🎵《机动战士Z高达》动画 & <b>",
			wantRanges: []runePair{{3, 4}, {8, 2}, {11, 1}},
		},
		{
			// verbatim 上游 search_text.rs:72-79。
			name:       "unknown_markup_and_broken_markers",
			in:         "A <img src=x> </em>B<em>C",
			wantText:   "A <img src=x> BC",
			wantRanges: nil,
		},
		{
			name:       "ampersand_is_text",
			in:         "Simon & Garfunkel",
			wantText:   "Simon & Garfunkel",
			wantRanges: nil,
		},
		{
			name:       "numeric_entities",
			in:         "&#x1f3b5;&#20013;",
			wantText:   "🎵中",
			wantRanges: nil,
		},
		{
			name:       "empty_em_pair_yields_no_range",
			in:         "A<em></em>B",
			wantText:   "AB",
			wantRanges: nil,
		},
		{
			name:       "unmatched_open_em_dropped",
			in:         "x<em>yz",
			wantText:   "xyz",
			wantRanges: nil,
		},
		{
			name:       "named_entities",
			in:         "&quot;&apos;&#39;&gt;&lt;&amp;&nbsp;!",
			wantText:   "\"''><&\u00a0!",
			wantRanges: nil,
		},
		{
			name:       "unknown_entity_kept_literal",
			in:         "a &copy; b",
			wantText:   "a &copy; b",
			wantRanges: nil,
		},
		{
			name:       "invalid_scalar_kept_literal",
			in:         "&#xD800;",
			wantText:   "&#xD800;",
			wantRanges: nil,
		},
		{
			name:       "highlight_offsets_utf16_astral",
			in:         "<em>🎵</em>x",
			wantText:   "🎵x",
			wantRanges: []runePair{{0, 2}}, // 🎵 占两个 UTF-16 code unit
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			got := parseSearchText(tc.in)
			if got.Text != tc.wantText {
				t.Fatalf("text=%q，期望 %q", got.Text, tc.wantText)
			}
			if got.Highlights == nil {
				t.Fatal("Highlights 应是空 slice 而非 nil（Vec::new → []）")
			}
			gotPairs := make([]runePair, 0, len(got.Highlights))
			for _, r := range got.Highlights {
				gotPairs = append(gotPairs, runePair{r.Start, r.Length})
			}
			if len(gotPairs) == 0 && len(tc.wantRanges) == 0 {
				return
			}
			if !reflect.DeepEqual(gotPairs, tc.wantRanges) {
				t.Fatalf("highlights=%v，期望 %v", gotPairs, tc.wantRanges)
			}
		})
	}
}

type runePair struct{ start, length int }

// TestConvertSongRowSearchPresentation 锁定 search.rs:567-618 的展示字段：
// SongSummary 走 parse 后的纯文本，SearchPresentation 携带 highlight/suffix 去重/
// auxiliary/artists/album/tag_content/tag_details。
func TestConvertSongRowSearchPresentation(t *testing.T) {
	row := `{
		"Audioid": 1,
		"MixSongID": "m1",
		"FileHash": "H",
		"SongName": "<em>晴天</em>",
		"Singers": [{"id": 1, "name": "<em>周杰</em>伦"}],
		"AlbumID": "a",
		"AlbumName": "<em>叶惠美</em>",
		"Duration": 100,
		"Image": "http://i/{size}.jpg",
		"Privilege": 8,
		"OriSongName": "<em>晴天</em> (Live)",
		"Suffix": " (Live)",
		"Auxiliary": "<em>伴</em>奏",
		"TagContent": "tag-em",
		"TagDetails": {"quality": 1, "tags": ["a", "b"]},
		"IsOriginal": 0
	}`
	results, err := Convert(KindSong, songPage("["+row+"]"))
	if err != nil {
		t.Fatal(err)
	}
	s := results.Value.(*domain.Page[domain.SearchSong]).Items[0]

	// SongSummary 用 parse 后的纯文本（canonical title 取 SongName）。
	if s.Title != "晴天" {
		t.Fatalf("SongSummary.Title=%q，期望 晴天（<em> 清洗后）", s.Title)
	}
	if len(s.Artists) != 1 || s.Artists[0].Name != "周杰伦" {
		t.Fatalf("SongSummary.Artists=%+v，期望清洗后的 周杰伦", s.Artists)
	}
	if s.AlbumTitle == nil || *s.AlbumTitle != "叶惠美" {
		t.Fatalf("SongSummary.AlbumTitle=%v，期望 叶惠美", s.AlbumTitle)
	}

	p := s.SearchPresentation
	// title 取 OriSongName（非空时），保留 highlight。
	if p.Title.Text != "晴天 (Live)" || !reflect.DeepEqual(p.Title.Highlights, []domain.Range{{Start: 0, Length: 2}}) {
		t.Fatalf("presentation.title=%+v", p.Title)
	}
	// suffix 是 title 的后缀 → 被清空。
	if p.Suffix.Text != "" || len(p.Suffix.Highlights) != 0 {
		t.Fatalf("suffix 应清空: %+v", p.Suffix)
	}
	if p.Auxiliary.Text != "伴奏" || !reflect.DeepEqual(p.Auxiliary.Highlights, []domain.Range{{Start: 0, Length: 1}}) {
		t.Fatalf("presentation.auxiliary=%+v", p.Auxiliary)
	}
	if len(p.Artists) != 1 || p.Artists[0].Text != "周杰伦" {
		t.Fatalf("presentation.artists=%+v", p.Artists)
	}
	if p.Album.Text != "叶惠美" {
		t.Fatalf("presentation.album=%+v", p.Album)
	}
	if p.TagContent != "tag-em" {
		t.Fatalf("tag_content=%q", p.TagContent)
	}
	var details map[string]any
	if err := json.Unmarshal(p.TagDetails, &details); err != nil {
		t.Fatalf("tag_details 不是合法 JSON: %v (%s)", err, p.TagDetails)
	}
	if details["quality"] != float64(1) {
		t.Fatalf("tag_details=%v", details)
	}
}

// TestConvertSongRowPresentationDefaults 缺 OriSongName/Suffix/辅助字段时的默认：
// title 回退 canonical、auxiliary 空 Text、tag_details 为 null。
func TestConvertSongRowPresentationDefaults(t *testing.T) {
	row := `{"MixSongID":"m2","SongName":"<em>稻香</em>","AlbumName":"<em>魔杰座</em>","Singers":[{"name":"周杰伦"}]}`
	results, err := Convert(KindSong, songPage("["+row+"]"))
	if err != nil {
		t.Fatal(err)
	}
	s := results.Value.(*domain.Page[domain.SearchSong]).Items[0]
	p := s.SearchPresentation
	if p.Title.Text != "稻香" || !reflect.DeepEqual(p.Title.Highlights, []domain.Range{{Start: 0, Length: 2}}) {
		t.Fatalf("默认 title 应回退 canonical: %+v", p.Title)
	}
	if p.Suffix.Text != "" || len(p.Suffix.Highlights) != 0 {
		t.Fatalf("suffix 应空: %+v", p.Suffix)
	}
	if p.Auxiliary.Text != "" || p.Auxiliary.Highlights == nil {
		t.Fatalf("auxiliary 应为空 Text（highlights 仍为非 nil）: %+v", p.Auxiliary)
	}
	if string(p.TagDetails) != "null" {
		t.Fatalf("缺失 tag_details 应为 null，得到 %q", p.TagDetails)
	}
}
