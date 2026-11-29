// Package search_hot 对应上游 crates/echo-api/src/module/search_hot.rs（热搜 Tab）。
package search_hot

// wireEnvelope 对齐 search_hot.rs:9 的 ErrcodeEnvelope<Value>。
type wireEnvelope struct {
	Status  uint32 `json:"status"`
	Errcode int64  `json:"errcode"`
	Data    any    `json:"data"`
}

// wireData 对齐 search_hot.rs:11-14（list 宽容）。
type wireData struct {
	List []wireGroup `json:"list"`
}

type wireGroup struct {
	Name     string     `json:"name"`
	Keywords []wireWord `json:"keywords"`
}

type wireWord struct {
	Keyword string  `json:"keyword"`
	Reason  string  `json:"reason"`
	Kind    *uint32 `json:"type"`
	Icon    *uint32 `json:"icon"`
	JumpURL string  `json:"jumpurl"`
	JSONURL string  `json:"json_url"`
}
