package get_verify_info

import (
	"strings"

	"probe/apierr"
	"probe/domain"
	"probe/domain/jsonutil"
)

// Convert 是纯函数：对齐 get_verify_info.rs:42-92。
// provider 由 v_type 映射，url 前缀 KGCodeTX| 也可判为 tencent；
// vendor 从 url 前缀大写映射。复用 domain.VerificationConfiguration（不改 domain/）。
func Convert(raw []byte) (*domain.VerificationConfiguration, *apierr.ApiError) {
	var env jsonutil.Envelope[any]
	if err := jsonutil.Decode(raw, &env); err != nil {
		return nil, apierr.Decode()
	}
	if failure := apierr.Success(env.Status, env.ErrorCode); failure != nil {
		return nil, failure
	}
	var data wireConfiguration
	if err := jsonutil.FromValue(env.Data, &data); err != nil {
		return nil, apierr.Decode()
	}

	provider := "unsupported"
	switch data.VType {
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
	if i := strings.Index(data.URL, "|"); i >= 0 {
		switch strings.ToUpper(strings.TrimSpace(data.URL[:i])) {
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
	if msg, ok := data.Show["msg"].(string); ok {
		displayMessage = msg
	}
	if data.VTypeList == nil {
		data.VTypeList = []uint32{}
	}
	if data.PartnerIDMap == nil {
		data.PartnerIDMap = map[string]int64{}
	}

	return &domain.VerificationConfiguration{
		Provider:         provider,
		Vendor:           vendor,
		AppID:            data.TxAppID,
		DisplayMessage:   displayMessage,
		VerificationType: data.VType,
		AvailableTypes:   data.VTypeList,
		BusinessID:       data.Business,
		SessionID:        data.SessionID,
		PartnerStatus:    data.PartnerIDMap,
		ProtocolFlag:     data.VDE,
	}, nil
}
