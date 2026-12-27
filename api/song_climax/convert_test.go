package song_climax

import (
	"testing"

	"probe/apierr"
)

func TestConvertSuccess(t *testing.T) {
	raw := []byte(`{"status":1,"error_code":0,"data":[
		{"start_time":"1000","end_time":2000,"hash":"abc"},
		{"start_time":3000}
	]}`)
	got, err := Convert(raw)
	if err != nil {
		t.Fatal(err)
	}
	if len(got) != 2 {
		t.Fatalf("段数=%d", len(got))
	}
	if got[0].StartMS == nil || *got[0].StartMS != 1000 || got[0].EndMS == nil || *got[0].EndMS != 2000 ||
		got[0].Hash == nil || *got[0].Hash != "abc" {
		t.Fatalf("首段不符: %+v", got[0])
	}
	if got[1].StartMS == nil || *got[1].StartMS != 3000 || got[1].EndMS != nil || got[1].Hash != nil {
		t.Fatalf("次段不符: %+v", got[1])
	}
}

func TestConvertUnknownHashEmpty(t *testing.T) {
	got, err := Convert([]byte(`{"status":1,"error_code":0,"data":[{}]}`))
	if err != nil {
		t.Fatal(err)
	}
	if len(got) != 0 {
		t.Fatalf("空对象应被过滤: %+v", got)
	}
}

func TestConvertEmptyAndNull(t *testing.T) {
	for _, raw := range []string{
		`{"status":1,"error_code":0,"data":[]}`,
		`{"status":1,"error_code":0,"data":null}`,
		`{"status":1,"error_code":0}`,
	} {
		got, err := Convert([]byte(raw))
		if err != nil || len(got) != 0 {
			t.Fatalf("%s -> %+v,%v", raw, got, err)
		}
	}
}

func TestConvertStatusOneIgnoresErrorCode(t *testing.T) {
	got, err := Convert([]byte(`{"status":1,"error_code":5,"data":[{"start_time":1}]}`))
	if err != nil || len(got) != 1 {
		t.Fatalf("status==1 应成功: %+v %v", got, err)
	}
}

func TestConvertBusinessAndDecode(t *testing.T) {
	if _, err := Convert([]byte(`{"status":0,"error_code":20010,"data":[]}`)); err == nil {
		t.Fatal("status!=1 应 business")
	}
	apiErr, ok := errAsApi(t, Convert, []byte(`{"status":0,"error_code":20010,"data":[]}`))
	if !ok || apiErr.Kind != apierr.KindBusiness || apiErr.Code == nil || *apiErr.Code != 20010 {
		t.Fatalf("应 business(20010): %v", apiErr)
	}
	if _, err := Convert([]byte("not json")); err == nil {
		t.Fatal("坏 JSON 应 decode")
	}
}

func TestMillisecondsForms(t *testing.T) {
	cases := []struct {
		raw  string
		want uint64
		ok   bool
	}{
		{`"1234"`, 1234, true},
		{`"+1234"`, 1234, true},
		{`1234`, 1234, true},
		{`2.8162962909184e+14`, 281629629091840, true},
		{`"1e3"`, 0, false}, // 字符串不做科学计数法
		{`"abc"`, 0, false},
		{`null`, 0, false},
	}
	for _, c := range cases {
		got := milliseconds([]byte(c.raw))
		if c.ok {
			if got == nil || *got != c.want {
				t.Errorf("milliseconds(%s)=%v，期望 %d", c.raw, got, c.want)
			}
		} else if got != nil {
			t.Errorf("milliseconds(%s) 应 nil，得 %v", c.raw, *got)
		}
	}
	if milliseconds(nil) != nil {
		t.Fatal("nil raw 应 nil")
	}
}

func errAsApi(t *testing.T, fn func([]byte) ([]ClimaxSegment, error), raw []byte) (*apierr.ApiError, bool) {
	t.Helper()
	_, err := fn(raw)
	e, ok := err.(*apierr.ApiError)
	return e, ok
}
