package apivalidate

import "testing"

// 防的回归：DecimalID 从「ASCII 0-9」放宽成 unicode.IsDigit，让全角/阿拉伯-
// 印度数字混进纯数字协议字段。
func TestDecimalIDRejectsNonASCIIDigits(t *testing.T) {
	for _, s := range []string{"１２３", "١٢٣", "一２三", "123٤"} {
		if DecimalID(s) {
			t.Errorf("DecimalID(%q)=true，非 ASCII 数字应拒绝", s)
		}
	}
	if !DecimalID("0123456789") {
		t.Fatal("ASCII 数字应通过")
	}
}

// 防的回归：分页上限/下限用 <、<= 写反，边界值被误拒或非法值被放过。
func TestPageExactBoundaries(t *testing.T) {
	cases := []struct {
		page, size, min, max uint32
		ok                   bool
	}{
		{1, 1, 1, 1, true},
		{1, 2, 1, 1, false},
		{0, 0, 0, 0, false}, // page 仍必须 >0
		{2, 0, 0, 1, true},  // size=min=0 合法
		{1, 200, 1, 200, true},
		{1, 201, 1, 200, false},
	}
	for _, c := range cases {
		err := Page(c.page, c.size, c.min, c.max)
		if (err == nil) != c.ok {
			t.Errorf("Page(%d,%d,%d,%d)=%v, want ok=%v", c.page, c.size, c.min, c.max, err, c.ok)
		}
	}
}
