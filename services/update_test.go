package services

import (
	"context"
	"net/http"
	"net/http/httptest"
	"testing"

	"probe/internal/updater"
)

func TestUpdateCheck(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_, _ = w.Write([]byte(`{"tag_name":"v9.9.9","html_url":"https://github.com/o/r/releases/tag/v9.9.9","body":"n","published_at":"2026-01-01T00:00:00Z"}`))
	}))
	defer srv.Close()
	s := NewUpdateWith(updater.Checker{APIBase: srv.URL, Owner: "o", Repo: "r"})
	info, err := s.Check(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	if info.Latest != "9.9.9" || info.Current == "" || !info.Available || info.PageURL == "" {
		t.Fatalf("info=%+v", info)
	}
}

func TestUpdateCheckError(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		http.Error(w, "no", http.StatusNotFound)
	}))
	defer srv.Close()
	s := NewUpdateWith(updater.Checker{APIBase: srv.URL, Owner: "o", Repo: "r"})
	if _, err := s.Check(context.Background()); err == nil {
		t.Fatal("404 应报错")
	}
}
