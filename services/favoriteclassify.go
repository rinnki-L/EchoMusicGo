package services

// 收藏智能分类的本地规则（移植上游 modules/EchoMusic/Favorites/FavoriteClassificationRules.cpp
// 的 match()）与服务编排：拉分类版本 / 分类歌曲 / 歌曲扩展，并把本地规则命中的歌曲
// 落到服务端定义的类型卡片上。
//
// 纯函数部分（MatchFacts / Classify）不访问网络/时钟外的东西；now 由调用方注入。

import (
	"context"
	"sort"
	"strconv"

	"probe/api/youth_audio_cover"
	"probe/api/youth_audio_extend"
	"probe/api/youth_classify_songs"
	"probe/api/youth_classify_version"
	"probe/store"
)

// ClassifyFacts 是本地规则所需的最小歌曲事实（来自 youth_audio_extend）。
type ClassifyFacts struct {
	Published  *uint64
	Year       uint32
	Genre      uint64
	Attributes uint64
	BPM        uint64
	Language   string
	Artists    []ClassifyArtist
}

type ClassifyArtist struct {
	ID   string
	Name string
}

// ClassificationTags 是本地规则命中的标签。
type ClassificationTags struct {
	Published bool
	Artists   []ClassifyArtist
	Types     []int
}

// MatchFacts 移植 FavoriteClassificationRules.cpp:28-66 match()：已发布(1/3)才算，
// 按年代/节奏/语种/genre 位/attr 位产出分类类型。
func MatchFacts(f ClassifyFacts) ClassificationTags {
	var tags ClassificationTags
	if f.Published == nil || (*f.Published != 1 && *f.Published != 3) {
		return tags
	}
	tags.Published = true
	for _, a := range f.Artists {
		if a.Name != "" {
			tags.Artists = append(tags.Artists, a)
		}
	}
	if f.Year > 0 && f.Year < 2000 {
		tags.Types = append(tags.Types, 17)
	}
	if f.Genre&(1<<1) == 0 && f.BPM >= 120 {
		tags.Types = append(tags.Types, 19)
	}
	if f.Genre&(1<<22) == 0 && f.BPM > 0 && f.BPM < 85 {
		tags.Types = append(tags.Types, 20)
	}
	languages := []string{"国语", "粤语", "韩语", "日语", "英语"}
	for i, lang := range languages {
		if f.Language == lang {
			tags.Types = append(tags.Types, 21+i)
			break
		}
	}
	bits := [][2]uint{{26, 22}, {28, 1}, {29, 6}, {30, 2}, {31, 10}, {32, 16}}
	for _, b := range bits {
		if f.Genre&(1<<b[1]) != 0 {
			tags.Types = append(tags.Types, int(b[0]))
		}
	}
	if f.Attributes&(1<<9) != 0 {
		tags.Types = append(tags.Types, 27)
	}
	if f.Attributes&(1<<27) != 0 {
		tags.Types = append(tags.Types, 33)
	}
	return tags
}

// ClassifySource 是被分类的收藏歌曲一行。
type ClassifySource struct {
	SongID      int64
	CollectedAt int64 // 收藏时间（秒），<=0 表示未知
}

// ClassifyCard 是服务端定义的一张分类卡片。
type ClassifyCard struct {
	Type     int64
	Name     string
	ArtistID string
	Minimum  uint64
	Version  uint64
	Count    uint64
	FirstID  string
}

type ClassifyGroup struct {
	Title string
	Types []int64
	Limit uint64
}

type ClassifyDefinition struct {
	Cards   []ClassifyCard
	Groups  []ClassifyGroup
	Minimum uint64
	Visible bool
}

// ClassifyResultCard 是本地聚合出的一张可展示卡片。
type ClassifyResultCard struct {
	Key     string
	Name    string
	Type    int64
	Count   int
	First   int64
	SongIDs []int64
}

type ClassifyResult struct {
	SelectedIDs []int64
	Cards       []ClassifyResultCard
}

