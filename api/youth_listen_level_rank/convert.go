package youth_listen_level_rank

import (
	"encoding/json"

	"probe/api/user_vip_detail"
	"probe/apierr"
	"probe/domain/jsonutil"
)

// Convert 是纯函数：原始响应 → RankPage。对齐 youth_listen_level_rank.rs:149-209。
func Convert(raw []byte) (*RankPage, error) {
	var env jsonutil.Envelope[json.RawMessage]
	if err := jsonutil.Decode(raw, &env); err != nil {
		return nil, apierr.Decode()
	}
	if failure := apierr.Success(env.Status, env.ErrorCode); failure != nil {
		return nil, failure
	}
	root, err := jsonutil.Parse(env.Data)
	if err != nil {
		return nil, apierr.Decode()
	}
	obj, ok := root.(map[string]any)
	if !ok {
		return nil, apierr.Decode()
	}
	var d wireData
	if err := jsonutil.FromValue(obj, &d); err != nil {
		return nil, apierr.Decode()
	}
	membership, err := parseMembership(d.Vipinfo)
	if err != nil {
		return nil, err
	}
	rawEntries, _ := obj["rank_list"].([]any)
	entries := make([]RankEntry, 0, len(d.RankList))
	for i, entry := range d.RankList {
		var entryMap map[string]any
		if i < len(rawEntries) {
			entryMap, _ = rawEntries[i].(map[string]any)
		}
		member, err := parseMembership(entry.Vipinfo)
		if err != nil {
			return nil, err
		}
		entries = append(entries, RankEntry{
			UserID:         entry.Userid,
			Rank:           entry.Rank,
			Nickname:       entry.Nickname,
			AvatarURL:      entry.Pic,
			ListeningSpeed: entry.PSpeed,
			Points:         entry.Point,
			Membership:     member,
			MembershipRaw:  entry.Vipinfo,
			Extension:      encodeValues(collectUnknown(entryMap, entryKnownKeys)),
		})
	}
	return &RankPage{
		UserID:              d.Userid,
		RankType:            d.RankType,
		Rank:                d.Rank,
		RankPercent:         d.RankPercent,
		RankDistance:        d.RankDistance,
		PeriodPoints:        d.Point,
		ListeningSpeed:      d.PSpeed,
		Grade:               d.PGrade,
		GradePoints:         d.PGradePoint,
		CurrentPoints:       d.PCurrentPoint,
		NextGrade:           d.PNextGrade,
		NextGradePoints:     d.PNextGradePoint,
		CurrentGradeMinutes: d.PCurrentGradeMin,
		NextGradeMinutes:    d.PNextGradeMin,
		RemainingMinutes:    d.PRemainGradeMin,
		ListeningMinutes:    d.Duration,
		ProvinceID:          d.ProvinceID,
		CityID:              d.CityID,
		Total:               d.Total,
		NextUpdate:          d.NextUpdatetime,
		Nickname:            d.Nickname,
		AvatarURL:           d.Pic,
		ProvinceName:        d.ProvinceName,
		CityName:            d.CityName,
		RegisteredAt:        d.RegTime,
		ServerTime:          d.Servertime,
		SpeedTiers:          jsonutil.NumberMap[float64](obj["p_speed_info"]),
		Membership:          membership,
		MembershipRaw:       d.Vipinfo,
		Entries:             entries,
		Extension:           encodeValues(collectUnknown(obj, dataKnownKeys)),
	}, nil
}

// parseMembership 对齐上游 membership()：只有 object 才解析成会员 DTO，
// null/数组/字符串一律 nil（上游返回 Ok(None)，不报错）。
func parseMembership(raw json.RawMessage) (*user_vip_detail.Memberships, error) {
	if len(raw) == 0 {
		return nil, nil
	}
	value, err := jsonutil.Parse(raw)
	if err != nil {
		return nil, apierr.Decode()
	}
	if _, ok := value.(map[string]any); !ok {
		return nil, nil
	}
	return user_vip_detail.FromValue(raw)
}

func collectUnknown(obj map[string]any, known []string) map[string]any {
	out := map[string]any{}
	for key, value := range obj {
		found := false
		for _, k := range known {
			if k == key {
				found = true
				break
			}
		}
		if !found {
			out[key] = value
		}
	}
	return out
}

func encodeValues(src map[string]any) map[string]json.RawMessage {
	out := make(map[string]json.RawMessage, len(src))
	for key, value := range src {
		encoded, err := json.Marshal(value)
		if err != nil {
			continue
		}
		out[key] = encoded
	}
	return out
}
