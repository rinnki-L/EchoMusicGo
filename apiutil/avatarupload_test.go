package apiutil

import (
	"context"
	"io"
	"net/http"
	"strings"
	"testing"
)

func TestUploadAvatarUsesFixedImageService(t *testing.T) {
	var gotURL, gotMethod, gotContentType string
	var gotBody []byte
	c, _ := NewClient()
	c.http = &http.Client{Transport: roundTripFunc(func(r *http.Request) (*http.Response, error) {
		gotURL, gotMethod = r.URL.String(), r.Method
		gotContentType = r.Header.Get("Content-Type")
		gotBody, _ = io.ReadAll(r.Body)
		return &http.Response{
			StatusCode: http.StatusOK,
			Header:     http.Header{},
			Body:       io.NopCloser(strings.NewReader(`{"IsSuccess":true}`)),
		}, nil
	})}
	out, err := c.UploadAvatar(context.Background(), []byte("multipart-body"), "multipart/form-data; boundary=X")
	if err != nil {
		t.Fatal(err)
	}
	if string(out) != `{"IsSuccess":true}` {
		t.Fatalf("out=%s", out)
	}
	if gotURL != "http://imgphp.kugou.com/imageupload/post.php" || gotMethod != http.MethodPost {
		t.Fatalf("url=%q method=%q", gotURL, gotMethod)
	}
	if gotContentType != "multipart/form-data; boundary=X" || string(gotBody) != "multipart-body" {
		t.Fatalf("content-type=%q body=%q", gotContentType, gotBody)
	}
}
