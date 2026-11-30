package user_cloud_del

import (
	"encoding/json"

	"probe/api/user_cloud"
)

// wire 是 DefaultDataEnvelope<Value>。
type wire struct {
	Status    uint32          `json:"status"`
	ErrorCode int64           `json:"error_code"`
	Data      json.RawMessage `json:"data"`
}

// CloudDeleteResult 对齐 user_cloud_del.rs:38-41：仅带配额计数确认。
type CloudDeleteResult struct {
	Counters user_cloud.CloudCounters `json:"counters"`
}
