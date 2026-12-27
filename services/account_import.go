package services

// 账号「粘贴导入」：从显式粘贴的文本里解析 userId + token（可选昵称/头像/
// 刷新凭证/过期时间）。对齐上游 b46fd2f services/account/AccountImport.cpp：
//   - 支持 JSON 对象（含 userinfo/user_info/profile/data/info/account/extends/
//     detail 等嵌套与常见别名）；
//   - 支持 `key=value;...` 的 Authorization/Cookie 头（可带前缀）；
//   - 只导入账号状态，忽略设备字段；
//   - JSON 数字只接受可安全往返的整数；文本 userId 取前导十进制数字。
//
// 这是「实验性」入口：解析宽松、容错别名多，UI 需标注实验性并提示风险。

import (
	"encoding/json"
	"math"
	"strconv"
	"strings"

	"probe/apierr"
	"probe/store"
)

const accountImportMaxSafeInteger = int64(9007199254740991)

// AccountImport 是解析出的账号导入结果。Token 不进入任何日志或错误文本。
type AccountImport struct {
	UserID               uint64
	Token                string
	RefreshCredential    string
	Nickname             string
	AvatarURL            string
	ExpiresAtSeconds     int64
	HasRefreshCredential bool
	HasNickname          bool
	HasAvatarURL         bool
	HasExpiresAtSeconds  bool
}

// accountImportIncompleteError 是 JSON 与头两种导入共用的不完整提示。
func accountImportIncompleteError() error {
	return apierr.New(apierr.KindInput, "导入信息不完整，需包含有效的 userid 与 token")
}

// ParseAccountImport 解析粘贴文本。文本为空、JSON 非法或缺少 userId/token 时
// 返回带用户可见原因的 *ApiError（不含 token）。
func ParseAccountImport(text string) (AccountImport, error) {
	var result AccountImport
	raw := text
	if strings.HasPrefix(raw, "\ufeff") {
		raw = strings.TrimPrefix(raw, "\ufeff")
	}
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return result, apierr.New(apierr.KindInput, "请先粘贴要导入的用户信息")
	}
	if strings.HasPrefix(raw, "{") {
		if err := parseJSONImport(raw, &result); err != nil {
			return result, err
		}
		return result, nil
	}
	if err := parseHeaderImport(raw, &result); err != nil {
		return result, err
	}
	return result, nil
}

// ImportAccount 解析粘贴文本并落盘为当前账号（有账号表则登记+切为 active）。
// 返回解析结果供 UI 展示；不触发任何网络请求。
func (a *AuthService) ImportAccount(text string) (AccountImport, error) {
	if a == nil || a.st == nil {
		return AccountImport{}, apierr.New(apierr.KindInput, "缺少存储")
	}
	parsed, err := ParseAccountImport(text)
	if err != nil {
		return AccountImport{}, err
	}
	creds := store.Credentials{
		UserID:            parsed.UserID,
		Token:             parsed.Token,
		RefreshCredential: parsed.RefreshCredential,
		Nickname:          parsed.Nickname,
		AvatarURL:         parsed.AvatarURL,
	}
	if err := a.save(creds); err != nil {
		return AccountImport{}, err
	}
	return parsed, nil
}

type jsonRecord map[string]json.RawMessage

func objectAt(record jsonRecord, key string) jsonRecord {
	raw, ok := record[key]
	if !ok {
		return nil
	}
	var m jsonRecord
	if json.Unmarshal(raw, &m) == nil {
		return m
	}
	return nil
}

func nonEmptyRecord(record jsonRecord) bool { return len(record) > 0 }

// jsonStringValue 取字符串或可安全往返的非负整数（对齐 stringValue）。
func jsonStringValue(raw json.RawMessage) string {
	if len(raw) == 0 {
		return ""
	}
	var s string
	if json.Unmarshal(raw, &s) == nil {
		return strings.TrimSpace(s)
	}
	var f float64
	if json.Unmarshal(raw, &f) == nil {
		if !math.IsInf(f, 0) && !math.IsNaN(f) && f >= 0 && f <= float64(accountImportMaxSafeInteger) && f == math.Trunc(f) {
			return strconv.FormatInt(int64(f), 10)
		}
	}
	return ""
}

