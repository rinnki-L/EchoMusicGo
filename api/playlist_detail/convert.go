package playlist_detail

import (
	"probe/apierr"
	"probe/domain"
	"probe/domain/jsonutil"
)

func boolean(value *uint32) *bool {
	if value == nil {
		return nil
	}
	switch *value {
	case 0:
		b := false
		return &b
	case 1:
		b := true
		return &b
	default:
		return nil
	}
}

// Convert 是纯函数：对齐 playlist_detail.rs:107-157。
// data 为 {} → 空 vec；缺字段的残缺对象按上游 from_value<Vec<Item>> 严格失败。
func Convert(raw []byte) ([]PlaylistDetail, *apierr.ApiError) {
	var env jsonutil.Envelope[any]
	if err := jsonutil.Decode(raw, &env); err != nil {
		return nil, apierr.Decode()
	}
	if failure := apierr.Success(env.Status, env.ErrorCode); failure != nil {
		return nil, failure
	}
	if obj, ok := env.Data.(map[string]any); ok && len(obj) == 0 {
		return []PlaylistDetail{}, nil
	}
	var rows []wireItem
	if err := jsonutil.FromValue(env.Data, &rows); err != nil {
		return nil, apierr.Decode()
	}
	if rows == nil {
		rows = []wireItem{}
	}

	out := make([]PlaylistDetail, 0, len(rows))
	for _, v := range rows {
		var tags *[]domain.SongTag
		if v.MusiclibTags != nil {
			list := make([]domain.SongTag, 0, len(*v.MusiclibTags))
			for _, t := range *v.MusiclibTags {
				var id, parentID *string
				if t.TagID != nil {
					s := u64String(*t.TagID)
					id = &s
				}
				if t.ParentID != nil {
					s := u64String(*t.ParentID)
					parentID = &s
				}
				name := t.TagName
				list = append(list, domain.SongTag{ID: id, Name: &name, ParentID: parentID})
			}
			tags = &list
		}
		out = append(out, PlaylistDetail{
			GlobalID:         v.GlobalCollectionID,
			PublicID:         v.SpecialID,
			Title:            v.Name,
			Description:      v.Intro,
			CoverURL:         domain.CoverURL(v.Pic),
			CreatorID:        v.ListCreateUserID,
			CreatorListID:    v.ListCreateListID,
			CreatorName:      v.ListCreateUsername,
			CreatorAvatarURL: domain.CoverURL(v.CreateUserPic),
			SongCount:        v.Count,
			Revision:         v.ListVer,
			PublishedAt:      v.PublishDate,
			CollectionCount:  v.CollectTotal,
			Private:          boolean(v.IsPri),
			PrivateCode:      v.IsPri,
			Published:        boolean(v.IsPublish),
			PublicationCode:  v.IsPublish,
			Tags:             v.Tags,
			CreatedAtSeconds: v.CreateTime,
			UpdatedAtSeconds: v.UpdateTime,
			CreatorGlobalID:  v.ListCreateGID,
			SourceCode:       v.Source,
			CustomCover:      boolean(v.IsCustomPic),
			CustomCoverCode:  v.IsCustomPic,
			DefaultKind:      v.IsDef,
			MusicTags:        tags,
		})
	}
	return out, nil
}
