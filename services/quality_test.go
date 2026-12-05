package services

import (
	"testing"

	"probe/domain"
	"probe/store"
)

func TestQualityFromPreferenceTiers(t *testing.T) {
	cases := []struct {
		pref string
		want domain.Quality
	}{
		{"standard", domain.QualityStandard},
		{"higher", domain.QualityHigher},
		{"flac", domain.QualityFlac},
		{"high", domain.QualityHiRes},
		{"viper_tape", domain.QualityViperTape},
		{"viper_atmos", domain.QualityViperAtmos},
		{"bogus", domain.QualityStandard},
		{"", domain.QualityStandard},
	}
	for _, c := range cases {
		got := QualityFromPreference(store.Preferences{Quality: c.pref})
		if got != c.want {
			t.Errorf("QualityFromPreference(%q)=%v, want %v", c.pref, got, c.want)
		}
	}
}

func TestQualityFallbackChainDescendsToStandard(t *testing.T) {
	chain := qualityFallbackChain(domain.QualityFlac)
	want := []domain.Quality{domain.QualityFlac, domain.QualityHigher, domain.QualityStandard}
	if len(chain) != len(want) {
		t.Fatalf("chain=%v, want %v", chain, want)
	}
	for i := range want {
		if chain[i] != want[i] {
			t.Fatalf("chain=%v, want %v", chain, want)
		}
	}
	// 最高档一路降到 standard。
	top := qualityFallbackChain(domain.QualityViperAtmos)
	if top[0] != domain.QualityViperAtmos || top[len(top)-1] != domain.QualityStandard {
		t.Fatalf("最高档降级链端点不对: %v", top)
	}
	if got := qualityFallbackChain(domain.Quality(99)); len(got) != 1 || got[0] != domain.QualityStandard {
		t.Fatalf("非法音质应只回退 standard: %v", got)
	}
}
