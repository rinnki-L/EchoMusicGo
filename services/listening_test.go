package services

import (
	"context"
	"encoding/json"
	"errors"
	"sync"
	"testing"
	"time"

	"probe/apierr"
	"probe/apiutil"
)

// 听歌时长账本测试：全部走 fakeClient，不碰网络。
// 采样门槛、基准/上报装配、失败处置逐项对齐上游 PlaybackTest.cpp:1000-1020。

type listeningFakeClient struct {
	mu        sync.Mutex
	steps     []listeningStep
	endpoints []apiutil.Endpoint
	modes     []apiutil.RequestMode
}

func (f *listeningFakeClient) calls() int {
	f.mu.Lock()
	defer f.mu.Unlock()
	return len(f.endpoints)
}

func (f *listeningFakeClient) modeAt(i int) apiutil.RequestMode {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.modes[i]
}

func (f *listeningFakeClient) bodyAt(i int) []byte {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.endpoints[i].Body
}

type listeningStep struct {
	raw []byte
	err error
}

func (f *listeningFakeClient) takeLocked(i int) ([]byte, error) {
	if i >= len(f.steps) {
		return nil, errors.New("unexpected extra call")
	}
	return f.steps[i].raw, f.steps[i].err
}

func (f *listeningFakeClient) RequestEndpoint(_ context.Context, _ apiutil.Identity, _ apiutil.Endpoint) ([]byte, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	i := len(f.endpoints)
	f.endpoints = append(f.endpoints, apiutil.Endpoint{})
	return f.takeLocked(i)
}

func (f *listeningFakeClient) RequestEndpointMode(_ context.Context, _ apiutil.Identity, ep apiutil.Endpoint, mode apiutil.RequestMode) ([]byte, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	i := len(f.endpoints)
	f.endpoints = append(f.endpoints, ep)
	f.modes = append(f.modes, mode)
	return f.takeLocked(i)
}

// wire 键是 d_sec（user_grade_info.rs:28），DTO 才叫 listening_seconds。
const listeningGradeRaw = `{"status":1,"error_code":0,"data":{"userid":900001,"d_sec":1000,"p_grade":11}}`

func listeningReporter(t *testing.T, steps ...listeningStep) (*ListeningReporter, *listeningFakeClient) {
	t.Helper()
	c := &listeningFakeClient{steps: steps}
	return NewListeningReporter(loginStore(t), c), c
}

func TestListeningReporterTickGating(t *testing.T) {
	cases := []struct {
		name   string
		ticks  []tick
		wantMS int64
	}{
		{"not eligible", []tick{{false, true, 1000, 1, 0}, {false, true, 2000, 1, 1000}}, 0},
		{"paused resets sample", []tick{{true, true, 1000, 1, 0}, {true, false, 2000, 1, 1000}, {true, true, 3000, 1, 2000}}, 0},
		{"first sample only", []tick{{true, true, 1000, 1, 0}}, 0},
		{"normal second", []tick{{true, true, 1000, 1, 0}, {true, true, 2000, 1, 1000}}, 1000},
		{"gap over 5s ignored", []tick{{true, true, 1000, 1, 0}, {true, true, 7000, 1, 6000}}, 0},
		{"progress too large ignored", []tick{{true, true, 1000, 1, 0}, {true, true, 5000, 1, 2000}}, 0},
		{"seek backwards ignored", []tick{{true, true, 1000, 1, 0}, {true, true, 500, 1, 2000}}, 0},
		{"slow speed counts elapsed", []tick{{true, true, 1000, 1, 0}, {true, true, 1500, 0.5, 2000}}, 1000},
		{"fast speed counts progress/rate", []tick{{true, true, 1000, 1, 0}, {true, true, 3000, 2, 2000}}, 1000},
		{"bad speed falls back to 1", []tick{{true, true, 1000, 1, 0}, {true, true, 5000, 0, 2000}}, 0},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			r, _ := listeningReporter(t)
			for _, x := range tc.ticks {
				r.tickAt(x.eligible, x.advancing, x.positionMS, x.speed, x.now)
			}
			_, pending := r.Snapshot()
			if pending != tc.wantMS {
				t.Fatalf("pending=%d，期望 %d", pending, tc.wantMS)
			}
		})
	}
}

