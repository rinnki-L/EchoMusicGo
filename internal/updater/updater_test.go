package updater

import (
	"context"
	"net/http"
	"net/http/httptest"
	"testing"
)

func TestIsNewer(t *testing.T) {
	cases := []struct {
		cur, lat string
		want     bool
	}{
		{"0.1.0", "0.2.0", true},
		{"v1.2.3", "1.2.4", true},
		{"1.2.3", "1.2.3", false},
		{"1.3.0", "1.2.9", false},
		{"0.1.0-dev.abc1234", "0.1.0", true},
		{"0.1.0", "0.1.0-dev.x", false},
		{"garbage", "1.0.0", false},
	}
	for _, c := range cases {
		if got := IsNewer(c.cur, c.lat); got != c.want {
			t.Errorf("IsNewer(%q,%q)=%v want %v", c.cur, c.lat, got, c.want)
		}
	}
}

func TestLatest(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/repos/o/r/releases/latest" {
			http.NotFound(w, r)
			return
		}
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"tag_name":"v1.4.0","html_url":"https://github.com/o/r/releases/tag/v1.4.0","body":"notes","published_at":"2026-01-02T03:04:05Z","assets":[{"name":"app.deb","browser_download_url":"https://dl/app.deb","size":123}]}`))
	}))
	defer srv.Close()
	c := Checker{APIBase: srv.URL, Owner: "o", Repo: "r"}
	rel, err := c.Latest(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	if rel.Version != "1.4.0" || rel.PageURL == "" || len(rel.Assets) != 1 || rel.Assets[0].Name != "app.deb" {
		t.Fatalf("release=%+v", rel)
	}
	if rel.PublishedAt.IsZero() {
		t.Fatal("published_at 未解析")
	}
}

func TestLatestErrors(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		http.Error(w, "nope", http.StatusNotFound)
	}))
	defer srv.Close()
	c := Checker{APIBase: srv.URL, Owner: "o", Repo: "r"}
	if _, err := c.Latest(context.Background()); err == nil {
		t.Fatal("404 应报错")
	}
}
