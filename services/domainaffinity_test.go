package services

import "testing"

func TestDomainAffinityScoring(t *testing.T) {
	da := NewDomainAffinity(nil)
	da.Observe("https://a.kugou.com/1", true)
	if score, fails := da.DomainScore("a.kugou.com"); score != 1 || fails != 0 {
		t.Fatalf("after 1 success: %d/%d", score, fails)
	}
	// 首次失败不扣分，只把失败计数 +1。
	da.Observe("https://a.kugou.com/1", false)
	if score, fails := da.DomainScore("a.kugou.com"); score != 1 || fails != 1 {
		t.Fatalf("after 1 failure: %d/%d", score, fails)
	}
	// 连续第二次失败才扣分。
	da.Observe("https://a.kugou.com/1", false)
	if score, fails := da.DomainScore("a.kugou.com"); score != 0 || fails != 2 {
		t.Fatalf("after 2 failures: %d/%d", score, fails)
	}
	// 成功清零失败并 +1。
	da.Observe("https://a.kugou.com/1", true)
	if score, fails := da.DomainScore("a.kugou.com"); score != 1 || fails != 0 {
		t.Fatalf("after success reset: %d/%d", score, fails)
	}
}

func TestDomainAffinityRankingAboveThreshold(t *testing.T) {
	da := NewDomainAffinity(nil)
	for i := 0; i < 15; i++ {
		da.Observe("https://a.kugou.com/x", true)
	}
	for i := 0; i < 10; i++ {
		da.Observe("https://b.kugou.com/x", true)
	}
	got := da.Rank([]string{"https://b.kugou.com/x", "https://a.kugou.com/x"})
	if got[0] != "https://a.kugou.com/x" {
		t.Fatalf("rank order=%v", got)
	}
}

func TestDomainAffinityRankingBelowThresholdKeepsOrder(t *testing.T) {
	da := NewDomainAffinity(nil)
	da.Observe("https://a.kugou.com/x", true)
	in := []string{"https://b.kugou.com/x", "https://a.kugou.com/x"}
	got := da.Rank(in)
	if got[0] != in[0] || got[1] != in[1] {
		t.Fatalf("below threshold should keep order: %v", got)
	}
}

func TestDomainAffinityPersists(t *testing.T) {
	st := openStore(t)
	da := NewDomainAffinity(st)
	da.Observe("https://a.kugou.com/x", true)
	da.Observe("https://a.kugou.com/x", true)
	// 新实例从同一 store 读到相同分数。
	da2 := NewDomainAffinity(st)
	if score, _ := da2.DomainScore("a.kugou.com"); score != 2 {
		t.Fatalf("persisted score=%d", score)
	}
}

func TestDomainOfRejectsInvalid(t *testing.T) {
	for _, ok := range []string{"https://cdn.a.kugou.com/path", "http://b.example.com"} {
		if domainOf(ok) == "" {
			t.Fatalf("domainOf(%q) should be valid", ok)
		}
	}
	for _, bad := range []string{"ftp://a.kugou.com", "https://user@a.kugou.com/x", "https://1.2.3.4/x", "https://nodot/x", ""} {
		if domainOf(bad) != "" {
			t.Fatalf("domainOf(%q) should be invalid", bad)
		}
	}
}
