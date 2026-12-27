package store

import "testing"

func TestLyricOffsetRoundTrip(t *testing.T) {
	lib := openTempLibrary(t)

	// 无记录时 ok=false。
	if ms, ok, err := lib.LyricOffset("song-1"); err != nil || ok || ms != 0 {
		t.Fatalf("空记录：ms=%d ok=%v err=%v", ms, ok, err)
	}

	// 写入后读回。
	if err := lib.SetLyricOffset("song-1", -350); err != nil {
		t.Fatal(err)
	}
	if ms, ok, err := lib.LyricOffset("song-1"); err != nil || !ok || ms != -350 {
		t.Fatalf("读回：ms=%d ok=%v err=%v", ms, ok, err)
	}

	// 覆盖写。
	if err := lib.SetLyricOffset("song-1", 1200); err != nil {
		t.Fatal(err)
	}
	if ms, ok, _ := lib.LyricOffset("song-1"); !ok || ms != 1200 {
		t.Fatalf("覆盖：ms=%d ok=%v", ms, ok)
	}

	// 0 是合法值（不偏移）。
	if err := lib.SetLyricOffset("song-1", 0); err != nil {
		t.Fatal(err)
	}
	if ms, ok, _ := lib.LyricOffset("song-1"); !ok || ms != 0 {
		t.Fatalf("零偏移：ms=%d ok=%v", ms, ok)
	}

	// 清除后回到无记录。
	if err := lib.ClearLyricOffset("song-1"); err != nil {
		t.Fatal(err)
	}
	if _, ok, err := lib.LyricOffset("song-1"); err != nil || ok {
		t.Fatalf("清除后：ok=%v err=%v", ok, err)
	}
	// 清除不存在的是幂等操作。
	if err := lib.ClearLyricOffset("song-1"); err != nil {
		t.Fatalf("重复清除应幂等：%v", err)
	}
}

func TestLyricOffsetBoundary(t *testing.T) {
	lib := openTempLibrary(t)

	if err := lib.SetLyricOffset("hi", lyricOffsetMaxMS+5000); err != nil {
		t.Fatal(err)
	}
	if ms, _, _ := lib.LyricOffset("hi"); ms != lyricOffsetMaxMS {
		t.Fatalf("上界收敛：ms=%d，期望 %d", ms, lyricOffsetMaxMS)
	}
	if err := lib.SetLyricOffset("lo", lyricOffsetMinMS-5000); err != nil {
		t.Fatal(err)
	}
	if ms, _, _ := lib.LyricOffset("lo"); ms != lyricOffsetMinMS {
		t.Fatalf("下界收敛：ms=%d，期望 %d", ms, lyricOffsetMinMS)
	}
}

func TestLyricOffsetEmptySongID(t *testing.T) {
	lib := openTempLibrary(t)

	if err := lib.SetLyricOffset("", 100); err == nil {
		t.Fatal("空 song_id 应报错")
	}
	if _, ok, err := lib.LyricOffset(""); err != nil || ok {
		t.Fatalf("空 song_id 读取应 ok=false err=nil：%v %v", ok, err)
	}
	if err := lib.ClearLyricOffset(""); err != nil {
		t.Fatalf("空 song_id 清除应无害：%v", err)
	}
}

func TestLyricOffsetPersistsAcrossReopen(t *testing.T) {
	dir := t.TempDir()
	lib, err := OpenLibrary(dir)
	if err != nil {
		t.Fatal(err)
	}
	if err := lib.SetLyricOffset("p", 777); err != nil {
		t.Fatal(err)
	}
	lib.Close()

	again, err := OpenLibrary(dir)
	if err != nil {
		t.Fatal(err)
	}
	defer again.Close()
	if ms, ok, err := again.LyricOffset("p"); err != nil || !ok || ms != 777 {
		t.Fatalf("重开后：ms=%d ok=%v err=%v", ms, ok, err)
	}
}
