package store

// 搜索历史：搜索成功后由界面层调用 AddSearchHistory 落盘。
//
// 文件格式是 {"terms":["最新", ...]}（store/types.go 的 SearchHistory）；
// 早期版本可能写成裸数组 ["a","b"]，读取时两种都接受，写回统一成对象形式。
// 读坏文件报错而不静默覆盖：调用方（界面）只提示一句，搜索本身仍可用。

import (
	"bytes"
	"encoding/json"
	"fmt"
	"strings"
)

// SearchHistoryLimit 是搜索历史保留条数（最新在前）。
const SearchHistoryLimit = 20

// LoadSearchHistory 读取搜索历史；文件不存在时返回空切片与 nil。
// 读取时会再去一次重、去掉空白项并截断到 SearchHistoryLimit，兼容旧文件里
// 超长/重复/空串的历史。
func LoadSearchHistory(st *Store) ([]string, error) {
	if st == nil {
		return nil, errNilStore
	}
	var raw json.RawMessage
	found, err := st.Read(HistoryFile, &raw)
	if err != nil {
		return nil, err
	}
	if !found {
		return []string{}, nil
	}
	terms, err := decodeSearchHistory(raw)
	if err != nil {
		return nil, err
	}
	return terms, nil
}

// AddSearchHistory 把 term 插到最前、去重并截断，随后原子落盘。
// term 为空（或全是空白）时只返回当前历史，不写文件。
func AddSearchHistory(st *Store, term string) ([]string, error) {
	if st == nil {
		return nil, errNilStore
	}
	term = strings.TrimSpace(term)
	current, err := LoadSearchHistory(st)
	if err != nil {
		// 旧文件损坏：不静默覆盖用户数据，交给调用方决定。
		return nil, err
	}
	if term == "" {
		return current, nil
	}
	terms := make([]string, 0, len(current)+1)
	terms = append(terms, term)
	for _, old := range current {
		if old == term {
			continue
		}
		terms = append(terms, old)
	}
	if len(terms) > SearchHistoryLimit {
		terms = terms[:SearchHistoryLimit]
	}
	if err := st.Write(HistoryFile, SearchHistory{Terms: terms}, false); err != nil {
		return nil, err
	}
	return terms, nil
}

// ClearSearchHistory 删除历史文件；不存在视为成功。
func ClearSearchHistory(st *Store) error {
	if st == nil {
		return errNilStore
	}
	return st.Remove(HistoryFile)
}

// decodeSearchHistory 兼容两种历史文件形状：
//   - 对象 {"terms":[...]}（当前格式）
//   - 裸数组 [...]（早期格式）
func decodeSearchHistory(raw []byte) ([]string, error) {
	trimmed := bytes.TrimSpace(raw)
	if len(trimmed) == 0 {
		return nil, fmt.Errorf("store: 搜索历史内容为空")
	}
	var terms []string
	switch trimmed[0] {
	case '[':
		if err := json.Unmarshal(trimmed, &terms); err != nil {
			return nil, fmt.Errorf("store: 搜索历史格式无效: %w", err)
		}
	case '{':
		var history SearchHistory
		if err := json.Unmarshal(trimmed, &history); err != nil {
			return nil, fmt.Errorf("store: 搜索历史格式无效: %w", err)
		}
		terms = history.Terms
	default:
		return nil, fmt.Errorf("store: 搜索历史格式无效")
	}
	return normalizeHistory(terms), nil
}

// normalizeHistory 去空白、去重（保留首次出现）、截断到上限。
func normalizeHistory(terms []string) []string {
	out := make([]string, 0, len(terms))
	seen := make(map[string]struct{}, len(terms))
	for _, term := range terms {
		term = strings.TrimSpace(term)
		if term == "" {
			continue
		}
		if _, ok := seen[term]; ok {
			continue
		}
		seen[term] = struct{}{}
		out = append(out, term)
		if len(out) >= SearchHistoryLimit {
			break
		}
	}
	return out
}
