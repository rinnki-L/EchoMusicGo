package services

import (
	"context"
	"testing"

	"probe/api/user_preference_update"
	"probe/apierr"
	"probe/apiutil"
)

type modeFake struct {
	responses [][]byte
	endpoints []apiutil.Endpoint
	modes     []apiutil.RequestMode
}

func (f *modeFake) RequestEndpointMode(_ context.Context, _ apiutil.Identity, ep apiutil.Endpoint, mode apiutil.RequestMode) ([]byte, error) {
	f.endpoints = append(f.endpoints, ep)
	f.modes = append(f.modes, mode)
	i := len(f.endpoints) - 1
	if i >= len(f.responses) {
		return nil, apierr.New(apierr.KindInternal, "unexpected extra call")
	}
	return f.responses[i], nil
}

func TestPreferenceLoadAndUpdate(t *testing.T) {
	st := loginStore(t)
	c := &modeFake{responses: [][]byte{
		[]byte(`{"status":1,"error_code":0,"data":{"mode":"1","gender":"male"}}`),
		[]byte(`{"status":1,"error_code":0}`),
	}}
	svc := NewPreference(st, c)
	prefs, err := svc.Load(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	if prefs.RecommendationMode == nil || *prefs.RecommendationMode != "1" {
		t.Fatalf("mode=%v", prefs.RecommendationMode)
	}
	gender := "female"
	if err := svc.Update(context.Background(), user_preference_update.Query{Gender: &gender}); err != nil {
		t.Fatal(err)
	}
	if c.endpoints[0].Path != "/userpreferservice/v1/get_user_conf" {
		t.Fatalf("get path=%s", c.endpoints[0].Path)
	}
	if c.endpoints[1].Path != "/userpreferservice/v1/update_user_conf" {
		t.Fatalf("update path=%s", c.endpoints[1].Path)
	}
}

func TestPreferenceRequiresLogin(t *testing.T) {
	st := openStore(t)
	c := &modeFake{}
	_, err := NewPreference(st, c).Load(context.Background())
	if _, ok := err.(*apierr.ApiError); !ok {
		t.Fatalf("want ApiError, got %T", err)
	}
	if len(c.endpoints) != 0 {
		t.Fatal("未登录不应发请求")
	}
}
