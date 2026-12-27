package get_verify_info

import (
	"encoding/json"
	"strings"

	"probe/apierr"
	"probe/domain"
	"probe/domain/jsonutil"
)

// wireConfiguration 对齐 module/get_verify_info.rs:17-55 的 WireConfiguration。
// show/verify_info/extinfo 保留原始 map（仅 show.msg 用于界面文案），其余字段
// 按上游 scalar/optional/list/map 语义解码。
type wireConfiguration struct {
	Show         map[string]any   `json:"show"`
	VerifyInfo   map[string]any   `json:"verify_info"`
	Extinfo      map[string]any   `json:"extinfo"`
	VTypeList    []uint32         `json:"v_type_list"`
	PartnerIDMap map[string]int64 `json:"partnerid_map"`
	SessionID    *string          `json:"sessionid"`
	TxAppID      string           `json:"txappid"`
	URL          string           `json:"url"`
	Business     *uint64          `json:"business"`
	VType        *uint32          `json:"v_type"`
	VDE          *uint32          `json:"vde"`
}

// Convert 是纯函数：对齐 module/get_verify_info.rs:57-81。
func Convert(raw []byte) (*domain.VerificationConfiguration, error) {
	var env jsonutil.Envelope[json.RawMessage]
	if err := jsonutil.Decode(raw, &env); err != nil {
		return nil, apierr.Decode()
	}
	if failure := apierr.Success(env.Status, env.ErrorCode); failure != nil {
		return nil, failure
	}
	var data wireConfiguration
	if err := jsonutil.Decode(env.Data, &data); err != nil {
		return nil, apierr.Decode()
	}
	if data.VType == nil {
		return nil, apierr.Decode()
	}
	vType := *data.VType
	provider := "unsupported"
	switch vType {
	case 32:
		provider = "sms"
	case 34:
		provider = "real_name"
	case 36:
		provider = "bind_phone"
	case 38:
		provider = "login"
	case 51:
		provider = "account_risk"
	default:
		if strings.HasPrefix(data.URL, "KGCodeTX|") {
			provider = "tencent"
		}
	}
	vendor := "UNKNOWN"
	if prefix, _, ok := strings.Cut(strings.TrimSpace(data.URL), "|"); ok {
		switch strings.ToUpper(prefix) {
		case "KGCODETX":
			vendor = "TX"
		case "KGCODEGT":
			vendor = "GT"
		case "KGCODEKG":
			vendor = "KG"
		case "KGCODEKG2":
			vendor = "KG2"
		case "KGCODESM":
			vendor = "SM"
		case "KGCODEYD":
			vendor = "YD"
		}
	}
	displayMessage := ""
	if value, ok := data.Show["msg"].(string); ok {
		displayMessage = value
	}
	available := data.VTypeList
	if available == nil {
		available = []uint32{}
	}
	partner := data.PartnerIDMap
	if partner == nil {
		partner = map[string]int64{}
	}
	return &domain.VerificationConfiguration{
		Provider:         provider,
		Vendor:           vendor,
		DisplayMessage:   displayMessage,
		AppID:            data.TxAppID,
		VerificationType: vType,
		AvailableTypes:   available,
		BusinessID:       data.Business,
		SessionID:        data.SessionID,
		PartnerStatus:    partner,
		ProtocolFlag:     data.VDE,
	}, nil
}