// Classify 移植 FavoriteClassificationRules.cpp:79-190 classify() 的核心：
// 逐首结算本地规则 → 归集到类型/歌手/周年，再按服务端定义卡片装配，套用
// minimum/visible/limit；选中卡片的过滤范围不受显示阈值影响。
func Classify(source []ClassifySource, def ClassifyDefinition, facts map[int64]ClassifyFacts, selectedKey string, now int64) ClassifyResult {
	var result ClassifyResult
	typeIDs := map[int][]int64{}
	artistIDs := map[ClassifyArtist][]int64{}
	anniv := map[int][]int64{}
	seen := map[int64]bool{}
	for _, row := range source {
		id := row.SongID
		if id <= 0 || seen[id] {
			continue
		}
		seen[id] = true
		f, ok := facts[id]
		if !ok {
			continue
		}
		tags := MatchFacts(f)
		if !tags.Published {
			continue
		}
		if row.CollectedAt > 0 && row.CollectedAt < now {
			if years := int((now - row.CollectedAt) / int64(365.25*86400)); years > 0 {
				anniv[years] = append(anniv[years], id)
			}
		}
		for _, a := range tags.Artists {
			ids := artistIDs[a]
			if len(ids) == 0 || ids[len(ids)-1] != id {
				artistIDs[a] = append(ids, id)
			}
		}
		for _, t := range tags.Types {
			typeIDs[t] = append(typeIDs[t], id)
		}
	}

	serverArtists := map[string]bool{}
	for _, c := range def.Cards {
		if c.Type == 14 {
			serverArtists[c.ArtistID] = true
		}
	}

	byType := map[int64][]ClassifyResultCard{}
	addLocal := func(card ClassifyCard, suffix, label string, ids []int64, visible bool) {
		key := strconv.FormatInt(card.Type, 10) + ":" + suffix
		if key == selectedKey {
			result.SelectedIDs = ids
		}
		if !visible || len(ids) == 0 || uint64(len(ids)) < card.Minimum {
			return
		}
		byType[card.Type] = append(byType[card.Type], ClassifyResultCard{
			Key: key, Name: label, Type: card.Type, Count: len(ids), First: ids[0], SongIDs: ids,
		})
	}

	for _, c := range def.Cards {
		switch {
		case c.Type == 13: // 周年，倒序，最多 4 张
			keys := sortedDesc(anniv)
			for _, n := range keys {
				label := replaceN(c.Name, n)
				addLocal(c, strconv.Itoa(n), label, anniv[n], len(byType[13]) < 4)
			}
		case c.Type == 15: // 歌手
			artists := make([]ClassifyArtist, 0, len(artistIDs))
			for a := range artistIDs {
				artists = append(artists, a)
			}
			sort.SliceStable(artists, func(i, j int) bool {
				return len(artistIDs[artists[i]]) > len(artistIDs[artists[j]])
			})
			for _, a := range artists {
				addLocal(c, a.ID+":"+a.Name, a.Name, artistIDs[a], !serverArtists[a.ID])
			}
		case c.Type == 16: // 保留位，无规则
			continue
		case c.Type == 17 || (c.Type >= 19 && c.Type <= 33):
			visible := true
			if c.Type == 21 {
				visible = !(len(source) > 100 && len(typeIDs[21])*2 <= len(source))
			}
			addLocal(c, "", c.Name, typeIDs[int(c.Type)], visible)
		default:
			if c.Count > 0 {
				key := strconv.FormatInt(c.Type, 10) + ":" + c.ArtistID + ":" + c.Name
				byType[c.Type] = append(byType[c.Type], ClassifyResultCard{
					Key: key, Name: c.Name, Type: c.Type, Count: int(c.Count), First: parseClassifyID(c.FirstID),
				})
			}
		}
	}

	// 按服务端分组顺序与 limit 摊平。
	for _, g := range def.Groups {
		remaining := int(^uint(0) >> 1)
		if g.Limit > 0 {
			remaining = int(g.Limit)
		}
		for _, cid := range g.Types {
			for _, card := range byType[cid] {
				if remaining <= 0 {
					break
				}
				remaining--
				result.Cards = append(result.Cards, card)
			}
		}
	}
	if uint64(len(result.Cards)) < def.Minimum || !def.Visible {
		result.Cards = nil
	}
	return result
}

func sortedDesc(m map[int][]int64) []int {
	keys := make([]int, 0, len(m))
	for k := range m {
		keys = append(keys, k)
	}
	sort.Sort(sort.Reverse(sort.IntSlice(keys)))
	return keys
}

func replaceN(name string, n int) string {
	out := ""
	for {
		i := indexOf(name, "{n}")
		if i < 0 {
			return out + name
		}
		out += name[:i] + strconv.Itoa(n)
		name = name[i+3:]
	}
}

func indexOf(s, sub string) int {
	for i := 0; i+len(sub) <= len(s); i++ {
		if s[i:i+len(sub)] == sub {
			return i
		}
	}
	return -1
}

func parseClassifyID(s string) int64 {
	v, _ := strconv.ParseInt(s, 10, 64)
	return v
}

// ---- 服务编排 ----

// FavoriteClassifyService 拉分类版本/歌曲/扩展并做本地分类。
type FavoriteClassifyService struct {
	st     *store.Store
	client discoveryCaller
}

// NewFavoriteClassify 构造服务。
func NewFavoriteClassify(st *store.Store, client discoveryCaller) *FavoriteClassifyService {
	return &FavoriteClassifyService{st: st, client: client}
}

// Version 拉分类版本定义。
func (s *FavoriteClassifyService) Version(ctx context.Context, version uint64) (*youth_classify_version.Classification, error) {
	id, err := Identity(s.st)
	if err != nil {
		return nil, err
	}
	return youth_classify_version.Execute(ctx, s.client, id, youth_classify_version.Query{Version: version})
}

// Songs 拉某分类的歌曲 id/scid。
func (s *FavoriteClassifyService) Songs(ctx context.Context, cid uint32, name string) (*youth_classify_songs.Songs, error) {
	id, err := Identity(s.st)
	if err != nil {
		return nil, err
	}
	return youth_classify_songs.Execute(ctx, s.client, id, youth_classify_songs.Query{CID: cid, Name: name})
}

// Extend 批量拉歌曲扩展事实。
func (s *FavoriteClassifyService) Extend(ctx context.Context, ids []uint64) (*youth_audio_extend.Extend, error) {
	id, err := Identity(s.st)
	if err != nil {
		return nil, err
	}
	return youth_audio_extend.Execute(ctx, s.client, id, youth_audio_extend.Query{IDs: ids})
}

// Cover 拉收藏封面兜底。
func (s *FavoriteClassifyService) Cover(ctx context.Context, mixID uint64) (*youth_audio_cover.Cover, error) {
	id, err := Identity(s.st)
	if err != nil {
		return nil, err
	}
	return youth_audio_cover.Execute(ctx, s.client, id, youth_audio_cover.Query{ID: mixID})
}
