package preferencekit

import (
	"context"
	"testing"

	"probe/apiutil"
)

type captureMode struct {
	ep   apiutil.Endpoint
	mode apiutil.RequestMode
	raw  []byte
}

func (c *captureMode) RequestEndpointMode(_ context.Context, _ apiutil.Identity, ep apiutil.Endpoint, mode apiutil.RequestMode) ([]byte, error) {
	c.ep = ep
	c.mode = mode
	return c.raw, nil
}

func TestSendGetAndUpdatePaths(t *testing.T) {
	id := apiutil.Identity{UserID: 1, Token: "tok", MID: "m", DFID: "d", UUID: "-"}
	c := &captureMode{raw: []byte(`{"status":1,"error_code":0}`)}

	if _, err := Send(context.Background(), c, id, nil); err != nil {
		t.Fatalf("get send: %v", err)
	}
	if c.ep.Path != "/userpreferservice/v1/get_user_conf" {
		t.Fatalf("get path=%s", c.ep.Path)
	}
	if c.ep.Params["signature"] == "" {
		t.Fatal("signature param missing")
	}

	if _, err := Send(context.Background(), c, id, map[string]string{"gender": "male"}); err != nil {
		t.Fatalf("update send: %v", err)
	}
	if c.ep.Path != "/userpreferservice/v1/update_user_conf" {
		t.Fatalf("update path=%s", c.ep.Path)
	}
}

func TestSendRequiresAccount(t *testing.T) {
	c := &captureMode{}
	if _, err := Send(context.Background(), c, apiutil.Identity{}, nil); err == nil {
		t.Fatal("anonymous should be authentication error")
	}
}
