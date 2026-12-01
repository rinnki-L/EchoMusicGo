// wire 字段照抄上游 6635fda 版 user_batch_union_vipinfo.rs:13-41。
// 注意：wire 里仍是 busi_type/is_paid_vip 等协议键，DTO 才换成新版语义字段。
package user_batch_union_vipinfo

// wireData 对齐上游 Data：busi_vip 是 user_id → Vec<Product> 的映射。
type wireData struct {
	BusiVIP map[string][]wireProduct `json:"busi_vip"`
}

// wireProduct 对齐上游 Product。optional 用指针承接 null/缺键/坏值（不连坐整行）。
type wireProduct struct {
	BusiType    string  `json:"busi_type"`
	ProductType string  `json:"product_type"`
	IsVIP       *uint32 `json:"is_vip"`
	IsPaidVIP   *uint32 `json:"is_paid_vip"`
	YType       *uint32 `json:"y_type"`
}

var productKnownKeys = []string{"busi_type", "product_type", "is_vip", "is_paid_vip", "y_type"}
