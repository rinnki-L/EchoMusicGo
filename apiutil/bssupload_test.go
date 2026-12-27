package apiutil

import (
	"context"
	"io"
	"net/http"
	"net/http/httptest"
	"regexp"
	"strings"
	"testing"

	"probe/apierr"
)

// roundTripFunc 让测试不依赖 DNS：固定 host 的请求也能被拦下。
type roundTripFunc func(*http.Request) (*http.Response, error)

func (f roundTripFunc) RoundTrip(r *http.Request) (*http.Response, error) { return f(r) }

func TestRequestCloudUploadSendsBSSFraming(t *testing.T) {
	var gotPath, gotBucket, gotToken string
	var gotBody []byte
	var gotUA, gotRC, gotRec, gotTHash, gotAuth, gotContentType string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		gotPath = r.URL.Path
		if r.Method != http.MethodPost {
			t.Errorf("method=%s", r.Method)
		}
		gotBucket = r.URL.Query().Get("bucket")
		gotToken = r.URL.Query().Get("token")
		gotBody, _ = io.ReadAll(r.Body)
		gotUA = r.Header.Get("User-Agent")
		gotRC = r.Header.Get("KG-RC")
		gotRec = r.Header.Get("KG-Rec")
		gotTHash = r.Header.Get("KG-THash")
		gotAuth = r.Header.Get("Authorization")
		gotContentType = r.Header.Get("Content-Type")
		_, _ = w.Write([]byte(`{"status":1,"error_code":0,"data":{}}`))
	}))
	defer srv.Close()

	c, err := NewClient()
	if err != nil {
		t.Fatal(err)
	}
	params := map[string]string{"bucket": "cmtimg", "token": "secret-token", "clienttime": "1"}
	out, err := c.RequestCloudUpload(context.Background(), srv.URL+"/v3/upload", http.MethodPost, params, "AUTH", []byte("image-bytes"))
	if err != nil {
		t.Fatal(err)
	}
	if string(out) != `{"status":1,"error_code":0,"data":{}}` {
		t.Fatalf("out=%s", out)
	}
	if gotPath != "/v3/upload" || gotBucket != "cmtimg" || gotToken != "secret-token" {
		t.Fatalf("path=%q bucket=%q token=%q", gotPath, gotBucket, gotToken)
	}
	if string(gotBody) != "image-bytes" {
		t.Fatalf("body=%q", gotBody)
	}
	if gotUA != "Android15-1070-11440-201-0-wifi" || gotRC != "1" || gotRec != "1" || gotAuth != "AUTH" {
		t.Fatalf("headers ua=%q rc=%q rec=%q auth=%q", gotUA, gotRC, gotRec, gotAuth)
	}
	if !regexp.MustCompile(`^[0-9a-f]{7}$`).MatchString(gotTHash) {
		t.Fatalf("KG-THash=%q", gotTHash)
	}
	if gotContentType != "image/*" {
		t.Fatalf("cmtimg content-type=%q", gotContentType)
	}
}

func TestRequestCloudUploadEmptyPostAndOctetStream(t *testing.T) {
	var bodies []string
	var lengths []int64
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		body, _ := io.ReadAll(r.Body)
		bodies = append(bodies, string(body))
		lengths = append(lengths, r.ContentLength)
		_, _ = w.Write([]byte(`{"status":1,"error_code":0}`))
	}))
	defer srv.Close()
	c, _ := NewClient()
	if _, err := c.RequestCloudUpload(context.Background(), srv.URL+"/initiate", http.MethodPost, map[string]string{"bucket": "musicclound"}, "", nil); err != nil {
		t.Fatal(err)
	}
	if _, err := c.RequestCloudUpload(context.Background(), srv.URL+"/part", http.MethodPost, map[string]string{"bucket": "musicclound"}, "", []byte{1, 2}); err != nil {
		t.Fatal(err)
	}
	if len(bodies) != 2 || bodies[0] != "" || bodies[1] != "\x01\x02" {
		t.Fatalf("bodies=%q", bodies)
	}
	if lengths[0] != 0 || lengths[1] != 2 {
		t.Fatalf("lengths=%v", lengths)
	}
}

func TestRequestCloudUploadErrorHasNoCredentials(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusInternalServerError)
	}))
	defer srv.Close()
	c, _ := NewClient()
	_, err := c.RequestCloudUpload(context.Background(), srv.URL+"/x", http.MethodGet,
		map[string]string{"token": "do-not-leak", "signature": "signed"}, "AUTH", nil)
	if err == nil {
		t.Fatal("应失败")
	}
	apiErr, ok := err.(*apierr.ApiError)
	if !ok || apiErr.Kind != apierr.KindHTTP {
		t.Fatalf("err=%v", err)
	}
	for _, secret := range []string{"do-not-leak", "signed", "AUTH", srv.URL} {
		if strings.Contains(err.Error(), secret) {
			t.Fatalf("错误文本泄露 %q: %q", secret, err.Error())
		}
	}
}

func TestBssTraceHashShape(t *testing.T) {
	re := regexp.MustCompile(`^[0-9a-f]{7}$`)
	for i := 0; i < 32; i++ {
		if got := bssTraceHash(); !re.MatchString(got) {
			t.Fatalf("trace hash=%q", got)
		}
	}
}
