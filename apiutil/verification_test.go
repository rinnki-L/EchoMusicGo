package apiutil

import "testing"

// 断言逐条摘自 EchoMusicNext crates/echo-api/src/util/verification.rs:92-179
// 与 tests/protocol.rs 的挑战相关分支。
func TestChallenge(t *testing.T) {
	tests := []struct {
		name     string
		header   string
		body     string
		wantID   string // 空表示期望 nil
	}{
		{"body beats padded header", " header-event ", `{"status":0,"error_code":20028,"ssaCode":"body-event","sid":"local","edt":"local"}`, "body-event"},
		{"body beats nil header", "", `{"status":0,"error_code":20028,"ssaCode":"body-event","sid":"local","edt":"local"}`, "body-event"},
		{"nested event id", "", `{"status":0,"data":{"event_id":"nested"}}`, "nested"},
		{"status 1 is not challenge", "", `{"status":1,"data":{"event_id":"not-a-challenge"}}`, ""},
		{"empty header on empty object", " ", `{}`, ""},

		{"status 0 alone no event", "", `{"status":0,"error_code":60045}`, ""},
		{"status 0 sid edt", "", `{"status":0,"sid":"simulated","edt":"simulated"}`, ""},
		{"status 1 ssaCode", "", `{"status":1,"ssaCode":"event"}`, ""},
		{"status 1 nested", "", `{"status":1,"error_code":60045,"data":{"event_id":"event"}}`, ""},
		{"status invalid string", "", `{"status":"invalid","ssaCode":"event"}`, ""},
		{"header on status 1", "header", `{"status":1}`, ""},
		{"padded header wins nested", " header ", `{"status":0,"data":{"event_id":"nested"}}`, "header"},
		{"header with string error code", "header", `{"status":1,"error_code":"20028"}`, "header"},
		{"string status 0 trims ssaCode", "", `{"status":"0","ssaCode":" event "}`, "event"},
		{"ssaCode without status", "", `{"ssaCode":"event"}`, "event"},
		{"null status numeric event", "", `{"status":null,"data":{"event_id":42}}`, "42"},
		{"ssaCode whitespace no fallback", "header", `{"status":0,"ssaCode":" "}`, ""},
		{"padded header empty suppressed", " ", `{"status":0,"data":{"event_id":"nested"}}`, ""},
		{"empty ssaCode falls through", "", `{"status":0,"ssaCode":"","data":{"event_id":"nested"}}`, "nested"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := Challenge(tt.header, []byte(tt.body))
			if tt.wantID == "" {
				if got != nil {
					t.Fatalf("Challenge = %+v, want nil", got)
				}
				return
			}
			if got == nil || got.EventID != tt.wantID {
				t.Fatalf("Challenge = %+v, want event id %q", got, tt.wantID)
			}
		})
	}
}

// Any failed status (including 60045) with a real event is still a challenge.
func TestChallengeAnyFailureCode(t *testing.T) {
	for _, code := range []int{0, 60045, 60046, 99999} {
		body := `{"status":0,"error_code":` + strconvI(code) + `,"data":{"event_id":"event"}}`
		got := Challenge("", []byte(body))
		if got == nil || got.EventID != "event" {
			t.Fatalf("code %d: Challenge = %+v, want event", code, got)
		}
	}
}

func strconvI(n int) string {
	if n == 0 {
		return "0"
	}
	var buf [20]byte
	i := len(buf)
	for n > 0 {
		i--
		buf[i] = byte('0' + n%10)
		n /= 10
	}
	return string(buf[i:])
}

// 无效 JSON 走 unwrap_or_default（Value::Null）。缺失 status 按 JS 语义为 0，
// 仍属失败响应，因此 header 事件依然成立；无 header 时无事件，返回 nil。
func TestChallengeInvalidJSON(t *testing.T) {
	if got := Challenge("header", []byte("not json")); got == nil || got.EventID != "header" {
		t.Fatalf("Challenge on invalid JSON with header = %+v, want header", got)
	}
	if got := Challenge("", []byte("not json")); got != nil {
		t.Fatalf("Challenge on invalid JSON without header = %+v, want nil", got)
	}
}
