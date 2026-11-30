package discovery_card_tag

import "testing"

func TestConvertUsesFixedCardID(t *testing.T) {
	card, err := Convert([]byte(`{"status":1,"error_code":0,"data":{"tag_list":[],"song_list":[]}}`))
	if err != nil {
		t.Fatal(err)
	}
	if card.ID != fixedCardID {
		t.Fatalf("id=%d，期望 %d", card.ID, fixedCardID)
	}
}
