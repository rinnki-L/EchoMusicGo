package discovery_card_single

import "testing"

func TestConvertDelegatesWithRequestedID(t *testing.T) {
	card, err := Convert([]byte(`{"status":1,"error_code":0,"data":{"song_list":[]}}`), 3001)
	if err != nil {
		t.Fatal(err)
	}
	if card.ID != 3001 {
		t.Fatalf("id=%d", card.ID)
	}
}
