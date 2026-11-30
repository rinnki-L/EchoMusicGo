// Package get_verify_info 对应上游
// crates/echo-api/src/module/get_verify_info.rs，实现验证配置端点。
// wire 字段照抄上游响应，容错交给 jsonutil。
package get_verify_info

// 信封用 jsonutil.Envelope[any]（对齐 get_verify_info.rs:14 Wire）。

// wireConfiguration 对齐 get_verify_info.rs:15-41。
// show/verify_info/extinfo 是 provider 扩展数据，按对象保留；
// partnerid_map 的值是有符号整数（如 -1）。
type wireConfiguration struct {
	Show         map[string]any   `json:"show"`
	VerifyInfo   map[string]any   `json:"verify_info"`
	ExtInfo      map[string]any   `json:"extinfo"`
	VTypeList    []uint32         `json:"v_type_list"`
	PartnerIDMap map[string]int64 `json:"partnerid_map"`
	SessionID    *string          `json:"sessionid"`
	TxAppID      string           `json:"txappid"`
	URL          string           `json:"url"`
	Business     *uint64          `json:"business"`
	VType        uint32           `json:"v_type"`
	VDE          *uint32          `json:"vde"`
}
