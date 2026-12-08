package comment

import (
	"bytes"
	"encoding/json"
	"reflect"
	"strings"

	"probe/apierr"
	"probe/domain"
	"probe/domain/jsonutil"
)

// Likes 对齐 comment.rs:110-124。
type Likes struct {
	Count     *uint64                    `json:"count"`
	HasLike   *bool                      `json:"haslike"`
	HasOppose *bool                      `json:"hasoppose"`
	LikeNum   *uint64                    `json:"likenum"`
	OpposeNum *uint64                    `json:"opposenum"`
	Extension map[string]json.RawMessage `json:"extension"`
}

// IdentityInfo 对齐 comment.rs:125-151。
type IdentityInfo struct {
	StarVStatus     *uint32                    `json:"star_v_status"`
	TmeStarStatus   *uint32                    `json:"tme_star_status"`
	ActorStatus     *uint32                    `json:"actor_status"`
	BizStatus       *uint32                    `json:"biz_status"`
	CmtTalentStatus *uint32                    `json:"cmt_talent_status"`
	UserIDen        *uint32                    `json:"user_iden"`
	SingerStatus    *uint32                    `json:"singer_status"`
	StudentStatus   *uint32                    `json:"student_status"`
	AuthInfo        string                     `json:"auth_info"`
	Pic             string                     `json:"pic"`
	UserLabel       string                     `json:"user_label"`
	Extension       map[string]json.RawMessage `json:"extension"`
}

// Decoration 对齐 comment.rs:152-168。
type Decoration struct {
	PendantURL     string                     `json:"pendant_url"`
	PendantDynamic string                     `json:"pendant_dynamic"`
	PendantName    string                     `json:"pendant_name"`
	SmallPicV3     string                     `json:"small_pic_v3"`
	WordV3         string                     `json:"word_v3"`
	SingerAvatar   string                     `json:"singer_avatar"`
	Extension      map[string]json.RawMessage `json:"extension"`
}

// Membership 对齐 comment.rs:169-183。
type Membership struct {
	VipType   *uint32                    `json:"vip_type"`
	YType     *uint32                    `json:"y_type"`
	MType     *uint32                    `json:"m_type"`
	UserType  *uint32                    `json:"user_type"`
	UserYType *uint32                    `json:"user_y_type"`
	Extension map[string]json.RawMessage `json:"extension"`
}

// Image 对齐 comment.rs:184-196。
type Image struct {
	URL       string                     `json:"url"`
	Width     *uint32                    `json:"width"`
	Height    *uint32                    `json:"height"`
	Label     string                     `json:"label"`
	Extension map[string]json.RawMessage `json:"extension"`
}

// Category 对齐 comment.rs:225-237。
type Category struct {
	ID        *uint64                    `json:"id"`
	Label     string                     `json:"label"`
	Icon      string                     `json:"icon"`
	Cnt       *uint64                    `json:"cnt"`
	Extension map[string]json.RawMessage `json:"extension"`
}

// HotWord 对齐 comment.rs:238-246。
type HotWord struct {
	Content   string                     `json:"content"`
	Count     *uint64                    `json:"count"`
	Extension map[string]json.RawMessage `json:"extension"`
}

