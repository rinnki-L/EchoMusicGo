package blacklist_list

import (
	"context"
	"encoding/json"
	"net/http"

	"probe/api/socialkit"
	"probe/apierr"
	"probe/apiutil"
)

// SendClient 是黑名单编辑/读取的最小传输面（apiutil.Client 天然满足）。
type SendClient interface {
	RequestEndpoint(ctx context.Context, id apiutil.Identity, ep apiutil.Endpoint) ([]byte, error)
}

// Send 对齐上游 util/blacklist_protocol.rs:17-45：relation-user 协议 + RSA
// portrait + KG-TID=473。edit=true 走 /v1/edit_list_items，否则 /v2/get_list_items。
// 供本包与 api/blacklist 共用，避免协议副本。
func Send(ctx context.Context, client SendClient, id apiutil.Identity, label Label, body map[string]any, edit bool, now uint64) ([]byte, error) {
	if apiErr := socialkit.RequireAccount(id); apiErr != nil {
		return nil, apiErr
	}
	p, err := socialkit.Portrait(id.Token, now)
	if err != nil {
		return nil, err
	}
	body["userid"] = id.UserID
	body["label"] = label.Name()
	body["source"] = label.Source()
	body["p"] = p
	payload, err := json.Marshal(body)
	if err != nil {
		return nil, apierr.Encoding()
	}
	path := "/v2/get_list_items"
	if edit {
		path = "/v1/edit_list_items"
	}
	return client.RequestEndpoint(ctx, id, apiutil.Endpoint{
		Origin:  apiutil.OriginRelationUser,
		Path:    path,
		Method:  http.MethodPost,
		Params:  map[string]string{},
		Body:    payload,
		Headers: map[string]string{"KG-TID": "473", "Content-Type": "application/json"},
	})
}