// jsonPresent 判断值是否存在且非空（对齐 isPresent）。
func jsonPresent(raw json.RawMessage) bool {
	if len(raw) == 0 {
		return false
	}
	var s string
	if json.Unmarshal(raw, &s) == nil {
		return s != ""
	}
	var v any
	if json.Unmarshal(raw, &v) != nil {
		return false
	}
	return v != nil
}

// pickValue 按优先级返回第一个「存在且非空」的值。
func pickValue(candidates ...json.RawMessage) json.RawMessage {
	for _, c := range candidates {
		if jsonPresent(c) {
			return c
		}
	}
	return nil
}

func jsonStringRaw(s string) json.RawMessage {
	if s == "" {
		return nil
	}
	b, _ := json.Marshal(s)
	return b
}

// parsePositiveIntString 取前导十进制数字并校验为正的安全整数（对齐
// parsePositiveInt(QString)）。
func parsePositiveIntString(raw string) (int64, bool) {
	s := strings.TrimSpace(raw)
	end := 0
	for end < len(s) && s[end] >= '0' && s[end] <= '9' {
		end++
	}
	if end == 0 {
		return 0, false
	}
	n, err := strconv.ParseInt(s[:end], 10, 64)
	if err != nil || n <= 0 || n > accountImportMaxSafeInteger {
		return 0, false
	}
	return n, true
}

// parsePositiveIntRaw 从 JSON 数值或文本里取正整数。
func parsePositiveIntRaw(raw json.RawMessage) (int64, bool) {
	if len(raw) == 0 {
		return 0, false
	}
	var s string
	if json.Unmarshal(raw, &s) == nil {
		return parsePositiveIntString(s)
	}
	var f float64
	if json.Unmarshal(raw, &f) == nil {
		if !math.IsInf(f, 0) && !math.IsNaN(f) && f > 0 && f <= float64(accountImportMaxSafeInteger) && f == math.Trunc(f) {
			return int64(f), true
		}
	}
	return 0, false
}

func parseJSONImport(raw string, result *AccountImport) error {
	var record jsonRecord
	if err := json.Unmarshal([]byte(raw), &record); err != nil {
		return apierr.New(apierr.KindInput, "JSON 格式不正确，请检查后重试")
	}
	if record == nil {
		return apierr.New(apierr.KindInput, "导入内容需为 JSON 对象")
	}
	userInfo := objectAt(record, "userinfo")
	if !nonEmptyRecord(userInfo) {
		userInfo = objectAt(record, "user_info")
	}
	profile := objectAt(record, "profile")
	data := objectAt(record, "data")
	info := objectAt(record, "info")
	primary := jsonRecord(record)
	switch {
	case nonEmptyRecord(userInfo):
		primary = userInfo
	case nonEmptyRecord(profile):
		primary = profile
	case nonEmptyRecord(info):
		primary = info
	case nonEmptyRecord(data):
		primary = data
	}
	account := objectAt(record, "account")
	firstObject := func(key string) jsonRecord {
		if o := objectAt(record, key); nonEmptyRecord(o) {
			return o
		}
		if o := objectAt(primary, key); nonEmptyRecord(o) {
			return o
		}
		return nil
	}
	extendsInfo := firstObject("extends")
	if !nonEmptyRecord(extendsInfo) {
		extendsInfo = firstObject("extendsInfo")
	}
	detail := objectAt(record, "detail")
	if !nonEmptyRecord(detail) {
		detail = objectAt(primary, "detail")
	}
	if !nonEmptyRecord(detail) && nonEmptyRecord(extendsInfo) {
		detail = objectAt(extendsInfo, "detail")
	}

	idValue := pickValue(
		record["userid"], record["userId"], record["user_id"], record["uid"], record["id"],
		primary["userid"], primary["userId"], primary["user_id"], primary["uid"], primary["id"],
		account["userid"], account["userId"], account["user_id"], account["uid"], account["id"],
		detail["userid"], detail["userId"], detail["user_id"], detail["uid"], detail["id"],
	)
	userID, hasValidID := parsePositiveIntRaw(idValue)
	token := jsonStringValue(pickValue(record["token"], primary["token"], account["token"]))
	if !hasValidID || token == "" {
		return accountImportIncompleteError()
	}

	username := jsonStringValue(pickValue(
		primary["username"], primary["userName"], record["username"], record["userName"], account["username"]))
	nickname := jsonStringValue(pickValue(
		primary["nickname"], primary["userName"], primary["username"], record["nickname"], record["userName"],
		jsonStringRaw(username)))
	avatar := jsonStringValue(pickValue(
		primary["pic"], primary["userPic"], primary["avatar"], profile["avatarUrl"], profile["avatar"],
		record["pic"], record["userPic"], record["avatar"]))
	refresh := jsonStringValue(pickValue(record["t1"], primary["t1"], account["t1"]))
	expiresValue := pickValue(primary["expires"], record["expires"], account["expires"])
	expires, hasExpires := parsePositiveIntRaw(expiresValue)

	result.UserID = uint64(userID)
	result.Token = token
	result.Nickname = nickname
	result.HasNickname = nickname != ""
	result.AvatarURL = avatar
	result.HasAvatarURL = avatar != ""
	result.RefreshCredential = refresh
	result.HasRefreshCredential = refresh != ""
	result.ExpiresAtSeconds = expires
	result.HasExpiresAtSeconds = hasExpires
	return nil
}

