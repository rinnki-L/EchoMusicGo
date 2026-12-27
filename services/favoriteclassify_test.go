package services

import "testing"

func u64(v uint64) *uint64 { return &v }

func hasType(tags ClassificationTags, t int) bool {
	for _, x := range tags.Types {
		if x == t {
			return true
		}
	}
	return false
}

func TestMatchFacts(t *testing.T) {
	// 未发布（nil / 非 1/3）→ 空。
	if tags := MatchFacts(ClassifyFacts{}); tags.Published || len(tags.Types) != 0 {
		t.Fatalf("unpublished should be empty: %+v", tags)
	}
	if tags := MatchFacts(ClassifyFacts{Published: u64(2)}); tags.Published {
		t.Fatal("published=2 should be rejected")
	}

	// 年代 < 2000 → 17。
	if tags := MatchFacts(ClassifyFacts{Published: u64(1), Year: 1990}); !hasType(tags, 17) {
		t.Fatalf("year 1990 → 17: %+v", tags)
	}
	// 节奏：genre 无 bit1 且 bpm>=120 → 19；genre bit1 置位则不加 19。
	if tags := MatchFacts(ClassifyFacts{Published: u64(1), BPM: 130}); !hasType(tags, 19) {
		t.Fatalf("bpm130 → 19: %+v", tags)
	}
	if tags := MatchFacts(ClassifyFacts{Published: u64(1), BPM: 130, Genre: 1 << 1}); hasType(tags, 19) {
		t.Fatalf("genre bit1 should suppress 19: %+v", tags)
	}
	// 慢歌：genre 无 bit22 且 0<bpm<85 → 20。
	if tags := MatchFacts(ClassifyFacts{Published: u64(1), BPM: 70}); !hasType(tags, 20) {
		t.Fatalf("bpm70 → 20: %+v", tags)
	}
	// 语种：粤语 → 22（21+1）。
	if tags := MatchFacts(ClassifyFacts{Published: u64(1), Language: "粤语"}); !hasType(tags, 22) {
		t.Fatalf("粤语 → 22: %+v", tags)
	}
	// genre 位：bit22 → 26，bit6 → 29。
	if tags := MatchFacts(ClassifyFacts{Published: u64(1), Genre: 1 << 22}); !hasType(tags, 26) {
		t.Fatalf("genre bit22 → 26: %+v", tags)
	}
	if tags := MatchFacts(ClassifyFacts{Published: u64(1), Genre: 1 << 6}); !hasType(tags, 29) {
		t.Fatalf("genre bit6 → 29: %+v", tags)
	}
	// attr 位：bit9 → 27，bit27 → 33。
	if tags := MatchFacts(ClassifyFacts{Published: u64(1), Attributes: 1 << 9}); !hasType(tags, 27) {
		t.Fatalf("attr bit9 → 27: %+v", tags)
	}
	if tags := MatchFacts(ClassifyFacts{Published: u64(1), Attributes: 1 << 27}); !hasType(tags, 33) {
		t.Fatalf("attr bit27 → 33: %+v", tags)
	}
	// artists 只在名称非空时保留。
	tags := MatchFacts(ClassifyFacts{Published: u64(1), Artists: []ClassifyArtist{{ID: "1"}, {ID: "2", Name: "乐队"}}})
	if len(tags.Artists) != 1 || tags.Artists[0].Name != "乐队" {
		t.Fatalf("artists: %+v", tags.Artists)
	}
}

func TestClassifyTypeCard(t *testing.T) {
	source := []ClassifySource{{SongID: 1}}
	facts := map[int64]ClassifyFacts{1: {Published: u64(1), Year: 1990}}
	def := ClassifyDefinition{
		Cards:   []ClassifyCard{{Type: 17, Name: "老歌", Minimum: 1}},
		Groups:  []ClassifyGroup{{Title: "年代", Types: []int64{17}, Limit: 10}},
		Visible: true,
	}
	got := Classify(source, def, facts, "", 1_700_000_000)
	if len(got.Cards) != 1 || got.Cards[0].Count != 1 || got.Cards[0].First != 1 {
		t.Fatalf("cards: %+v", got.Cards)
	}
}

func TestClassifySelectedBeyondThreshold(t *testing.T) {
	// 选中卡的过滤范围不受显示阈值影响：minimum=5 时卡片不显示，但 SelectedIDs 仍有值。
	source := []ClassifySource{{SongID: 1}}
	facts := map[int64]ClassifyFacts{1: {Published: u64(1), Year: 1990}}
	def := ClassifyDefinition{
		Cards:   []ClassifyCard{{Type: 17, Name: "老歌", Minimum: 5}},
		Groups:  []ClassifyGroup{{Title: "年代", Types: []int64{17}, Limit: 10}},
		Visible: true,
	}
	got := Classify(source, def, facts, "17:", 1_700_000_000)
	if len(got.Cards) != 0 {
		t.Fatalf("below minimum should hide cards: %+v", got.Cards)
	}
	if len(got.SelectedIDs) != 1 || got.SelectedIDs[0] != 1 {
		t.Fatalf("selected ids: %+v", got.SelectedIDs)
	}
}
