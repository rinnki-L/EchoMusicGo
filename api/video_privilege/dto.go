package video_privilege

// Row 对齐 video_privilege.rs:20-36。relate_goods 递归同构；extension 保留未知键。
type Row struct {
	Hash        string         `json:"hash"`
	Name        string         `json:"name"`
	SingerName  string         `json:"singer_name"`
	ID          *uint64        `json:"id"`
	Privilege   *uint32        `json:"privilege"`
	Status      *uint32        `json:"status"`
	Level       *uint32        `json:"level"`
	PayType     *uint32        `json:"pay_type"`
	RelateGoods []Row          `json:"relate_goods"`
	Extension   map[string]any `json:"extension"`
}
