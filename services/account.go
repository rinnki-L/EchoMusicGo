package services

// 「我的」页账号资料编排：user_detail（个人资料）+ user_info（身份标签）+
// user_vip_detail（会员）。三个端点都要求登录态（见各 op.go 的 requireAccount），
// 未登录时本层直接返回「请先登录」，不发请求。
//
// 三个区块互相独立：任一失败只把原因记进 Failures，其余照常展示；只有全部失败
// 才返回错误——界面不必因为会员接口坏掉就整页空白。失败文案只保留首行，不含
// URL/query/token（apierr 本身也不带凭证，见 api/apierr 包注释）。

import (
	"context"
	"fmt"
	"strings"
	"time"

	"probe/api/user_detail"
	"probe/api/user_info"
	"probe/api/user_vip_detail"
	"probe/apierr"
	"probe/domain"
	"probe/store"
)

// AccountFact 是一条「标签 + 值」的账号资料事实，界面按行渲染。
// 文案在这里定一次，避免 ui/main 再各自解释字段语义。
type AccountFact struct {
	Label string
	Value string
}

// AccountOverview 是「我的」页账号卡片的展示数据。
// 字段全部来自端点 DTO，不做推测：缺什么就不显示什么，不用缺省值补全。
type AccountOverview struct {
	Nickname  string
	AvatarURL string
	Biography string
	// Badge 是会员身份摘要；空串表示没有可显示的会员信息。
	Badge string
	Facts []AccountFact
	// Failures 是各区块的失败摘要（中文 + 简要原因），供界面显示一行提示。
	Failures []string
}

// AccountService 是账号资料的编排入口。零值不可用，必须用 NewAccount。
type AccountService struct {
	st     *store.Store
	client EndpointCaller
}

// NewAccount 构造账号资料服务。st 用于合成登录身份，client 是端点传输。
func NewAccount(st *store.Store, client EndpointCaller) *AccountService {
	return &AccountService{st: st, client: client}
}

func (s *AccountService) ready() error {
	if s == nil || s.st == nil {
		return fmt.Errorf("services: 缺少存储")
	}
	if s.client == nil {
		return fmt.Errorf("services: 缺少传输客户端")
	}
	return nil
}

// Overview 依次拉取三个端点并合并。未登录直接返回 authentication 错误；
// 部分失败写进 Failures，全部失败才整体报错。
func (s *AccountService) Overview(ctx context.Context) (*AccountOverview, error) {
	if err := s.ready(); err != nil {
		return nil, err
	}
	id, err := Identity(s.st)
	if err != nil {
		return nil, err
	}
	if id.UserID == 0 || id.Token == "" {
		return nil, apierr.New(apierr.KindAuthentication, "请先登录")
	}

	out := &AccountOverview{}
	var firstErr error
	fail := func(section string, err error) {
		if firstErr == nil {
			firstErr = err
		}
		out.Failures = append(out.Failures, section+"："+firstLine(err.Error()))
	}

	profile, profileErr := user_detail.Execute(ctx, s.client, id, user_detail.Query{})
	if profileErr != nil {
		fail("个人资料", profileErr)
	} else {
		applyAccountProfile(out, profile)
	}

	if identity, identityErr := user_info.Execute(ctx, s.client, id, user_info.Query{}); identityErr != nil {
		fail("身份标签", identityErr)
	} else {
		applyAccountIdentity(out, identity)
	}

	memberships, vipErr := user_vip_detail.Execute(ctx, s.client, id, user_vip_detail.Query{})
	if vipErr != nil {
		fail("会员信息", vipErr)
	}
	// 会员接口失败时仍用 profile.vip_type 给一个最低限度的徽标。
	applyAccountMembership(out, memberships, profile)

	if len(out.Failures) == 3 {
		return nil, firstErr
	}
	return out, nil
}

