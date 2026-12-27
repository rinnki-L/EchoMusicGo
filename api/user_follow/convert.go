package user_follow

import (
	"fmt"

	"probe/api/socialkit"
	"probe/apierr"
	"probe/domain"
	"probe/domain/jsonutil"
)

// Convert 是纯函数：对齐 user_follow.rs:54-133。
// 纯歌手行（userid=0）保留 artist_id，绝不捏造账号 ID；key 用 unidentified:{index} 兜底。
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
		var artistID *uint64
		if r.SingerID != nil && *r.SingerID > 0 {
			id := *r.SingerID
			artistID = &id
		}
		var key string
		var talentBits *uint32
		singer := false
		var membership domain.SocialMembership
		if r.UserID > 0 {
			key = fmt.Sprintf("user:%d", r.UserID)
			talentBits = r.KQTalent
			singer = r.IsStar != nil && *r.IsStar == 1
			membership = domain.SocialMembership{
				SuperActive:  r.UserType != nil && *r.UserType&16 != 0,
				DeluxeActive: r.VIPType != nil && *r.VIPType == 6,
			}
		} else {
			// 上游显式把纯歌手关注项标记为歌手，但不制造账号 ID。
			if artistID != nil {
				key = fmt.Sprintf("artist:%d", *artistID)
			} else {
				key = fmt.Sprintf("unidentified:%d", index)
			}
			singer = true
		}
		var following *bool
		if r.UserID > 0 {
			v := true
			following = &v
		}
		users = append(users, domain.SocialUser{
			Key:         key,
			UserID:      r.UserID,
			ArtistID:    artistID,
			Nickname:    r.Nickname,
			AvatarURL:   r.Pic,
			Description: r.SourceDesc,
			Grade:       r.Grade,
			Following:   following,
			Mutual:      socialkit.Boolean(r.IsFriend),
			Identity: domain.ProfileIdentity{
				TalentBits: talentBits,
				Singer:     singer,
			},
			Membership: membership,
			IdentityFacts: domain.SocialIdentityFacts{
				TalentBits:   r.KQTalent,
				StarCode:     r.IsStar,
				SingerStatus: nil,
				VIPType:      r.VIPType,
				UserType:     r.UserType,
				FriendCode:   r.IsFriend,
				IdentityType: r.IdenType,
			},
		})
	}
	return &domain.SocialPage{Users: users, Total: d.Total}, nil
}
