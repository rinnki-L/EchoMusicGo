package user_friends

import (
	"encoding/json"
	"fmt"

	"probe/api/socialkit"
	"probe/apierr"
	"probe/domain"
	"probe/domain/jsonutil"
)

// knownKeys 是 wireRow 消费的字段；其余键作为 provider_extension 原样保留。
var knownKeys = map[string]struct{}{
	"userid": {}, "nickname": {}, "pic": {}, "source_desc": {},
	"grade": {}, "kq_talent": {}, "is_star": {}, "vip_type": {}, "user_type": {},
}

// Convert 是纯函数：对齐 user_friends.rs:44-138。
//   - lists 为 null/空对象/空数组 → 空页；
//   - lists 为非空数组 → 严格逐行解码，关系直接标 following/mutual=true；
//   - 其余形态 → 保留为 unmapped_entries，不伪造行。
func Convert(raw []byte) (*domain.SocialPage, *apierr.ApiError) {
	obj, apiErr := socialkit.ParseEnvelope(raw)
	if apiErr != nil {
		return nil, apiErr
	}
	var d wireData
	if err := jsonutil.FromValue(obj, &d); err != nil {
		return nil, apierr.Decode()
	}
	page := &domain.SocialPage{Total: d.Total, ListRevision: d.ListVer}
	switch lists := d.Lists.(type) {
	case nil:
		page.Users = []domain.SocialUser{}
		return page, nil
	case map[string]any:
		if len(lists) == 0 {
			page.Users = []domain.SocialUser{}
			return page, nil
		}
		// 非空对象：不是好友数组样本，原样保留。
		rawUnmapped, err := json.Marshal(lists)
		if err != nil {
			return nil, apierr.Decode()
		}
		page.Users = []domain.SocialUser{}
		page.UnmappedEntries = rawUnmapped
		return page, nil
	case []any:
		if len(lists) == 0 {
			page.Users = []domain.SocialUser{}
			return page, nil
		}
		users := make([]domain.SocialUser, 0, len(lists))
		for _, element := range lists {
			m, ok := element.(map[string]any)
			if !ok {
				return nil, apierr.Decode()
			}
			if _, present := m["userid"]; !present {
				return nil, apierr.Decode()
			}
			var row wireRow
			if err := jsonutil.FromValue(m, &row); err != nil {
				return nil, apierr.Decode()
			}
			extension, err := residualExtension(m)
			if err != nil {
				return nil, apierr.Decode()
			}
			users = append(users, domain.SocialUser{
				Key:               fmt.Sprintf("user:%d", row.UserID),
				UserID:            row.UserID,
				Nickname:          row.Nickname,
				AvatarURL:         row.Pic,
				Description:       row.SourceDesc,
				Grade:             row.Grade,
				Following:         boolPtr(true),
				Mutual:            boolPtr(true),
				ProviderExtension: extension,
				Identity: domain.ProfileIdentity{
					TalentBits: row.KQTalent,
					Singer:     row.IsStar != nil && *row.IsStar == 1,
				},
				Membership: domain.SocialMembership{
					SuperActive:  row.UserType != nil && *row.UserType&16 != 0,
					DeluxeActive: row.VIPType != nil && *row.VIPType == 6,
				},
				IdentityFacts: domain.SocialIdentityFacts{
					TalentBits: row.KQTalent,
					StarCode:   row.IsStar,
					VIPType:    row.VIPType,
					UserType:   row.UserType,
				},
			})
		}
		page.Users = users
		return page, nil
	default:
		return nil, apierr.Decode()
	}
}

// residualExtension 返回 m 中未被 wireRow 消费的键（provider_extension）。
// 无扩展键时返回空对象 {}，与上游空 BTreeMap 序列化一致。
func residualExtension(m map[string]any) (json.RawMessage, error) {
	ext := make(map[string]any)
	for k, v := range m {
		if _, ok := knownKeys[k]; ok {
			continue
		}
		ext[k] = v
	}
	b, err := json.Marshal(ext)
	if err != nil {
		return nil, err
	}
	return b, nil
}

func boolPtr(v bool) *bool { return &v }
