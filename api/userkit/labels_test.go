package userkit

import (
	"reflect"
	"testing"
)

// 对齐上游 user_info.rs:32-41 的 identity_labels：按 ,，、;；\n 切分，
// trim 后丢空串并去重保序。
func TestIdentityLabels(t *testing.T) {
	cases := []struct {
		name string
		text string
		want []string
	}{
		{"逗号", "摇滚,流行", []string{"摇滚", "流行"}},
		{"中文逗号", "摇滚，流行", []string{"摇滚", "流行"}},
		{"顿号", "摇滚、流行", []string{"摇滚", "流行"}},
		{"英文分号", "摇滚;流行", []string{"摇滚", "流行"}},
		{"中文分号", "摇滚；流行", []string{"摇滚", "流行"}},
		{"换行", "摇滚\n流行", []string{"摇滚", "流行"}},
		{"混合分隔符", " 摇滚，旅行、摇滚; English 中文；\n  ", []string{"摇滚", "旅行", "English 中文"}},
		{"去重保序", "b,a,b,c,a", []string{"b", "a", "c"}},
		{"空串", "", []string{}},
		{"纯分隔符", ",，、;；\n", []string{}},
		{"纯空白", "   \t  ", []string{}},
		{"单项", "摇滚", []string{"摇滚"}},
		{"首尾分隔符", ",a,", []string{"a"}},
		{"大小写区分", "Rock,rock", []string{"Rock", "rock"}},
	}
	for _, c := range cases {
		got := IdentityLabels(c.text)
		if !reflect.DeepEqual(got, c.want) {
			t.Errorf("%s: IdentityLabels(%q)=%#v want %#v", c.name, c.text, got, c.want)
		}
	}
}

// 返回值必须是非 nil slice（可序列化为 []），空输入也不例外。
func TestIdentityLabelsNonNil(t *testing.T) {
	for _, text := range []string{"", ",", "   ,  "} {
		if got := IdentityLabels(text); got == nil {
			t.Errorf("IdentityLabels(%q) 返回 nil，期望空 slice", text)
		}
	}
}

// 不修改输入、不共享底层数组（多次调用互不影响）。
func TestIdentityLabelsIndependentCalls(t *testing.T) {
	first := IdentityLabels("a,b")
	second := IdentityLabels("a,b")
	if len(first) != 2 || len(second) != 2 {
		t.Fatalf("first=%v second=%v", first, second)
	}
	first[0] = "changed"
	if second[0] != "a" {
		t.Fatalf("两次调用共享底层数组: second=%v", second)
	}
}
