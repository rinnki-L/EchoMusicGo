package user_preference_update

import "testing"

func TestFieldsOnlyChanged(t *testing.T) {
	g := "female"
	fields, err := fields(Query{Gender: &g})
	if err != nil {
		t.Fatalf("fields: %v", err)
	}
	if len(fields) != 1 || fields["gender"] != "female" {
		t.Fatalf("fields=%v", fields)
	}
}

func TestEmptyFieldsRejected(t *testing.T) {
	if _, err := fields(Query{}); err == nil {
		t.Fatal("empty patch should be rejected")
	}
}

func TestFieldsAllSix(t *testing.T) {
	vals := []string{"a", "b", "c", "d", "e", "f"}
	fields, err := fields(Query{
		RecommendationMode: &vals[0], Gender: &vals[1], Age: &vals[2],
		Languages: &vals[3], Styles: &vals[4], Recommendation: &vals[5],
	})
	if err != nil || len(fields) != 6 {
		t.Fatalf("fields=%v err=%v", fields, err)
	}
	if fields["song_lang"] != "f" || fields["mode"] != "a" {
		t.Fatalf("fields mapping=%v", fields)
	}
}

func TestConvertAck(t *testing.T) {
	ack, err := Convert([]byte(`{"status":1,"error_code":0}`))
	if err != nil || !ack.Updated {
		t.Fatalf("ack=%+v err=%v", ack, err)
	}
	if _, err := Convert([]byte(`{"status":0,"error_code":5}`)); err == nil || err.Code == nil || *err.Code != 5 {
		t.Fatalf("want business 5, got %+v", err)
	}
	if _, err := Convert([]byte(`not json`)); err == nil {
		t.Fatal("bad json should fail")
	}
}