// Comment 对齐 comment.rs:247-281；端点独有 DTO，放本包不污染 domain。
type Comment struct {
	ID            string                     `json:"id"`
	ResourceID    string                     `json:"resource_id"`
	CategoryID    string                     `json:"category_id"`
	ResourceName  string                     `json:"resource_name"`
	DisplayText   string                     `json:"display_text"`
	Code          string                     `json:"code"`
	ThreadID      string                     `json:"thread_id"`
	ParentID      string                     `json:"parent_id"`
	OriginalID    string                     `json:"original_id"`
	Content       string                     `json:"content"`
	ParentContent string                     `json:"parent_content"`
	ParentUserID  string                     `json:"parent_user_id"`
	UserID        string                     `json:"user_id"`
	UserName      string                     `json:"user_name"`
	AvatarURL     string                     `json:"avatar_url"`
	CreatedAt     string                     `json:"created_at"`
	Location      string                     `json:"location"`
	MixSongID     *uint64                    `json:"mix_song_id"`
	ReplyCount    *uint64                    `json:"reply_count"`
	CommentsCount *uint64                    `json:"comments_count"`
	VipType       *uint32                    `json:"vip_type"`
	YoungVipType  *uint32                    `json:"young_vip_type"`
	SvipLevel     *uint32                    `json:"svip_level"`
	ReplyCode     *uint32                    `json:"reply_code"`
	PublishedCode *uint32                    `json:"published_code"`
	Likes         Likes                      `json:"likes"`
	Identity      IdentityInfo               `json:"identity"`
	Decoration    Decoration                 `json:"decoration"`
	Membership    Membership                 `json:"membership"`
	Images        []Image                    `json:"images"`
	Previews      []Comment                  `json:"previews"`
	Extension     map[string]json.RawMessage `json:"extension"`
}

// Page 对齐 comment.rs:328-342。
type Page struct {
	ResourceID     string                     `json:"resource_id"`
	Page           *uint32                    `json:"page"`
	Total          *uint64                    `json:"total"`
	ReplyTotal     *uint64                    `json:"reply_total"`
	MaximumPage    *uint32                    `json:"maximum_page"`
	ServiceCode    *int64                     `json:"service_code"`
	Message        string                     `json:"message"`
	Comments       []Comment                  `json:"comments"`
	SingerComments []Comment                  `json:"singer_comments"`
	Categories     []Category                 `json:"categories"`
	HotWords       []HotWord                  `json:"hot_words"`
	Extension      map[string]json.RawMessage `json:"extension"`
}

// --- wire 结构（字段名与上游一致，容错交给 jsonutil） ---

type wirePage struct {
	Status       *uint32                    `json:"status"`
	ErrCode      *int64                     `json:"err_code"`
	Message      string                     `json:"message"`
	ChildrenID   string                     `json:"childrenid"`
	CurrentPage  *uint32                    `json:"current_page"`
	Count        *uint64                    `json:"count"`
	CommentsNum  *uint64                    `json:"comments_num"`
	MaxPage      *uint32                    `json:"maxPage"`
	List         []wireComment              `json:"list"`
	ClassifyList []wireCategory             `json:"classify_list"`
	HotWordList  []wireHotWord              `json:"hot_word_list"`
	Extension    map[string]json.RawMessage `json:"-"`
}

type wireComment struct {
	ID               string                     `json:"id"`
	SpecialID        string                     `json:"special_id"`
	SpecialChildID   string                     `json:"special_child_id"`
	SpecialChildName string                     `json:"special_child_name"`
	SongShowText     string                     `json:"song_show_text"`
	Code             string                     `json:"code"`
	Tid              string                     `json:"tid"`
	Pid              string                     `json:"pid"`
	OriCmtID         string                     `json:"ori_cmt_id"`
	Content          string                     `json:"content"`
	Pcontent         string                     `json:"pcontent"`
	PuserID          string                     `json:"puser_id"`
	UserID           string                     `json:"user_id"`
	UserName         string                     `json:"user_name"`
	UserPic          string                     `json:"user_pic"`
	Addtime          string                     `json:"addtime"`
	Location         string                     `json:"location"`
	AlbumAudioID     *uint64                    `json:"album_audio_id"`
	ReplyNum         *uint64                    `json:"reply_num"`
	CommentsNum      *uint64                    `json:"comments_num"`
	VipType          *uint32                    `json:"vip_type"`
	YType            *uint32                    `json:"y_type"`
	SvipLevel        *uint32                    `json:"svip_level"`
	IsReply          *uint32                    `json:"is_reply"`
	IsPublish        *uint32                    `json:"is_publish"`
	Like             wireLikes                  `json:"like"`
	Vinfo9           wireIdentityInfo           `json:"vinfo9"`
	Udetail          wireDecoration             `json:"udetail"`
	Vipinfo          wireMembership             `json:"vipinfo"`
	Images           json.RawMessage            `json:"images"`
	Replys           json.RawMessage            `json:"replys"`
	Extension        map[string]json.RawMessage `json:"-"`
}

