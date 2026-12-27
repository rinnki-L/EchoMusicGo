package mv_collect

import (
	"probe/api/videokit"
	"probe/apierr"
)

// Ack 对齐 mv_collect.rs:26-29。
type Ack struct {
	Accepted bool `json:"accepted"`
}

// Convert 是纯函数：对齐 mv_collect.rs:30-36。业务成功即视为已接受。
func Convert(raw []byte) (*Ack, error) {
	status, code, _, apiErr := videokit.DecodeEnvelope(raw)
	if apiErr != nil {
		return nil, apiErr
	}
	if failure := apierr.Success(status, code); failure != nil {
		return nil, failure
	}
	return &Ack{Accepted: true}, nil
}
