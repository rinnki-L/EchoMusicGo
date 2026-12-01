package opencc

import "testing"

// 上游 crates/echo-opencc/src/lib.rs 的固定向量，逐字复核。
func TestConvertUpstreamVectors(t *testing.T) {
	cases := []struct{ in, profile, want string }{
		{"因为你这里的群众，峰回路转。", "s2t", "因為你這裡的群眾，峰迴路轉。"},
		{"頭髮乾燥，後來發現理髮店", "t2s", "头发干燥，后来发现理发店"},
		{"床前明月光", "s2tw", "床前明月光"},
		{"台灯", "s2hk", "枱燈"},
		{"才华 著作 梁先生 桥梁 人参 参加 口吃 吃饭", "s2t", "才華 著作 梁先生 橋樑 人參 參加 口吃 吃飯"},
	}
	for _, c := range cases {
		got, err := Convert(c.in, c.profile)
		if err != nil {
			t.Fatalf("%q %s: %v", c.in, c.profile, err)
		}
		if got != c.want {
			t.Errorf("Convert(%q,%s)=%q want %q", c.in, c.profile, got, c.want)
		}
	}
}

func TestConvertVariantsVector(t *testing.T) {
	// 上游 variants_keep_phrase_exceptions_and_unicode_segments。
	cases := []struct{ in, want string }{
		{"因为你这里的群众，峰回路转。", "因爲你這裏的羣衆，峯迴路轉。"},
		{"為 群 峰 裡", "爲 羣 峯 裏"},
		{"才华 著作 梁先生 桥梁 人参 参加 口吃 吃饭", "才華 著作 梁先生 橋樑 人蔘 參加 口吃 喫飯"},
		{"𠮷🙂中文かな한글", "𠮷🙂中文かな한글"},
	}
	for _, c := range cases {
		got, err := Convert(c.in, "s2t-variants")
		if err != nil {
			t.Fatal(err)
		}
		if got != c.want {
			t.Errorf("Convert(%q,s2t-variants)=%q want %q", c.in, got, c.want)
		}
	}
}

func TestUnknownProfile(t *testing.T) {
	if _, err := Convert("歌词", "bad"); err == nil {
		t.Fatal("未知 profile 应报错")
	}
	if got, err := Convert("歌词", ""); err != nil || got != "歌词" {
		t.Fatalf("空 profile 应原样: %q %v", got, err)
	}
}
