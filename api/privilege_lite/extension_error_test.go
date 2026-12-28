package privilege_lite

import (
	"encoding/json"
	"testing"

	"probe/apierr"
)

// TestPresentationExtensionEmptyMap 对齐上游 PresentationExtension 的 BTreeMap
// 序列化：无未建模键时是 {}，不是 null。
func TestPresentationExtensionEmptyMap(t *testing.T) {
	raw := []byte(`{"status":1,"error_code":0,"data":[{"hash":"h","trans_param":"not-object"}]}`)
	got, err := Convert(raw)
	if err != nil {
		t.Fatal(err)
	}
	if len(got) != 1 {
		t.Fatalf("资源数=%d", len(got))
	}
	if got[0].PresentationExtension == nil {
		t.Fatal("PresentationExtension 应为空 map，不能为 nil")
	}
	if len(got[0].PresentationExtension) != 0 {
		t.Fatalf("PresentationExtension 应为空: %v", got[0].PresentationExtension)
	}
	b, err := json.Marshal(got[0])
	if err != nil {
		t.Fatal(err)
	}
	var decoded map[string]json.RawMessage
	if err := json.Unmarshal(b, &decoded); err != nil {
		t.Fatal(err)
	}
	if string(decoded["presentation_extension"]) != "{}" {
		t.Fatalf("presentation_extension 应序列化为 {}，得 %s", decoded["presentation_extension"])
	}
}

// TestConvertBadRelateGoodsIsDecodeError 对齐上游 Vec<Variant> 的 list：坏元素
// 会使整条 Resource 解码失败，不能被静默吞成零值。
func TestConvertBadRelateGoodsIsDecodeError(t *testing.T) {
	raw := []byte(`{"status":1,"error_code":0,"data":[
		{"hash":"h","relate_goods":[123]}]}`)
	_, err := Convert(raw)
	apiErr, ok := err.(*apierr.ApiError)
	if !ok || apiErr.Kind != apierr.KindDecode {
		t.Fatalf("relate_goods 坏元素应为 decode 错误，得 %T %v", err, err)
	}
}
