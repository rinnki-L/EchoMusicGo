package recommend

import "testing"

// TestSongEmptyOptionalsStaySome 对齐 recommendation_song.rs:248-254：
// original_title/official_title/title_suffix/language/published_at 恒为 Some（空串也保留）。
func TestSongEmptyOptionalsStaySome(t *testing.T) {
	got, err := Song(map[string]any{"album_audio_id": "x"})
	if err != nil {
		t.Fatal(err)
	}
	checks := []struct {
		name string
		p    *string
	}{
		{"original_title", got.Metadata.OriginalTitle},
		{"official_title", got.Metadata.OfficialTitle},
		{"title_suffix", got.Metadata.TitleSuffix},
		{"language", got.Metadata.Language},
		{"published_at", got.Metadata.PublishedAt},
	}
	for _, c := range checks {
		if c.p == nil {
			t.Fatalf("%s 缺失时应为 Some(\"\")，得到 nil", c.name)
		}
		if *c.p != "" {
			t.Fatalf("%s=%q，期望空串 Some(\"\")", c.name, *c.p)
		}
	}
}
