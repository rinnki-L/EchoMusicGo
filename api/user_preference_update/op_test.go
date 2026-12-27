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
