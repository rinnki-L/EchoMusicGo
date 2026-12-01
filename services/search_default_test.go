package services

// 搜索框默认词（search_default）编排测试。

import (
	"context"
	"testing"
)

const defaultSearchJSON = `{"status":1,"errcode":0,"data":{"ads":[
	{"id":1,"title":"新歌首发","main_title":"周杰伦","sub_title":"活动说明"},
	{"id":2,"title":"纯标题推荐","main_title":""},
	{"id":3,"title":"周杰伦"},
	{"id":4,"title":"  ","main_title":"  "}
],"fallback":{}}}`

func TestDefaultWordsPrefersMainTitleAndDedupes(t *testing.T) {
	st := openStore(t)
	c := &fakeClient{responses: [][]byte{[]byte(defaultSearchJSON)}}
	words, err := NewSearch(st, c).DefaultWords(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	if words.Main != "周杰伦" {
		t.Fatalf("首选词应取 main_title，实际 %q", words.Main)
	}
	want := []string{"周杰伦", "纯标题推荐"}
	if len(words.Words) != len(want) {
		t.Fatalf("词数不符: %v", words.Words)
	}
	for i := range want {
		if words.Words[i] != want[i] {
			t.Fatalf("默认词顺序不满意：%v", words.Words)
		}
	}
	if c.endpoints[0].Path != "/searchnofocus/v1/search_no_focus_word" {
		t.Fatalf("端点路径不符: %s", c.endpoints[0].Path)
	}
	if c.endpoints[0].Method != "POST" {
		t.Fatalf("端点方法应为 POST: %s", c.endpoints[0].Method)
	}
}

func TestDefaultWordsEmpty(t *testing.T) {
	st := openStore(t)
	c := &fakeClient{responses: [][]byte{[]byte(`{"status":1,"errcode":0,"data":null}`)}}
	words, err := NewSearch(st, c).DefaultWords(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	if words == nil || words.Main != "" || len(words.Words) != 0 {
		t.Fatalf("空 data 应返回空词表: %+v", words)
	}
}