func parseHeaderImport(raw string, result *AccountImport) error {
	body := stripAuthPrefix(raw)
	fields := make(map[string]string)
	for _, part := range strings.FieldsFunc(body, func(r rune) bool {
		return r == ';' || r == '\n' || r == '\r'
	}) {
		eq := strings.IndexByte(part, '=')
		if eq <= 0 {
			continue
		}
		key := strings.ToLower(strings.TrimSpace(part[:eq]))
		value := strings.TrimSpace(part[eq+1:])
		if value == "" {
			continue
		}
		var target string
		switch key {
		case "userid", "user_id", "uid":
			target = "userid"
		case "token":
			target = "token"
		case "t1":
			target = "t1"
		case "nickname", "username", "user_name":
			target = "nickname"
		case "pic", "userpic", "avatar":
			target = "pic"
		case "expires":
			target = "expires"
		}
		if target != "" {
			fields[target] = value
		}
	}
	var userID int64
	if v, ok := fields["userid"]; ok {
		userID, _ = parsePositiveIntString(v)
	}
	token := fields["token"]
	if userID == 0 || token == "" {
		return accountImportIncompleteError()
	}
	expires, hasExpires := int64(0), false
	if v, ok := fields["expires"]; ok {
		if n, ok := parsePositiveIntString(v); ok {
			expires, hasExpires = n, true
		}
	}
	result.UserID = uint64(userID)
	result.Token = token
	result.Nickname = fields["nickname"]
	result.HasNickname = result.Nickname != ""
	result.AvatarURL = fields["pic"]
	result.HasAvatarURL = result.AvatarURL != ""
	result.RefreshCredential = fields["t1"]
	result.HasRefreshCredential = result.RefreshCredential != ""
	result.ExpiresAtSeconds = expires
	result.HasExpiresAtSeconds = hasExpires
	return nil
}

// stripAuthPrefix 去掉可选的 Authorization:/Cookie: 前缀（中英文冒号）。
func stripAuthPrefix(s string) string {
	trimmed := strings.TrimSpace(s)
	lower := strings.ToLower(trimmed)
	for _, prefix := range []string{"authorization:", "authorization：", "cookie:", "cookie："} {
		if strings.HasPrefix(lower, prefix) {
			return strings.TrimSpace(trimmed[len(prefix):])
		}
	}
	return trimmed
}
