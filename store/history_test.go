package store

import (
	"encoding/json"
	"os"
	"path/filepath"
	"reflect"
	"testing"
)

func TestSearchHistoryAddOrderDedupeAndCap(t *testing.T) {
	st := openTemp(t)
	for i := 0; i < SearchHistoryLimit+5; i++ {
		term := string(rune('a' + i%26))
		if i >= 26 {
			term = "t" + term
		}
		if _, err := AddSearchHistory(st, term); err != nil {
			t.Fatalf("第 %d 条写入失败: %v", i, err)
		}
	}
	terms, err := LoadSearchHistory(st)
	if err != nil {
		t.Fatal(err)
	}
	if len(terms) != SearchHistoryLimit {
		t.Fatalf("上限应为 %d，实际 %d 条: %v", SearchHistoryLimit, len(terms), terms)
	}

	// 再搜一个已存在的词：去重后置顶，总数不变。
	if _, err := AddSearchHistory(st, terms[len(terms)-1]); err != nil {
		t.Fatal(err)
	}
	terms, err = LoadSearchHistory(st)
	if err != nil {
		t.Fatal(err)
	}
	if len(terms) != SearchHistoryLimit {
		t.Fatalf("去重后条数 = %d, want %d", len(terms), SearchHistoryLimit)
	}
	seen := make(map[string]bool, len(terms))
	for _, term := range terms {
		if seen[term] {
			t.Fatalf("出现重复项 %q: %v", term, terms)
		}
		seen[term] = true
	}
}

func TestSearchHistoryNewestFirstAndPersisted(t *testing.T) {
	st := openTemp(t)
	if _, err := AddSearchHistory(st, "晴天"); err != nil {
		t.Fatal(err)
	}
	if _, err := AddSearchHistory(st, "夜曲"); err != nil {
		t.Fatal(err)
	}
	terms, err := LoadSearchHistory(st)
	if err != nil {
		t.Fatal(err)
	}
	want := []string{"夜曲", "晴天"}
	if !reflect.DeepEqual(terms, want) {
		t.Fatalf("历史 = %v, want %v", terms, want)
	}

	// 落盘后重新打开存储目录仍能读到。
	reopened, err := Open(st.Dir())
	if err != nil {
		t.Fatal(err)
	}
	again, err := LoadSearchHistory(reopened)
	if err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(again, want) {
		t.Fatalf("重开后的历史 = %v, want %v", again, want)
	}

	// 落盘形状是对象 {"terms":[...]}。
	var raw SearchHistory
	if found, err := reopened.Read(HistoryFile, &raw); err != nil || !found {
		t.Fatalf("found=%v err=%v", found, err)
	}
	if !reflect.DeepEqual(raw.Terms, want) {
		t.Fatalf("文件内容 = %v, want %v", raw.Terms, want)
	}
}

func TestSearchHistoryMissingAndEmptyInput(t *testing.T) {
	st := openTemp(t)
	terms, err := LoadSearchHistory(st)
	if err != nil {
		t.Fatal(err)
	}
	if len(terms) != 0 {
		t.Fatalf("没有文件时应为空: %v", terms)
	}

	// 空白关键词不写文件。
	if _, err := AddSearchHistory(st, "   "); err != nil {
		t.Fatal(err)
	}
	if found, err := st.Read(HistoryFile, &SearchHistory{}); err != nil || found {
		t.Fatalf("空白关键词不应落盘: found=%v err=%v", found, err)
	}
}

func TestSearchHistoryAcceptsLegacyArrayFile(t *testing.T) {
	st := openTemp(t)
	// 早期格式：裸数组，且带重复/空白/超过上限的条目。
	var legacy []string
	legacy = append(legacy, "旧词", "旧词", "  ")
	for i := 0; i < SearchHistoryLimit+3; i++ {
		legacy = append(legacy, "旧"+string(rune('a'+i)))
	}
	raw, err := json.Marshal(legacy)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(st.Dir(), HistoryFile+".json"), raw, 0o644); err != nil {
		t.Fatal(err)
	}
	terms, err := LoadSearchHistory(st)
	if err != nil {
		t.Fatalf("旧数组格式应能读取: %v", err)
	}
	if len(terms) != SearchHistoryLimit {
		t.Fatalf("旧文件读取后应截断到 %d 条，实际 %d", SearchHistoryLimit, len(terms))
	}
	if terms[0] != "旧词" || terms[1] != "旧a" {
		t.Fatalf("旧文件顺序/去重不符: %v", terms[:2])
	}
	for _, term := range terms {
		if term == "" {
			t.Fatal("空白项应被丢弃")
		}
	}

	// 写回时统一成对象格式。
	if _, err := AddSearchHistory(st, "新词"); err != nil {
		t.Fatal(err)
	}
	var object SearchHistory
	if found, err := st.Read(HistoryFile, &object); err != nil || !found {
		t.Fatalf("found=%v err=%v", found, err)
	}
	if len(object.Terms) == 0 || object.Terms[0] != "新词" {
		t.Fatalf("写回格式不符: %+v", object.Terms)
	}
}

func TestSearchHistoryCorruptFileNotOverwritten(t *testing.T) {
	st := openTemp(t)
	path := filepath.Join(st.Dir(), HistoryFile+".json")
	if err := os.WriteFile(path, []byte("{not json"), 0o644); err != nil {
		t.Fatal(err)
	}
	if _, err := LoadSearchHistory(st); err == nil {
		t.Fatal("损坏文件应报错")
	}
	if _, err := AddSearchHistory(st, "新词"); err == nil {
		t.Fatal("损坏文件时 AddSearchHistory 不应静默覆盖")
	}
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if string(data) != "{not json" {
		t.Fatalf("损坏文件被覆盖: %q", string(data))
	}
}

func TestClearSearchHistory(t *testing.T) {
	st := openTemp(t)
	if _, err := AddSearchHistory(st, "晴天"); err != nil {
		t.Fatal(err)
	}
	if err := ClearSearchHistory(st); err != nil {
		t.Fatal(err)
	}
	terms, err := LoadSearchHistory(st)
	if err != nil {
		t.Fatal(err)
	}
	if len(terms) != 0 {
		t.Fatalf("清空后仍有历史: %v", terms)
	}
	if err := ClearSearchHistory(st); err != nil {
		t.Fatalf("重复清空应成功: %v", err)
	}
}
