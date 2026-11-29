package user_playlist

import (
	"probe/apierr"
	"probe/domain"
	"probe/domain/jsonutil"
)

const codeAuthError int64 = 20017

// boolean 对齐 util/numeric.rs:6-12：0→false，1→true，其余→nil。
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

func flag(value *uint32) *bool { return boolean(value) }

// Convert 是纯函数：对齐 user_playlist.rs:144-216。
// page/page_size 由调用方 Query 注入（上游 convert 的入参），total 取 list_count。
func Convert(raw []byte, page, pageSize uint32) (*UserPlaylists, *apierr.ApiError) {
	var env jsonutil.Envelope[any]
	if err := jsonutil.Decode(raw, &env); err != nil {
		return nil, apierr.Decode()
	}
	if env.Status != 1 && env.ErrorCode == codeAuthError {
		return nil, apierr.Authentication(codeAuthError)
	}
	if failure := apierr.Success(env.Status, env.ErrorCode); failure != nil {
		return nil, failure
	}
	var data wireData
	if err := jsonutil.FromValue(env.Data, &data); err != nil {
		return nil, apierr.Decode()
	}
	// info 为 null/缺失 → 空数组；对象形态（上游 from_value<Vec> 失败）→ decode 错误。
	var rows []wireItem
	if data.Info != nil {
		if err := jsonutil.FromValue(data.Info, &rows); err != nil {
			return nil, apierr.Decode()
		}
	}
	if rows == nil {
		rows = []wireItem{}
	}

	items := make([]UserPlaylist, 0, len(rows))
	for _, v := range rows {
		description := ""
		if v.Intro != nil {
			description = *v.Intro
		}
		tags := ""
		if v.Tags != nil {
			tags = *v.Tags
		}
		kind := KindUnknown
		if v.Type != nil {
			switch *v.Type {
			case 0:
				kind = KindOwned
			case 1:
				kind = KindCollected
			}
		}
		items = append(items, UserPlaylist{
			CloudListID:        v.ListID,
			GlobalID:           v.GlobalCollection,
			CreatorGlobalID:    v.ListCreateGID,
			Title:              v.Name,
			DescriptionPresent: v.Intro != nil,
			TagsPresent:        v.Tags != nil,
			Description:        description,
			Tags:               tags,
			CoverURL:           domain.CoverURL(v.Pic),
			CreatorID:          v.ListCreateUserID,
			CreatorName:        v.ListCreateName,
			CreatorListID:      v.CreatorListID,
			SongCount:          v.Count,
			Revision:           v.ListVer,
			SortIndex:          v.Sort,
			SourceCode:         v.Source,
			Kind:               kind,
			KindCode:           v.Type,
			Editable:           flag(v.IsEdit),
			Private:            flag(v.IsPri),
			Published:          flag(v.IsPublish),
			Deleted:            flag(v.IsDel),
			Dropped:            flag(v.IsDrop),
			CustomCover:        flag(v.IsCustomPic),
			DefaultKind:        v.IsDef,
			FlagCodes: PlaylistFlagCodes{
				Editable:    v.IsEdit,
				Private:     v.IsPri,
				Published:   v.IsPublish,
				Deleted:     v.IsDel,
				Dropped:     v.IsDrop,
				CustomCover: v.IsCustomPic,
			},
			CreatedAtSeconds: v.CreateTime,
			UpdatedAtSeconds: v.UpdateTime,
		})
	}

	pg := uint32(page)
	ps := uint32(pageSize)
	return &UserPlaylists{
		Page: domain.Page[UserPlaylist]{
			Page:     &pg,
			PageSize: &ps,
			Total:    data.ListCount,
			Items:    items,
		},
		UserID:          data.UserID,
		TotalRevision:   data.TotalVer,
		CollectionCount: data.CollectCount,
		AlbumCount:      data.AlbumCount,
	}, nil
}
