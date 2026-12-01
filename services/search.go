package services

// 搜索页辅助编排：热搜（search_hot）+ 输入联想（search_suggest）+ 搜索历史。
//
// 与 bridge.go 的 SearchFunc 分开：搜索分页是另一件事，本次不动 SearchFunc
// 的签名。这里只做端点调用与 DTO 收窄，让 ui 不直接依赖 api 包。
//
// 依赖方向：services → api/store → apiutil/domain，不 import ui。

import (
	"context"
	"fmt"
	"strings"

	"probe/api/search_default"
	"probe/api/search_hot"
	"probe/api/search_suggest"
	"probe/apiutil"
	"probe/domain"
	"probe/store"
)

// 联想条数沿用上游默认值（search_suggest.rs:100-105 的 default_limit=10）：
// 由 api/search_suggest.Execute 在 Query 的 limit 为 0 时填充，这里不重复默认值。

// DefaultSearchWords 是搜索框默认词：Main 首选（空串表示服务端没给），
// Words 是去重后的全部候选。
type DefaultSearchWords struct {
	Main  string
	Words []string
}

// SearchService 是搜索页顶部区块的编排入口。零值不可用，必须用 NewSearch。
type SearchService struct {
	st     *store.Store
	client EndpointCaller
}

// NewSearch 构造搜索页服务。st 用于搜索历史读写，可为 nil（历史不可用）。
func NewSearch(st *store.Store, client EndpointCaller) *SearchService {
	return &SearchService{st: st, client: client}
}

func (s *SearchService) ready() error {
	if s == nil || s.client == nil {
		return fmt.Errorf("services: 缺少传输客户端")
	}
	return nil
}

func (s *SearchService) identity() (apiutil.Identity, error) {
	return Identity(s.st)
}

// HotSearches 拉热搜分组（search_hot）。不缓存：热词随时变。
func (s *SearchService) HotSearches(ctx context.Context) ([]domain.HotSearchGroup, error) {
	if err := s.ready(); err != nil {
		return nil, err
	}
	id, err := s.identity()
	if err != nil {
		return nil, err
	}
	return search_hot.Execute(ctx, s.client, id)
}

// Suggest 拉输入联想（search_suggest），把分组拍平成去重后的联想词。
// 空关键词直接返回空切片，不发请求（上游 Execute 也会以 input 错误拒绝）。
// 四个 limit 留 0：由 api/search_suggest 按上游 default_limit=10 填充，
// 这里不重复一份默认值。
// 联想失败不影响搜索：调用方只隐藏联想区。
func (s *SearchService) Suggest(ctx context.Context, keyword string) ([]string, error) {
	keyword = strings.TrimSpace(keyword)
	if keyword == "" {
		return []string{}, nil
	}
	if err := s.ready(); err != nil {
		return nil, err
	}
	id, err := s.identity()
	if err != nil {
		return nil, err
	}
	res, apiErr := search_suggest.Execute(ctx, s.client, id, search_suggest.Query{Keyword: keyword})
	if apiErr != nil {
		return nil, apiErr
	}
	if res == nil {
		return []string{}, nil
	}
	return flattenSuggestions(res), nil
}

// flattenSuggestions 按分组顺序收集联想词，去掉空白与重复项（保留首次出现）。
// 只保留纯文本：点击后直接用它发起搜索，不做 jump 跳转（本次范围之外）。
func flattenSuggestions(res *search_suggest.Suggestions) []string {
	if res == nil {
		return []string{}
	}
	out := make([]string, 0)
	seen := make(map[string]struct{})
	for _, group := range res.Groups {
		for _, item := range group.Items {
			text := strings.TrimSpace(item.Text)
			if text == "" {
				continue
			}
			if _, ok := seen[text]; ok {
				continue
			}
			seen[text] = struct{}{}
			out = append(out, text)
		}
	}
	return out
}

// DefaultWords 拉搜索框默认词（search_default）。这些词是搜索页在用户输入前
// 展示的推荐入口，点击即搜索。服务端没给词时返回空结果，不编造默认关键词。
// 上游该端点不要求登录（api/search_default/op.go 只用 userid 字段）。
func (s *SearchService) DefaultWords(ctx context.Context) (*DefaultSearchWords, error) {
	if err := s.ready(); err != nil {
		return nil, err
	}
	id, err := s.identity()
	if err != nil {
		return nil, err
	}
	res, apiErr := search_default.Execute(ctx, s.client, id)
	if apiErr != nil {
		return nil, apiErr
	}
	if res == nil {
		return &DefaultSearchWords{}, nil
	}
	words := make([]string, 0, len(res.Promotions))
	seen := make(map[string]struct{}, len(res.Promotions))
	for _, promo := range res.Promotions {
		// main_title 是搜索框里的主词，title 是活动标题；优先主词，
		// 两者都为空就跳过（副标题不当作可搜索关键词）。
		word := strings.TrimSpace(promo.MainTitle)
		if word == "" {
			word = strings.TrimSpace(promo.Title)
		}
		if word == "" {
			continue
		}
		if _, ok := seen[word]; ok {
			continue
		}
		seen[word] = struct{}{}
		words = append(words, word)
	}
	if len(words) > defaultSearchWordsShown {
		words = words[:defaultSearchWordsShown]
	}
	out := &DefaultSearchWords{Words: words}
	if len(words) > 0 {
		out.Main = words[0]
	}
	return out, nil
}

// defaultSearchWordsShown 是默认词最多展示条数：搜索框下的一排入口，
// 铺太多会挤掉热搜。
const defaultSearchWordsShown = 8

// History 读搜索历史（最新在前）。
func (s *SearchService) History() ([]string, error) {
	return store.LoadSearchHistory(s.st)
}

// RecordSearch 把关键词写进搜索历史（去重、最新在前、上限 20 条）。
func (s *SearchService) RecordSearch(keyword string) ([]string, error) {
	return store.AddSearchHistory(s.st, keyword)
}

// ClearHistory 清空搜索历史。
func (s *SearchService) ClearHistory() error {
	return store.ClearSearchHistory(s.st)
}
