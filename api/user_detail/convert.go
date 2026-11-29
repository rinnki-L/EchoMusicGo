package user_detail

import (
	"encoding/json"

	"probe/api/userkit"
	"probe/apierr"
	"probe/domain"
	"probe/domain/jsonutil"
)

// Convert 是纯函数：原始响应字节 + 调用方 user_id → 稳定 Profile DTO。
// 对齐 user_detail.rs:80-124；status==0 && error_code==20018 是真实的无效 token
// 响应（data:null），必须在解码 Data 之前拦截，否则会被误判为解码错误。
func Convert(raw []byte, userID uint64) (*domain.Profile, error) {
	var env jsonutil.Envelope[json.RawMessage]
	if err := jsonutil.Decode(raw, &env); err != nil {
		return nil, apierr.Decode()
	}
	if env.Status == 0 && env.ErrorCode == apierr.CodeLoginExpired {
		return nil, apierr.Authentication(env.ErrorCode)
	}
	if failure := apierr.Success(env.Status, env.ErrorCode); failure != nil {
		return nil, failure
	}
	var d wireData
	if len(env.Data) > 0 {
		if err := jsonutil.Decode(env.Data, &d); err != nil {
			return nil, apierr.Decode()
		}
	}
	return &domain.Profile{
		ID:                  userID,
		Nickname:            d.Nickname,
		AvatarURL:           d.Pic,
		Gender:              d.Gender,
		VIPType:             d.VIPType,
		Follows:             d.Follows,
		Fans:                d.Fans,
		Biography:           d.Descri,
		Friends:             d.Friends,
		Grade:               d.PGrade,
		ListeningMinutes:    d.Duration,
		Visitors:            d.HVisitors,
		RegisteredAtSeconds: d.RTime,
		Province:            d.Province,
		City:                d.City,
		IPLocation:          d.Loc,
		Birthday:            d.Birthday,
		Identity: domain.ProfileIdentity{
			ActorCode:            d.ActorStatus,
			BusinessCode:         d.BizStatus,
			StarCode:             d.TMStarStatus,
			SingerCode:           d.SingerStatus,
			LegacyStarCode:       d.IsStar,
			TalentBits:           d.KQTalent,
			Actor:                d.ActorStatus != nil && *d.ActorStatus == 1,
			Business:             d.BizStatus != nil && *d.BizStatus == 1,
			Star:                 d.TMStarStatus != nil && *d.TMStarStatus == 1,
			Singer:               (d.SingerStatus != nil && *d.SingerStatus == 1) || (d.IsStar != nil && *d.IsStar == 1),
			Authorizations:       userkit.IdentityLabels(d.AuthInfo),
			TalentAuthorizations: userkit.IdentityLabels(d.AuthInfoTalent),
			SingerAuthorizations: userkit.IdentityLabels(d.AuthInfoSinger),
		},
	}, nil
}
