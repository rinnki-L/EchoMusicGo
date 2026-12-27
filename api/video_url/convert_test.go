package video_url

import (
	"testing"

	"probe/apierr"
)

func TestConvertMatchesHashCaseInsensitive(t *testing.T) {
	raw := []byte(`{
      "status":1,
      "data":{"AABBCC":{"downurl":"https://x/v.mp4","backupdownurl":["https://y/v.mp4"],"filesize":"123","foo":"bar"}},
      "privileges":{"AABBCC":{"level":1}}
    }`)
	got, err := Convert(raw, "aabbcc")
	if err != nil || got == nil {
		t.Fatalf("got=%v err=%v", got, err)
	}
	if got.URL != "https://x/v.mp4" || len(got.BackupURLs) != 1 || got.BackupURLs[0] != "https://y/v.mp4" {
		t.Errorf("url/backup=%q %v", got.URL, got.BackupURLs)
	}
	if got.SizeBytes == nil || *got.SizeBytes != 123 {
		t.Errorf("size=%v", got.SizeBytes)
	}
	if got.Privilege == nil {
		t.Errorf("privilege 丢失")
	}
	if _, ok := got.Extension["foo"]; !ok {
		t.Errorf("extension foo 丢失: %v", got.Extension)
	}
}

func TestConvertNoMatchReturnsNil(t *testing.T) {
	raw := []byte(`{"status":1,"data":{"OTHER":{"downurl":"https://x"}}}`)
	got, err := Convert(raw, "aabbcc")
	if err != nil || got != nil {
		t.Fatalf("未命中应返回 nil,nil，得到 %v,%v", got, err)
	}
}

func TestConvertErrors(t *testing.T) {
	cases := []struct {
		name string
		raw  string
		kind string
	}{
		{"business", `{"status":2,"data":{}}`, apierr.KindBusiness},
		{"missing-status", `{"data":{}}`, apierr.KindDecode},
		{"not-object", `[1]`, apierr.KindDecode},
		{"bad-element", `{"status":1,"data":{"AABBCC":"x"}}`, apierr.KindDecode},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			_, err := Convert([]byte(tc.raw), "AABBCC")
			apiErr, ok := err.(*apierr.ApiError)
			if !ok || apiErr.Kind != tc.kind {
				t.Fatalf("err=%v，期望 kind=%s", err, tc.kind)
			}
		})
	}
}
