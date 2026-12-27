package youthkit

import (
	"context"
	"encoding/json"
	"testing"

	"probe/apiutil"
)

func TestTextNumberOptionalString(t *testing.T) {
	if got := Text("abc"); got != "abc" {
		t.Fatalf("Text string=%q", got)
	}
	if got := Text(json.Number("9007199254740993")); got != "9007199254740993" {
		t.Fatalf("Text number=%q", got)
	}
	if got := Text(nil); got != "" {
		t.Fatalf("Text nil=%q", got)
	}
	if n := Number(json.Number("42")); n == nil || *n != 42 {
		t.Fatalf("Number=%v", n)
	}
	if n := Number("notnum"); n != nil {
		t.Fatalf("Number invalid=%v", n)
	}
	if s := OptionalString(""); s != nil {
		t.Fatalf("OptionalString empty=%v", s)
	}
	if s := OptionalString("x"); s == nil || *s != "x" {
		t.Fatalf("OptionalString x=%v", s)
	}
}

func TestRows(t *testing.T) {
	if rows, err := Rows(nil); err != nil || rows != nil {
		t.Fatalf("Rows nil=%v,%v", rows, err)
	}
	if rows, err := Rows(map[string]any{}); err != nil || len(rows) != 0 {
		t.Fatalf("Rows {} =%v,%v", rows, err)
	}
	rows, err := Rows([]any{map[string]any{"a": 1}})
	if err != nil || len(rows) != 1 {
		t.Fatalf("Rows array=%v,%v", rows, err)
	}
	if _, err := Rows([]any{"notobject"}); err == nil {
		t.Fatal("Rows bad element should error")
	}
	if _, err := Rows("str"); err == nil {
		t.Fatal("Rows non-list should error")
	}
}

type fakeDiscovery struct {
	ep  apiutil.Endpoint
	raw []byte
}

func (f *fakeDiscovery) RequestDiscovery(_ context.Context, _ apiutil.Identity, ep apiutil.Endpoint) ([]byte, error) {
	f.ep = ep
	return f.raw, nil
}

func TestSendAndRankAndData(t *testing.T) {
	id := apiutil.Identity{UserID: 5, Token: "tok", MID: "m", DFID: "d"}
	f := &fakeDiscovery{raw: []byte(`{"status":1,"error_code":0,"data":{"x":1}}`)}
	if _, err := Send(context.Background(), f, id, false, "/p", "GET", map[string]string{}, nil, "Proto"); err != nil {
		t.Fatalf("send: %v", err)
	}
	if f.ep.Origin != apiutil.OriginGateway || f.ep.Params["signature"] == "" {
		t.Fatalf("send endpoint=%+v", f.ep)
	}
	if _, err := Rank(context.Background(), f, id, 0, "/r"); err != nil {
		t.Fatalf("rank: %v", err)
	}
	if f.ep.Origin != apiutil.OriginListenService {
		t.Fatalf("rank origin=%v", f.ep.Origin)
	}
	if _, err := Rank(context.Background(), f, id, 2, "/r"); err == nil {
		t.Fatal("kind>1 should fail")
	}
	if _, err := Send(context.Background(), f, apiutil.Identity{}, false, "/p", "GET", nil, nil, "P"); err == nil {
		t.Fatal("anonymous send should fail")
	}
	data, err := Data([]byte(`{"status":1,"error_code":0,"data":{"a":1}}`))
	if err != nil {
		t.Fatalf("data: %v", err)
	}
	if m, ok := data.(map[string]any); !ok || m["a"] == nil {
		t.Fatalf("data=%v", data)
	}
	if data, _ := Data([]byte(`{"status":1,"error_code":0}`)); data != nil {
		t.Fatalf("missing data should be nil, got %v", data)
	}
	if _, err := Data([]byte(`{"status":0,"error_code":3}`)); err == nil {
		t.Fatal("business error should fail")
	}
}
