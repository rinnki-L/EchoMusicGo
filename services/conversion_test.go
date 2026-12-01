package services

import "testing"

func TestConvertTextAndNormalize(t *testing.T) {
	if got := ConvertText("因为你这里的群众", "s2t"); got != "因為你這裡的群眾" {
		t.Fatalf("s2t=%q", got)
	}
	if got := ConvertText("歌词", ""); got != "歌词" {
		t.Fatalf("空 profile 应原样: %q", got)
	}
	if got := ConvertText("歌词", "bogus"); got != "歌词" {
		t.Fatalf("未知 profile 应原样: %q", got)
	}
	if NormalizeConvertProfile("s2tw") != "s2tw" || NormalizeConvertProfile("x") != "" {
		t.Fatal("NormalizeConvertProfile 不符")
	}
	if len(ConvertProfiles()) != 5 {
		t.Fatalf("profiles=%v", ConvertProfiles())
	}
}
