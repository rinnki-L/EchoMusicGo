package services

import (
	"context"
	"testing"
	"time"

	"probe/apierr"
	"probe/store"
)

func renewalStore(t *testing.T, savedAt uint64) *store.Store {
	t.Helper()
	st := openStore(t)
	if err := st.Write(store.CredentialsFile, store.Credentials{UserID: 900001, Token: "TOK", SavedAtUnix: savedAt}, true); err != nil {
		t.Fatal(err)
	}
	return st
}

func TestRenewalNextDelayBeforeDue(t *testing.T) {
	base := time.Unix(1_700_000_000, 0)
	st := renewalStore(t, uint64(base.Unix()))
	r := NewRenewal(NewAuth(st, &fakeClient{}), st)
	r.SetClock(func() time.Time { return base.Add(1 * time.Hour) })
	r.SetInterval(4*time.Hour, time.Minute, time.Hour)
	if got := r.NextDelay(); got != 3*time.Hour {
		t.Fatalf("next=%v, want 3h", got)
	}
}

func TestRenewalOverdueImmediateRestartRecovery(t *testing.T) {
	base := time.Unix(1_700_000_000, 0)
	st := renewalStore(t, uint64(base.Unix()))
	r := NewRenewal(NewAuth(st, &fakeClient{}), st)
	r.SetClock(func() time.Time { return base.Add(5 * time.Hour) })
	r.SetInterval(4*time.Hour, time.Minute, time.Hour)
	if got := r.NextDelay(); got != 0 {
		t.Fatalf("overdue next=%v, want 0", got)
	}
}

func TestRenewalBackoffDoubles(t *testing.T) {
	base := time.Unix(1_700_000_000, 0)
	st := renewalStore(t, uint64(base.Unix()))
	r := NewRenewal(NewAuth(st, &fakeClient{}), st)
	r.SetClock(func() time.Time { return base })
	r.SetInterval(time.Hour, time.Minute, time.Hour)
	r.SetRefresh(func(context.Context) error { return apierr.New(apierr.KindTransport, "网络请求失败") })

	if err := r.Tick(context.Background()); err == nil {
		t.Fatal("expected failure")
	}
	if got := r.NextDelay(); got != time.Minute {
		t.Fatalf("after 1 fail next=%v, want 1m", got)
	}
	_ = r.Tick(context.Background())
	if got := r.NextDelay(); got != 2*time.Minute {
		t.Fatalf("after 2 fails next=%v, want 2m", got)
	}
}

func TestRenewalSuccessResetsBackoff(t *testing.T) {
	base := time.Unix(1_700_000_000, 0)
	st := renewalStore(t, uint64(base.Unix()))
	r := NewRenewal(NewAuth(st, &fakeClient{}), st)
	r.SetClock(func() time.Time { return base })
	r.SetInterval(4*time.Hour, time.Minute, time.Hour)
	r.SetRefresh(func(context.Context) error { return nil })

	if err := r.Tick(context.Background()); err != nil {
		t.Fatal(err)
	}
	last, _, failures, next := r.Status()
	if failures != 0 || last.IsZero() {
		t.Fatalf("status failures=%d last=%v", failures, last)
	}
	if next != 4*time.Hour {
		t.Fatalf("next=%v, want 4h", next)
	}
}

func TestRenewalLoggedOutPolls(t *testing.T) {
	st := openStore(t)
	r := NewRenewal(NewAuth(st, &fakeClient{}), st)
	if got := r.NextDelay(); got != loggedOutPollInterval {
		t.Fatalf("logged out next=%v", got)
	}
	if err := r.Tick(context.Background()); err != nil {
		t.Fatalf("logged out tick should be nil, got %v", err)
	}
}
