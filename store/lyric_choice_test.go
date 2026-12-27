package store

import "testing"

func TestLyricChoiceRoundTrip(t *testing.T) {
	lib := openTempLibrary(t)

	if _, _, ok, err := lib.LyricChoice("s1"); err != nil || ok {
		t.Fatalf("空记录：ok=%v err=%v", ok, err)
	}

	if err := lib.SetLyricChoice("s1", "137", "ak"); err != nil {
		t.Fatal(err)
	}
	sid, ak, ok, err := lib.LyricChoice("s1")
	if err != nil || !ok || sid != "137" || ak != "ak" {
		t.Fatalf("读回：sid=%q ak=%q ok=%v err=%v", sid, ak, ok, err)
	}

	// 覆盖写。
	if err := lib.SetLyricChoice("s1", "200", "ak2"); err != nil {
		t.Fatal(err)
	}
	if sid, ak, _, _ := lib.LyricChoice("s1"); sid != "200" || ak != "ak2" {
		t.Fatalf("覆盖：sid=%q ak=%q", sid, ak)
	}

	// 空 source_id 视为清除。
	if err := lib.SetLyricChoice("s1", "", ""); err != nil {
		t.Fatal(err)
	}
	if _, _, ok, _ := lib.LyricChoice("s1"); ok {
		t.Fatal("空 source_id 应清除记录")
	}

	// ClearLyricChoice 幂等。
	if err := lib.SetLyricChoice("s2", "x", "y"); err != nil {
		t.Fatal(err)
	}
	if err := lib.ClearLyricChoice("s2"); err != nil {
		t.Fatal(err)
	}
	if err := lib.ClearLyricChoice("s2"); err != nil {
		t.Fatalf("重复清除应幂等：%v", err)
	}
	if _, _, ok, _ := lib.LyricChoice("s2"); ok {
		t.Fatal("清除后仍有记录")
	}
}

func TestLyricChoiceEmptySongID(t *testing.T) {
	lib := openTempLibrary(t)
	if err := lib.SetLyricChoice("", "137", "ak"); err == nil {
		t.Fatal("空 song_id 应报错")
	}
	if _, _, ok, err := lib.LyricChoice(""); err != nil || ok {
		t.Fatalf("空 song_id 读取应 ok=false err=nil：%v %v", ok, err)
	}
	if err := lib.ClearLyricChoice(""); err != nil {
		t.Fatalf("空 song_id 清除应无害：%v", err)
	}
}
