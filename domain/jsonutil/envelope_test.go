package jsonutil

import (
	"encoding/json"
	"testing"
)

type envelopeData struct {
	ID   string `json:"id"`
	Name string `json:"name"`
}

// 防的回归：信封把缺 status/error_code、null 或错误类型当成功，导致业务失败被吞。
func TestEnvelopeSuccessAndDefaults(t *testing.T) {
	var env Envelope[envelopeData]
	if err := env.UnmarshalJSON([]byte(`{"status":1,"error_code":0,"data":{"id":"7","name":"x"}}`)); err != nil {
		t.Fatal(err)
	}
	if env.Status != 1 || env.ErrorCode != 0 || env.Data.ID != "7" || env.Data.Name != "x" {
		t.Fatalf("env=%+v", env)
	}

	var noData Envelope[envelopeData]
	if err := noData.UnmarshalJSON([]byte(`{"status":1,"error_code":0}`)); err != nil {
		t.Fatal(err)
	}
	if noData.Data != (envelopeData{}) {
		t.Fatalf("缺 data 应零值: %+v", noData.Data)
	}

	var nullData Envelope[envelopeData]
	if err := nullData.UnmarshalJSON([]byte(`{"status":1,"error_code":0,"data":null}`)); err != nil {
		t.Fatal(err)
	}
	if nullData.Data != (envelopeData{}) {
		t.Fatalf("data:null 应零值: %+v", nullData.Data)
	}
}

// 防的回归：信封标量字段缺失/类型错误被静默当成 0（上游 scalar 是硬失败）。
func TestEnvelopeRejectsBadScalars(t *testing.T) {
	for _, raw := range []string{
		`{"error_code":0}`,
		`{"status":null,"error_code":0}`,
		`{"status":"unknown","error_code":0}`,
		`{"status":1}`,
		`{"status":1,"error_code":"x"}`,
		`{"status":1,"error_code":0,"data":[]}`,
		`[]`,
	} {
		var env Envelope[envelopeData]
		if err := env.UnmarshalJSON([]byte(raw)); err == nil {
			t.Errorf("Envelope 应拒绝 %s", raw)
		}
	}
}

// 防的回归：errcode 拼写/ack 信封走错键名，或 Ack 缺字段仍成功。
func TestErrcodeAndAckEnvelopes(t *testing.T) {
	var env ErrcodeEnvelope[envelopeData]
	if err := env.UnmarshalJSON([]byte(`{"status":1,"errcode":0,"data":{"id":"1"}}`)); err != nil {
		t.Fatal(err)
	}
	if env.Errcode != 0 || env.Data.ID != "1" {
		t.Fatalf("env=%+v", env)
	}
	if err := env.UnmarshalJSON([]byte(`{"status":1,"error_code":0}`)); err == nil {
		t.Fatal("ErrcodeEnvelope 不应接受 error_code")
	}

	var ack AckEnvelope
	if err := ack.UnmarshalJSON([]byte(`{"status":1,"error_code":0}`)); err != nil {
		t.Fatal(err)
	}
	if ack.Status != 1 || ack.ErrorCode != 0 {
		t.Fatalf("ack=%+v", ack)
	}
	if err := ack.UnmarshalJSON([]byte(`{"status":1}`)); err == nil {
		t.Fatal("Ack 缺 error_code 应失败")
	}
}

// 防的回归：DropConsumedKeys 误删未消费键，或路径下钻越过容器导致 panic。
func TestDropConsumedKeys(t *testing.T) {
	raw, err := Parse([]byte(`{"a":{"trans":{"x":1,"keep":2},"other":3},"keep":4}`))
	if err != nil {
		t.Fatal(err)
	}
	DropConsumedKeys(raw, "a.trans", "x", "missing")
	obj := raw.(map[string]any)
	trans := obj["a"].(map[string]any)["trans"].(map[string]any)
	if _, ok := trans["x"]; ok {
		t.Fatal("x 应被删除")
	}
	if n, ok := trans["keep"].(json.Number); !ok || n.String() != "2" {
		t.Fatalf("未指定键被误删: %v", trans)
	}
	if n, ok := obj["keep"].(json.Number); !ok || n.String() != "4" {
		t.Fatal("根级键被误删")
	}
	// 缺失路径/非对象均应为 no-op，不 panic。
	DropConsumedKeys(raw, "missing.path", "x")
	DropConsumedKeys("not-object", "a", "x")
}
