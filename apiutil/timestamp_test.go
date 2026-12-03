package apiutil

import (
	"strings"
	"testing"
)

// 防的回归：timestamp/grade key 变成非 md5、含大写、或与时间戳无关。
func TestTimestampAndGradeKeys(t *testing.T) {
	k0 := TimestampKey(0)
	k1 := TimestampKey(1700000000)
	if len(k0) != 32 || strings.ToLower(k0) != k0 || k0 == k1 {
		t.Fatalf("TimestampKey 形态/稳定性异常: %q %q", k0, k1)
	}
	if TimestampKey(1700000000) != k1 {
		t.Fatal("TimestampKey 不稳定")
	}
	g := GradeKey(1700000000)
	if len(g) != 32 || strings.ToLower(g) != g || g == k1 || g == k0 {
		t.Fatalf("GradeKey 形态/隔离异常: %q", g)
	}
	if GradeKey(1700000001) == g {
		t.Fatal("GradeKey 未包含秒级时间戳")
	}
}
