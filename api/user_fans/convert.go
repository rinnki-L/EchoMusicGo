package user_fans

import (
	"fmt"

	"probe/api/socialkit"
	"probe/apierr"
	"probe/domain"
	"probe/domain/jsonutil"
)

// Convert 是纯函数：对齐 user_fans.rs:44-104。粉丝行的 following/mutual
// 都取 is_friend 的 boolean 投影（未知码 → nil）。
func Convert(raw []byte) (*domain.SocialPage, *apierr.ApiError) {
	obj, apiErr := socialkit.ParseEnvelope(raw)
	if apiErr != nil {
		return nil, apiErr
	}
	var d wireData
	if err := jsonutil.FromValue(obj, &d); err != nil {
		return nil, apierr.Decode()
	}
	rows, err := socialkit.ListObjects(d.Lists, "userid")
	if err != nil {
		return nil, err
	}
	users := make([]domain.SocialUser, 0, len(rows))
	for index := range rows {
		var r wireRow
		if err := jsonutil.FromValue(rows[index], &r); err != nil {
			return nil, apierr.Decode()
		}
		mutual := socialkit.Boolean(r.IsFriend)
		users = append(users, domain.SocialUser{
			Key:         fmt.Sprintf("user:%d", r.UserID),
			UserID:      r.UserID,
			Nickname:    r.Nickname,
			AvatarURL:   r.Pic,
			Description: r.SourceDesc,
			Grade:       r.Grade,
			Following:   mutual,
			Mutual:      mutual,
			Identity: domain.ProfileIdentity{
				TalentBits: r.KQTalent,
				Singer:     r.IsStar != nil && *r.IsStar == 1,
			},
			Membership: domain.SocialMembership{
				SuperActive:  r.UserType != nil && *r.UserType&16 != 0,
				DeluxeActive: r.VIPType != nil && *r.VIPType == 6,
			},
			IdentityFacts: domain.SocialIdentityFacts{
				TalentBits:   r.KQTalent,
				StarCode:     r.IsStar,
				VIPType:      r.VIPType,
				UserType:     r.UserType,
				FriendCode:   r.IsFriend,
				IdentityType: nil,
			},
		})
	}
	return &domain.SocialPage{Users: users, Total: d.Total}, nil
}