type tick struct {
	eligible   bool
	advancing  bool
	positionMS int64
	speed      float64
	now        int64
}

func TestListeningReporterSettlesMinute(t *testing.T) {
	r, c := listeningReporter(t,
		listeningStep{raw: []byte(listeningGradeRaw)},
		listeningStep{raw: []byte(listeningGradeRaw)},
	)
	r.pendingMS = 60000
	r.writing = true
	r.lastGrade = r.clock()
	r.reportOnce()

	if c.calls() != 2 {
		t.Fatalf("应先取基准再上报，实际 %d 次请求", c.calls())
	}
	for i := 0; i < 2; i++ {
		mode := c.modeAt(i)
		if !mode.Cloud || !mode.ClearDefaults {
			t.Fatalf("等级链路应走 request_grade: %+v", mode)
		}
	}
	var body map[string]any
	if err := json.Unmarshal(c.bodyAt(1), &body); err != nil {
		t.Fatalf("上报 body: %v", err)
	}
	if body["d_sec"] != float64(1000) || body["diff_sec"] != float64(60) {
		t.Fatalf("上报参数不符（baseline 应取服务端 1000，而非本地 0）: %+v", body)
	}
	ledger, pending := r.Snapshot()
	if ledger != 1060 || pending != 0 {
		t.Fatalf("结算后 ledger=%d pending=%d，期望 1060/0", ledger, pending)
	}
}

func TestListeningReporterFailures(t *testing.T) {
	cases := []struct {
		name        string
		steps       []listeningStep
		wantCalls   int
		wantLedger  uint64
		wantPending int64
	}{
		{
			name:        "baseline transport retries once then commits",
			steps:       []listeningStep{{err: apierr.New(apierr.KindTransport, "网络请求失败")}, {raw: []byte(listeningGradeRaw)}, {raw: []byte(listeningGradeRaw)}},
			wantCalls:   3,
			wantLedger:  1060,
			wantPending: 0,
		},
		{
			name:        "write business keeps minute for next window",
			steps:       []listeningStep{{raw: []byte(listeningGradeRaw)}, {err: apierr.New(apierr.KindBusiness, "业务拒绝")}},
			wantCalls:   2,
			wantLedger:  0,
			wantPending: 60000,
		},
		{
			name:        "write transport discards uncertain minute",
			steps:       []listeningStep{{raw: []byte(listeningGradeRaw)}, {err: apierr.New(apierr.KindTransport, "超时")}},
			wantCalls:   2,
			wantLedger:  0,
			wantPending: 0,
		},
		{
			name:        "baseline business discards minute",
			steps:       []listeningStep{{err: apierr.New(apierr.KindBusiness, "业务拒绝")}},
			wantCalls:   1,
			wantLedger:  0,
			wantPending: 0,
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			r, c := listeningReporter(t, tc.steps...)
			r.pendingMS = 60000
			r.writing = true
			r.lastGrade = r.clock()
			r.reportOnce()
			// baseline 的 transport 失败会异步重试一次，等它落地再断言。
			deadline := time.Now().Add(2 * time.Second)
			for (c.calls() < tc.wantCalls || r.isWriting()) && time.Now().Before(deadline) {
				time.Sleep(time.Millisecond)
			}
			if c.calls() != tc.wantCalls {
				t.Fatalf("请求次数=%d，期望 %d", c.calls(), tc.wantCalls)
			}
			ledger, pending := r.Snapshot()
			if ledger != tc.wantLedger || pending != tc.wantPending {
				t.Fatalf("ledger=%d pending=%d，期望 %d/%d", ledger, pending, tc.wantLedger, tc.wantPending)
			}
			if r.isWriting() {
				t.Fatal("请求结束后 writing 应复位")
			}
		})
	}
}

func TestListeningReporterReset(t *testing.T) {
	r, _ := listeningReporter(t)
	r.ledger = 100
	r.pendingMS = 30000
	r.sampleMS = 10
	r.Reset()
	ledger, pending := r.Snapshot()
	if ledger != 0 || pending != 0 || r.sampleMS != -1 {
		t.Fatalf("Reset 未清零: ledger=%d pending=%d sample=%d", ledger, pending, r.sampleMS)
	}
}