// applyAccountProfile 填昵称/头像/简介与个人资料事实。
func applyAccountProfile(out *AccountOverview, profile *domain.Profile) {
	if profile == nil {
		return
	}
	out.Nickname = profile.Nickname
	// 头像 URL 按 domain.CoverURL 约定替换 {size}（api 层保留原始字符串；
	// user_detail/convert.go:37 也只透传 pic），否则界面按该 URL 下载必然 404。
	out.AvatarURL = domain.CoverURL(profile.AvatarURL)
	out.Biography = strings.TrimSpace(profile.Biography)

	if location := profileLocation(profile); location != "" {
		out.Facts = append(out.Facts, AccountFact{Label: "地区", Value: location})
	}
	if profile.Follows != nil {
		out.Facts = append(out.Facts, AccountFact{Label: "关注", Value: fmt.Sprintf("%d", *profile.Follows)})
	}
	if profile.Fans != nil {
		out.Facts = append(out.Facts, AccountFact{Label: "粉丝", Value: fmt.Sprintf("%d", *profile.Fans)})
	}
	if profile.ListeningMinutes != nil {
		out.Facts = append(out.Facts, AccountFact{Label: "听歌时长", Value: formatListeningMinutes(*profile.ListeningMinutes)})
	}
	if profile.Grade != nil {
		out.Facts = append(out.Facts, AccountFact{Label: "等级", Value: fmt.Sprintf("Lv.%d", *profile.Grade)})
	}
	if profile.RegisteredAtSeconds != nil {
		out.Facts = append(out.Facts, AccountFact{
			Label: "注册时间", Value: formatUnixDay(*profile.RegisteredAtSeconds),
		})
	}
}

// applyAccountIdentity 填身份标签与学生认证。两者都是白名单展示字段，
// 联系方式/凭证不在 DTO 里（api/user_info/dto.go）。
func applyAccountIdentity(out *AccountOverview, identity *user_info.UserIdentity) {
	if identity == nil {
		return
	}
	if len(identity.Tags) > 0 {
		out.Facts = append(out.Facts, AccountFact{Label: "身份标签", Value: strings.Join(identity.Tags, "、")})
	}
	if identity.StudentStatus != nil && *identity.StudentStatus == 1 && identity.StudentSchool != "" {
		out.Facts = append(out.Facts, AccountFact{Label: "学生认证", Value: identity.StudentSchool})
	}
}

// applyAccountMembership 填会员徽标与等级。到期时间优先取超级会员，
// 其次豪华 VIP；两者都没有但 vip_type 非零时只显示「VIP 会员」。
func applyAccountMembership(out *AccountOverview, memberships *user_vip_detail.Memberships, profile *domain.Profile) {
	var profileVIP *uint32
	if profile != nil {
		profileVIP = profile.VIPType
	}
	if memberships != nil {
		switch {
		case memberships.SuperExpiresAt != nil && *memberships.SuperExpiresAt != "":
			out.Badge = "超级会员 · 至 " + expiryDay(*memberships.SuperExpiresAt)
		case memberships.DeluxeExpiresAt != nil && *memberships.DeluxeExpiresAt != "":
			out.Badge = "豪华VIP · 至 " + expiryDay(*memberships.DeluxeExpiresAt)
		case memberships.VipTypeCode != nil && *memberships.VipTypeCode > 0:
			out.Badge = "VIP 会员"
		}
		if memberships.MembershipGrade != nil {
			out.Facts = append(out.Facts, AccountFact{
				Label: "会员等级", Value: fmt.Sprintf("%d", *memberships.MembershipGrade),
			})
		}
	}
	if out.Badge == "" && profileVIP != nil && *profileVIP > 0 {
		out.Badge = "VIP 会员"
	}
}

// profileLocation 拼省/市并去重（服务端常把两者填成同一个值）。
func profileLocation(profile *domain.Profile) string {
	province := strings.TrimSpace(profile.Province)
	city := strings.TrimSpace(profile.City)
	switch {
	case province == "":
		return city
	case city == "" || city == province:
		return province
	default:
		return province + " " + city
	}
}

// formatListeningMinutes 把累计分钟渲染成「N 小时 M 分」，不足一小时只写分钟。
func formatListeningMinutes(minutes uint64) string {
	if minutes < 60 {
		return fmt.Sprintf("%d 分钟", minutes)
	}
	return fmt.Sprintf("%d 小时 %d 分", minutes/60, minutes%60)
}

// formatUnixDay 把秒级 Unix 时间渲染成本地日期；0/无效值不显示（返回空串）。
func formatUnixDay(seconds uint64) string {
	if seconds == 0 {
		return ""
	}
	return time.Unix(int64(seconds), 0).Format("2006-01-02")
}

// expiryDay 取会员到期时间的前 10 位（上游是 "YYYY-MM-DD HH:MM:SS" 本地时间），
// 格式不认识就原样返回，不猜。
func expiryDay(raw string) string {
	raw = strings.TrimSpace(raw)
	if len(raw) >= 10 && raw[4] == '-' && raw[7] == '-' {
		return raw[:10]
	}
	return raw
}

// firstLine 只保留错误首行，避免把多行内部细节写进界面。
func firstLine(text string) string {
	return strings.TrimSpace(strings.SplitN(text, "\n", 2)[0])
}
