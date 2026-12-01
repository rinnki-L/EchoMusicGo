package version

import (
	"strings"
	"testing"
)

func TestStringIsEmbeddedSemVer(t *testing.T) {
	v := String()
	if v == "" || strings.ContainsAny(v, " \t\r\n") {
		t.Fatalf("版本不该为空或含空白: %q", v)
	}
	if !strings.Contains(v, ".") {
		t.Fatalf("版本看起来不是 SemVer/dev 形式: %q", v)
	}
}

func TestDisplayCarriesAppName(t *testing.T) {
	got := Display()
	if !strings.HasPrefix(got, "echo-music-go ") {
		t.Fatalf("Display 应以应用名开头: %q", got)
	}
	if !strings.HasSuffix(got, String()) {
		t.Fatalf("Display 应以版本结尾: %q", got)
	}
}
