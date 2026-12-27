package user_visitors

import (
	"fmt"

	"probe/api/socialkit"
	"probe/apierr"
	"probe/domain"
	"probe/domain/jsonutil"
)

// Convert 是纯函数：对齐 user_visitors.rs:47-126。
// 访客行只有 singer_status，不照搬 follow 的 is_star/talent 映射。
func Convert(raw []byte) (*domain.SocialPage, *apierr.ApiError) {
	obj, apiErr := socialkit.ParseEnvelope(raw)
	if apiErr != nil {
		return nil, apiErr
	}
	var d wireData
	if err := jsonutil.FromValue(obj, &d); err != nil {
		return nil, apierr.Decode()
	}
	rows, err := socialkit.ListObjects(d.List, "userid")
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
		users = append(users, domain.SocialUser{
			Key:              fmt.Sprintf("user:%d", r.UserID),
			UserID:           r.UserID,
			ArtistID:         artistID,
			Nickname:         r.Nickname,
			AvatarURL:        r.Pic,
			Description:      r.SourceDesc,
			VisitedAtSeconds: r.VisitTime,
			Identity: domain.ProfileIdentity{
				Singer: r.SingerStatus != nil && *r.SingerStatus == 1,
			},
			Membership: domain.SocialMembership{
				SuperActive:  r.UserType != nil && *r.UserType&16 != 0,
				DeluxeActive: r.VIPType != nil && *r.VIPType == 6,
			},
			IdentityFacts: domain.SocialIdentityFacts{
				SingerStatus: r.SingerStatus,
				VIPType:      r.VIPType,
				UserType:     r.UserType,
			},
		})
	}
	return &domain.SocialPage{
		Users:        users,
		Total:        d.Total,
		NextPage:     d.Next,
		VisitorCount: d.HVisitors,
	}, nil
}
