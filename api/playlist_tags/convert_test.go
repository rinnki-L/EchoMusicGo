package playlist_tags

import (
	"testing"

	"probe/apierr"
)

func TestConvertGroupsAndChildren(t *testing.T) {
	raw := []byte(`{"status":1,"error_code":0,"data":[
		{"tag_id":"1","tag_name":"语种","parent_id":"0","sort":"10","son":[
			{"tag_id":"11","tag_name":"华语","parent_id":"1","sort":"1"},
			{"tag_id":"12","tag_name":"欧美","parent_id":"1","sort":"2"}
		]},
		{"tag_id":"2","tag_name":"主题","parent_id":"0","sort":"x","son":[]}
	]}`)
	got, err := Convert(raw)
	if err != nil {
		t.Fatal(err)
	}
	if len(got) != 2 {
		t.Fatalf("groups=%d", len(got))
	}
	first := got[0]
	if first.ID != "1" || first.Name != "语种" || first.ParentID != "0" ||
		first.Position == nil || *first.Position != 10 {
		t.Fatalf("group[0]=%+v", first)
	}
	if len(first.Children) != 2 || first.Children[0].ID != "11" ||
		first.Children[0].Position == nil || *first.Children[0].Position != 1 {
		t.Fatalf("children=%+v", first.Children)
	}
	// "x" 不是十进制 → position nil（上游 decimal().ok()）。
	if got[1].Position != nil {
		t.Fatalf("非法 sort 应 nil: %+v", got[1].Position)
	}
	if got[1].Children == nil || len(got[1].Children) != 0 {
		t.Fatalf("空 son 应为空 slice: %+v", got[1].Children)
	}
}

func TestConvertTolerantData(t *testing.T) {
	for _, raw := range []string{
		`{"status":1,"error_code":0,"data":null}`,
		`{"status":1,"error_code":0}`,
		`{"status":1,"error_code":0,"data":{}}`,
		`{"status":1,"error_code":0,"data":[]}`,
	} {
		got, err := Convert([]byte(raw))
		if err != nil {
			t.Fatalf("%s 应成功: %v", raw, err)
		}
		if len(got) != 0 {
			t.Fatalf("%s 应空列表: %+v", raw, got)
		}
	}
}

func TestConvertErrorCodes(t *testing.T) {
	if _, err := Convert([]byte(`{"status":0,"error_code":152,"data":{}}`)); err == nil ||
		err.(*apierr.ApiError).Kind != apierr.KindBusiness {
		t.Fatalf("152 应 business: %v", err)
	}
	for _, raw := range []string{
		`not json`,
		`{"status":1,"error_code":0,"data":"invalid"}`,
		`{"status":1,"error_code":0,"data":{"not":"list"}}`,
	} {
		got, err := Convert([]byte(raw))
		if err == nil || err.(*apierr.ApiError).Kind != apierr.KindDecode {
			t.Fatalf("%s 应 decode: %v (got=%+v)", raw, err, got)
		}
	}
}
