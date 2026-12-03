package apierr

import (
	"errors"
	"strings"
	"testing"
)

// 防的回归：把底层 net/http 错误（可能含完整 URL/签名 query）直接塞进
// ApiError.Message，或 Coerce 改成保留原错误文本。
func TestCoerceSanitizesForeignErrors(t *testing.T) {
	raw := errors.New(`Get "https://gateway.kugou.com/v1/x?token=SECRET&signature=deadbeef": dial tcp 1.2.3.4:443`)
	err := Coerce(raw)
	if err.Kind != KindTransport {
		t.Fatalf("kind=%q want transport", err.Kind)
	}
	text := strings.ToLower(err.Error())
	for _, leak := range []string{"http", "token", "secret", "signature", "deadbeef", "1.2.3.4"} {
		if strings.Contains(text, leak) {
			t.Fatalf("Coerce 泄露 %q: %s", leak, err.Error())
		}
	}
	if Coerce(err) != err {
		t.Fatal("已归一化的 *ApiError 应原样返回")
	}
}
