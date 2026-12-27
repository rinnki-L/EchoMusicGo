package plugin

import "testing"

func TestVersionRangeParsingAndMatching(t *testing.T) {
	valid := []struct {
		constraint string
		version    string
		want       bool
	}{
		{">=1.0.0 <2.0.0", "1.0.0", true},
		{">=1.0.0 <2.0.0", "1.9.9", true},
		{">=1.0.0 <2.0.0", "2.0.0", false},
		{">1.2.3", "1.2.3", false},
		{">1.2.3", "1.2.4", true},
		{"<=2.0.0", "2.0.0", true},
		{"<2.0.0", "2.0.0", false},
		{"=1.2.3", "1.2.3", true},
		{"1.2.3", "1.2.3", true},
		{"1.2.3", "1.2.4", false},
		{">=1.0.0 <=2.0.0 >1.5.0", "1.6.0", true},
		{">=1.0.0", "1.2.3-beta.1", true}, // 自身版本后缀只比较数字核心
	}
	for _, tc := range valid {
		if got := VersionMatches(tc.constraint, tc.version); got != tc.want {
			t.Fatalf("VersionMatches(%q, %q) = %v，期望 %v", tc.constraint, tc.version, got, tc.want)
		}
	}
}

func TestVersionRangeRejectsInvalidSyntax(t *testing.T) {
	bad := []string{
		"",
		"  ",
		"1.2",
		"1.2.3.4",
		"^1.2.3",
		"~1.2.3",
		">=1.2.3 || <2.0.0",
		">=1.2.3,",
		">= 1.2.3", // 操作符与版本号之间不允许空格
		">=x.y.z",
		"1.2.3-beta",
	}
	for _, constraint := range bad {
		if ValidVersionRange(constraint) {
			t.Fatalf("约束 %q 应判为非法", constraint)
		}
		if VersionMatches(constraint, "1.2.3") {
			t.Fatalf("非法约束 %q 不应匹配任何版本", constraint)
		}
	}
}

func TestVersionRangeStringNormalizes(t *testing.T) {
	r, err := ParseVersionRange("  >=1.0.0   <2.0.0 ")
	if err != nil {
		t.Fatalf("ParseVersionRange: %v", err)
	}
	if r.String() != ">=1.0.0 <2.0.0" {
		t.Fatalf("规范化文本不符: %q", r.String())
	}
	var zero VersionRange
	if zero.Matches("1.0.0") {
		t.Fatal("零值 VersionRange 不应匹配")
	}
}
