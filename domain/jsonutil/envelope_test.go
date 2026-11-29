package jsonutil

import (
	"testing"
)

// 逐项对齐 response_properties.rs:51-93 的信封断言。
func TestEnvelopeShapesAllowMissingData(t *testing.T) {
	var wire Envelope[any]
	if err := Decode([]byte(`{"status": "1", "error_code": "0", "data": null}`), &wire); err != nil {
		t.Fatalf("数字字符串信封应可解码: %v", err)
	}
	if wire.Status != 1 || wire.ErrorCode != 0 || wire.Data != nil {
		t.Errorf("Envelope = %+v", wire)
	}

	var noData Envelope[any]
	if err := Decode([]byte(`{"status": 1, "error_code": 0}`), &noData); err != nil {
		t.Fatalf("缺 data 应允许: %v", err)
	}
	if noData.Data != nil {
		t.Errorf("缺 data 应为零值: %#v", noData.Data)
	}
	var alias DefaultDataEnvelope[any]
	if err := Decode([]byte(`{"status": 1, "error_code": 0}`), &alias); err != nil {
		t.Fatalf("DefaultDataEnvelope 别名失败: %v", err)
	}

	var ack AckEnvelope
	if err := Decode([]byte(`{"status": 1, "error_code": 0}`), &ack); err != nil {
		t.Fatalf("AckEnvelope 应成功: %v", err)
	}
	if ack.Status != 1 || ack.ErrorCode != 0 {
		t.Errorf("AckEnvelope = %+v", ack)
	}
}

func TestEnvelopeKeepsErrorKeysDistinct(t *testing.T) {
	var env Envelope[any]
	if err := Decode([]byte(`{"status":1,"errcode":0,"data":{}}`), &env); err == nil {
		t.Error("Envelope 遇到 errcode 拼写应失败")
	}
	var errEnv ErrcodeEnvelope[any]
	if err := Decode([]byte(`{"status":1,"error_code":0,"data":{}}`), &errEnv); err == nil {
		t.Error("ErrcodeEnvelope 遇到 error_code 拼写应失败")
	}
	if err := Decode([]byte(`{"status":"1","errcode":"0","data":null}`), &errEnv); err != nil {
		t.Fatalf("ErrcodeEnvelope 数字字符串应可解码: %v", err)
	}
	if errEnv.Status != 1 || errEnv.Errcode != 0 {
		t.Errorf("ErrcodeEnvelope = %+v", errEnv)
	}
}

// 不可读的 error_code 绝不能变成成功确认（response_properties.rs:85-92）。
func TestAckEnvelopeRejectsUnreadableErrorCode(t *testing.T) {
	for _, proof := range []string{
		`{"status": 1, "error_code":null}`,
		`{"status": 1, "error_code":"unknown"}`,
		`{"status": 1, "error_code":{}}`,
		`{"status": 1, "error_code":false}`,
	} {
		var ack AckEnvelope
		if err := Decode([]byte(proof), &ack); err == nil {
			t.Errorf("%s: 应失败", proof)
		}
	}
	// 缺键同样失败
	var missing AckEnvelope
	if err := Decode([]byte(`{"status": 1}`), &missing); err == nil {
		t.Error("缺 error_code 应失败")
	}
	if err := Decode([]byte(`{"error_code": 0}`), &missing); err == nil {
		t.Error("缺 status 应失败")
	}
	// 信封必须是对象
	if err := Decode([]byte(`[]`), &missing); err == nil {
		t.Error("非对象信封应失败")
	}
}

// 信封 data 走严格结构解码，T 可以是任意类型。
func TestEnvelopeDataTypedDecode(t *testing.T) {
	var env Envelope[[]string]
	if err := Decode([]byte(`{"status":1,"error_code":0,"data":{}}`), &env); err != nil {
		t.Fatalf("空对象列表应归一为空: %v", err)
	}
	if len(env.Data) != 0 {
		t.Errorf("data = %v", env.Data)
	}
	var bad Envelope[[]string]
	if err := Decode([]byte(`{"status":1,"error_code":0,"data":[{"a":1}]}`), &bad); err == nil {
		t.Error("data 坏元素应失败")
	}
}