type wireLikes struct {
	Count     *uint64                    `json:"count"`
	Haslike   *bool                      `json:"haslike"`
	Hasoppose *bool                      `json:"hasoppose"`
	Likenum   *uint64                    `json:"likenum"`
	Opposenum *uint64                    `json:"opposenum"`
	Extension map[string]json.RawMessage `json:"-"`
}

type wireIdentityInfo struct {
	StarVStatus     *uint32                    `json:"star_v_status"`
	TmeStarStatus   *uint32                    `json:"tme_star_status"`
	ActorStatus     *uint32                    `json:"actor_status"`
	BizStatus       *uint32                    `json:"biz_status"`
	CmtTalentStatus *uint32                    `json:"cmt_talent_status"`
	UserIDen        *uint32                    `json:"user_iden"`
	SingerStatus    *uint32                    `json:"singer_status"`
	StudentStatus   *uint32                    `json:"student_status"`
	AuthInfo        string                     `json:"auth_info"`
	Pic             string                     `json:"pic"`
	UserLabel       string                     `json:"user_label"`
	Extension       map[string]json.RawMessage `json:"-"`
}

type wireDecoration struct {
	PendantURL     string                     `json:"pendant_url"`
	PendantDynamic string                     `json:"pendant_dynamic"`
	PendantName    string                     `json:"pendant_name"`
	SmallPicV3     string                     `json:"small_pic_v3"`
	WordV3         string                     `json:"word_v3"`
	SingerAvatar   string                     `json:"singer_avatar"`
	Extension      map[string]json.RawMessage `json:"-"`
}

type wireMembership struct {
	VipType   *uint32                    `json:"vip_type"`
	YType     *uint32                    `json:"y_type"`
	MType     *uint32                    `json:"m_type"`
	UserType  *uint32                    `json:"user_type"`
	UserYType *uint32                    `json:"user_y_type"`
	Extension map[string]json.RawMessage `json:"-"`
}

type wireImage struct {
	URL       string                     `json:"url"`
	Width     *uint32                    `json:"width"`
	Height    *uint32                    `json:"height"`
	Label     string                     `json:"label"`
	Extension map[string]json.RawMessage `json:"-"`
}

type wireCategory struct {
	ID        *uint64                    `json:"id"`
	Label     string                     `json:"label"`
	Icon      string                     `json:"icon"`
	Cnt       *uint64                    `json:"cnt"`
	Extension map[string]json.RawMessage `json:"-"`
}

type wireHotWord struct {
	Content   string                     `json:"content"`
	Count     *uint64                    `json:"count"`
	Extension map[string]json.RawMessage `json:"-"`
}

