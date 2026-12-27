package main

import (
	"testing"

	"probe/domain"
)

func TestMapSongQualityBadges(t *testing.T) {
	r := domain.ResourcePrivileges{
		Primary:  domain.QualityVariant{Quality: "flac"},
		Variants: []domain.QualityVariant{{Quality: "128"}, {Quality: "320"}},
	}
	view := mapSongQuality(r)
	got := map[string]bool{}
	for _, b := range view.Badges {
		got[b.Label] = b.Available
	}
	if !got["标准"] || !got["高品"] || !got["无损"] {
		t.Fatalf("徽标可用性不符: %+v", got)
	}
	if got["Hi-Res"] {
		t.Fatalf("未提供 Hi-Res 却标为可用: %+v", got)
	}
}
