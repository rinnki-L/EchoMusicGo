// wire 字段照抄 login_device.rs:12-39。
// 文本字段上游用 response::text（不可解码 → 空串），可选数值用 response::optional
// （坏值 → nil，但数值越界是硬错误，见 domain/jsonutil）。
package login_device

type wireData struct {
	// LI 保持原始形态再逐行解码：上游 li 用 response::list，
	// null/{} → 空列表，元素严格解码。
	LI any `json:"li"`
}

type wireRow struct {
	Ver       *uint32 `json:"ver"`
	MID       string  `json:"mid"`
	MT        string  `json:"mt"`
	LoginType *int64  `json:"login_type"`
	New       *uint64 `json:"new"`
	Loc       string  `json:"loc"`
	T         *uint64 `json:"t"`
	App       string  `json:"app"`
	AppID     *uint32 `json:"appid"`
	Dev       string  `json:"dev"`
}