// convertPage 对齐 comment.rs:343-373。注意上游状态判定是
// `status.is_some_and(|s| s != 1)`（只看 status，不把 err_code 当二次错误门），
// 与通用 apierr.Success 不同——err_code 作为 service_code 保留在 DTO 中。
func convertPage(raw []byte) (*Page, error) {
	root, err := jsonutil.Parse(raw)
	if err != nil {
		return nil, apierr.Decode()
	}
	obj, ok := root.(map[string]any)
	if !ok {
		return nil, apierr.Decode()
	}
	var w wirePage
	if err := jsonutil.FromValue(obj, &w); err != nil {
		return nil, apierr.Decode()
	}
	fillExtension(obj, &w)
	if w.Status != nil && *w.Status != 1 {
		code := int64(0)
		if w.ErrCode != nil {
			code = *w.ErrCode
		}
		return nil, apierr.Business(code)
	}

	// 列表字段直接从 IR 解码，保留 #[serde(flatten)] 未映射键（wireComment.Extension）。
	comments, _ := collectionComments(obj["list"])
	categories := make([]Category, 0, len(w.ClassifyList))
	for _, c := range w.ClassifyList {
		categories = append(categories, Category{
			ID: c.ID, Label: c.Label, Icon: c.Icon, Cnt: c.Cnt, Extension: c.Extension,
		})
	}
	hotWords := make([]HotWord, 0, len(w.HotWordList))
	for _, h := range w.HotWordList {
		hotWords = append(hotWords, HotWord{Content: h.Content, Count: h.Count, Extension: h.Extension})
	}

	// singer_comments 独立于 list，来自 extension["star_cmts"]["list"]。
	// 对齐 comment.rs:348-358：list 映射为 SingerComments，其余未映射字段
	// 写入 unmapped_singer_comments，原 star_cmts 从 extension 剔除。
	singers := make([]Comment, 0)
	if rawStar, ok := w.Extension["star_cmts"]; ok {
		var star map[string]any
		if err := jsonutil.FromValue(mustParse(rawStar), &star); err == nil {
			if list, ok := star["list"]; ok {
				singers, _ = collectionComments(list)
			}
			delete(star, "list")
			if len(star) > 0 {
				if rest, err := json.Marshal(star); err == nil {
					w.Extension["unmapped_singer_comments"] = rest
				}
			}
		}
	}
	delete(w.Extension, "star_cmts")

	return &Page{
		ResourceID:     w.ChildrenID,
		Page:           w.CurrentPage,
		Total:          w.Count,
		ReplyTotal:     w.CommentsNum,
		MaximumPage:    w.MaxPage,
		ServiceCode:    w.ErrCode,
		Message:        w.Message,
		Comments:       comments,
		SingerComments: singers,
		Categories:     categories,
		HotWords:       hotWords,
		Extension:      w.Extension,
	}, nil
}

// convertComment 对齐 comment.rs:282-327。
func convertComment(w wireComment) Comment {
	ext := w.Extension
	if ext == nil {
		ext = map[string]json.RawMessage{}
	}
	images, unmappedImages := collectionT[wireImage, Image](mustParse(w.Images), func(i wireImage) Image {
		return Image{URL: i.URL, Width: i.Width, Height: i.Height, Label: i.Label, Extension: i.Extension}
	})
	previews, unmappedPreviews := collectionComments(mustParse(w.Replys))
	if unmappedImages != nil {
		ext["unmapped_images"] = unmappedImages
	}
	if unmappedPreviews != nil {
		ext["unmapped_previews"] = unmappedPreviews
	}
	return Comment{
		ID:            w.ID,
		ResourceID:    w.SpecialChildID,
		CategoryID:    w.SpecialID,
		ResourceName:  w.SpecialChildName,
		DisplayText:   w.SongShowText,
		Code:          w.Code,
		ThreadID:      w.Tid,
		ParentID:      w.Pid,
		OriginalID:    w.OriCmtID,
		Content:       w.Content,
		ParentContent: w.Pcontent,
		ParentUserID:  w.PuserID,
		UserID:        w.UserID,
		UserName:      w.UserName,
		AvatarURL:     domain.CoverURL(w.UserPic),
		CreatedAt:     w.Addtime,
		Location:      w.Location,
		MixSongID:     w.AlbumAudioID,
		ReplyCount:    w.ReplyNum,
		CommentsCount: w.CommentsNum,
		VipType:       w.VipType,
		YoungVipType:  w.YType,
		SvipLevel:     w.SvipLevel,
		ReplyCode:     w.IsReply,
		PublishedCode: w.IsPublish,
		Likes: Likes{
			Count: w.Like.Count, HasLike: w.Like.Haslike, HasOppose: w.Like.Hasoppose,
			LikeNum: w.Like.Likenum, OpposeNum: w.Like.Opposenum, Extension: w.Like.Extension,
		},
		Identity: IdentityInfo{
			StarVStatus: w.Vinfo9.StarVStatus, TmeStarStatus: w.Vinfo9.TmeStarStatus,
			ActorStatus: w.Vinfo9.ActorStatus, BizStatus: w.Vinfo9.BizStatus,
			CmtTalentStatus: w.Vinfo9.CmtTalentStatus, UserIDen: w.Vinfo9.UserIDen,
			SingerStatus: w.Vinfo9.SingerStatus, StudentStatus: w.Vinfo9.StudentStatus,
			AuthInfo: w.Vinfo9.AuthInfo, Pic: w.Vinfo9.Pic, UserLabel: w.Vinfo9.UserLabel,
			Extension: w.Vinfo9.Extension,
		},
		Decoration: Decoration{
			PendantURL: w.Udetail.PendantURL, PendantDynamic: w.Udetail.PendantDynamic,
			PendantName: w.Udetail.PendantName, SmallPicV3: w.Udetail.SmallPicV3,
			WordV3: w.Udetail.WordV3, SingerAvatar: w.Udetail.SingerAvatar,
			Extension: w.Udetail.Extension,
		},
		Membership: Membership{
			VipType: w.Vipinfo.VipType, YType: w.Vipinfo.YType, MType: w.Vipinfo.MType,
			UserType: w.Vipinfo.UserType, UserYType: w.Vipinfo.UserYType,
			Extension: w.Vipinfo.Extension,
		},
		Images:    images,
		Previews:  previews,
		Extension: ext,
	}
}

