package user_batch_union_vipinfo

import (
	"encoding/json"
	"testing"
)

func TestConvertNewFields(t *testing.T) {
	got, err := Convert([]byte(successRaw))
	if err != nil {
		t.Fatalf("Convert: %v", err)
	}
	if len(got) != 1 || got[0].Products[0].Business != "concept" || got[0].Products[0].Product != "svip" {
		t.Fatalf("新版 business/product 字段不符: %+v", got)
	}
	p := got[0].Products[0]
	if p.ActiveCode == nil || *p.ActiveCode != 1 || p.Active == nil || !*p.Active {
		t.Fatalf("active 映射不符: %+v", p)
	}
	if p.PaidCode == nil || *p.PaidCode != 1 || p.Paid == nil || !*p.Paid {
		t.Fatalf("paid 映射不符: %+v", p)
	}
	if p.YearCode == nil || *p.YearCode != 0 {
		t.Fatalf("year_code 映射不符: %+v", p)
	}
}

func TestConvertUnknownPaidCodeKeepsCodeOnly(t *testing.T) {
	raw := []byte(`{"status":1,"error_code":0,"data":{"busi_vip":{"1":[{"busi_type":"concept","product_type":"tvip","is_vip":1,"is_paid_vip":99,"paid_vip_expire_time":"2028-01-01"}]}}}`)
	got, err := Convert(raw)
	if err != nil {
		t.Fatalf("Convert: %v", err)
	}
	p := got[0].Products[0]
	if p.Paid != nil {
		t.Fatalf("未知付费码 99 应使 paid=nil，实际 %v", *p.Paid)
	}
	if p.PaidCode == nil || *p.PaidCode != 99 {
		t.Fatalf("paid_code 应保留原码 99: %+v", p.PaidCode)
	}
	if _, ok := p.Extension["paid_vip_expire_time"]; !ok {
		t.Fatal("未知字段应进 extension")
	}
}

func TestConvertSparseFields(t *testing.T) {
	raw := []byte(`{"status":1,"error_code":0,"data":{"busi_vip":{"2":[{"product_type":""},{"busi_type":null,"is_paid_vip":null}]}}}`)
	got, err := Convert(raw)
	if err != nil {
		t.Fatalf("Convert: %v", err)
	}
	if len(got) != 1 || len(got[0].Products) != 2 {
		t.Fatalf("行数不符: %+v", got)
	}
	first := got[0].Products[0]
	if first.Business != "" || first.Active != nil || first.Paid != nil || first.YearCode != nil {
		t.Fatalf("缺键应留零值/nil: %+v", first)
	}
	if _, ok := got[0].Products[1].Extension["busi_type"]; ok {
		t.Fatal("已知键不应进 extension")
	}
}

func TestConvertBusinessError(t *testing.T) {
	cases := []struct {
		name string
		raw  string
	}{
		{"business", `{"status":0,"error_code":35005,"data":{}}`},
		{"login expired", `{"status":0,"error_code":20018,"data":{}}`},
		{"bad envelope", `{"error_code":0,"data":{}}`},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if _, err := Convert([]byte(tc.raw)); err == nil {
				t.Fatal("应报错")
			}
		})
	}
}

func TestConvertKeepsNumberShapeInExtension(t *testing.T) {
	raw := []byte(`{"status":1,"error_code":0,"data":{"busi_vip":{"1":[{"busi_type":"concept","future":12345678901234567890}]}}}`)
	got, err := Convert([]byte(raw))
	if err != nil {
		t.Fatalf("Convert: %v", err)
	}
	v, ok := got[0].Products[0].Extension["future"]
	if !ok {
		t.Fatal("future 未保留")
	}
	var probe json.RawMessage = v
	if len(probe) == 0 {
		t.Fatal("extension 值为空")
	}
}
