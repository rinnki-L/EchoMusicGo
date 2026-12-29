package ui

import "testing"

func TestNpRhythmIndexAt(t *testing.T) {
	if npRhythmIndex("flow") != 0 || npRhythmIndex("partita") != 1 || npRhythmIndex("tilt") != 2 {
		t.Fatalf("flow/partita/tilt 下标应为 0/1/2")
	}
	if npRhythmIndex("miro") != 3 || npRhythmIndex("claddagh") != 4 || npRhythmIndex("cadenza") != 5 ||
		npRhythmIndex("cappella") != 6 || npRhythmIndex("fume") != 7 || npRhythmIndex("pendolo") != 8 ||
		npRhythmIndex("diorama") != 9 {
		t.Fatalf("folia 七项下标应为 3..9")
	}
	if npRhythmIndex("bogus") != 0 {
		t.Fatalf("未知 key 应回落到流光（0）")
	}
	if npRhythmAt(-1).key != "flow" || npRhythmAt(99).key != "flow" {
		t.Fatalf("越界应回落 flow")
	}
	if normalizeNpRhythm(-1) != 0 || normalizeNpRhythm(len(npRhythms)) != 0 || normalizeNpRhythm(5) != 5 {
		t.Fatalf("normalizeNpRhythm 收敛失败")
	}
	if labels := npRhythmLabels(); len(labels) != len(npRhythms) {
		t.Fatalf("标签数应等于效果数")
	}
	if npRhythmLabel("claddagh") != "回环" || npRhythmLabel("pendolo") != "时计" || npRhythmLabel("cadenza") != "心象" {
		t.Fatalf("标签不符：claddagh=%q pendolo=%q cadenza=%q",
			npRhythmLabel("claddagh"), npRhythmLabel("pendolo"), npRhythmLabel("cadenza"))
	}
}

func TestNpRhythmLabelsTranslate(t *testing.T) {
	for zh, en := range map[string]string{
		"流光": "Flow", "云阶": "Partita", "倾诉": "Tilt",
		"米偌": "Miro", "回环": "Claddagh", "心象": "Cadenza",
		"群唱": "Cappella", "浮名": "Fume", "时计": "Pendolo", "镜台": "Diorama",
	} {
		if got := translate("en", zh); got != en {
			t.Fatalf("translate(%q) = %q，期望 %q", zh, got, en)
		}
	}
}