// collectionT 对齐 comment.rs:474-500 collection：
// Array → 逐条解码，坏条目进 unmapped；Null / 空串 "" → 空集合且无 unmapped；
// 其他形态 → 空集合 + 整个值作为 unmapped。
func collectionT[W any, D any](v any, mapFn func(W) D) ([]D, json.RawMessage) {
	out := make([]D, 0)
	if v == nil {
		return out, nil
	}
	if s, ok := v.(string); ok && s == "" {
		return out, nil
	}
	arr, ok := v.([]any)
	if !ok {
		b, err := json.Marshal(v)
		if err != nil {
			return out, nil
		}
		return out, b
	}
	unmapped := make([]any, 0)
	for _, e := range arr {
		var w W
		if err := jsonutil.FromValue(e, &w); err != nil {
			unmapped = append(unmapped, e)
			continue
		}
		fillExtension(e, &w)
		out = append(out, mapFn(w))
	}
	if len(unmapped) == 0 {
		return out, nil
	}
	b, err := json.Marshal(unmapped)
	if err != nil {
		return out, nil
	}
	return out, b
}

// collectionComments 是 collectionT 针对嵌套评论的特化（递归调用 convertComment）。
func collectionComments(v any) ([]Comment, json.RawMessage) {
	return collectionT[wireComment, Comment](v, convertComment)
}

// fillExtension 把 IR 对象中未被 wire 结构体 json tag 覆盖的键收进 Extension
// 字段（对齐上游 #[serde(flatten)] extension）。
func fillExtension(source any, target any) {
	obj, ok := source.(map[string]any)
	if !ok || obj == nil {
		return
	}
	rv := reflect.ValueOf(target)
	if rv.Kind() != reflect.Pointer || rv.IsNil() {
		return
	}
	f := rv.Elem().FieldByName("Extension")
	if !f.IsValid() || !f.CanSet() {
		return
	}
	known := map[string]bool{}
	t := rv.Elem().Type()
	for i := 0; i < t.NumField(); i++ {
		name := strings.Split(t.Field(i).Tag.Get("json"), ",")[0]
		if name != "" && name != "-" {
			known[name] = true
		}
	}
	ext := map[string]json.RawMessage{}
	for k, value := range obj {
		if known[k] || strings.EqualFold(k, "extension") {
			continue
		}
		b, err := json.Marshal(value)
		if err != nil {
			continue
		}
		ext[k] = b
	}
	f.Set(reflect.ValueOf(ext))
}

func mustParse(v any) any {
	switch t := v.(type) {
	case nil:
		return nil
	case json.RawMessage:
		if len(bytes.TrimSpace(t)) == 0 {
			return nil
		}
		parsed, err := jsonutil.Parse(t)
		if err != nil {
			return string(t) // 保留不可解析形态，交给 collectionT 归入 unmapped
		}
		return parsed
	case []byte:
		if len(bytes.TrimSpace(t)) == 0 {
			return nil
		}
		parsed, err := jsonutil.Parse(t)
		if err != nil {
			return string(t)
		}
		return parsed
	default:
		return v
	}
}
