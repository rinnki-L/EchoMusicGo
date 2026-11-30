package song_barrage_send

import (
	"errors"
	"testing"

	"probe/apierr"
)

func TestConvertOnlyReportsAcceptance(t *testing.T) {
	ack, err := Convert([]byte(`{"status":1,"err_code":0}`))
	if err != nil || !ack.Accepted {
		t.Fatalf("ack=%+v err=%v", ack, err)
	}
	_, err = Convert([]byte(`{"status":1,"err_code":401}`))
	var apiErr *apierr.ApiError
	if !errors.As(err, &apiErr) || apiErr.Kind != apierr.KindBusiness || apiErr.Code == nil || *apiErr.Code != 401 {
		t.Fatalf("err=%+v", err)
	}
}
