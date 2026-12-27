package services

// 播放地址域名亲和（对齐上游 services/playback/DomainAffinity.cpp 的评分部分）。
//
// 说明：上游还包含「网络身份探测」（平台/位置权限）来决定按哪个网络给域名打分；
// Go 侧没有该平台能力，这里按单一逻辑网络记分（等价于已授权的单网络），只移植
// 核心语义：
//   - 评分：成功 +1（封顶 int32 上限）、并把连续失败清零；失败在「已有连续失败」
//     时扣 1 分（首败不扣）、并把失败计数 +1（DomainAffinity.cpp:284-297）。
//   - 优选：域名总分 > threshold(20) 才参与排序；按域名分数稳定降序（同分保序）。
//   - 失败降权：连续失败两次后分数下降，后续取址自然把更稳的域名排到前面，
//     减少反复撞坏域名导致的取址失败。
//
// 持久化：域名分数是非敏感数据，存 JSON 数据集 domain_scores（0644）。
// 排序只改候选 URL 的顺序，绝不改写 URL 本身（签名 URL 属于其源请求）。

import (
	"net/url"
	"sort"
	"strings"
	"sync"

	"probe/store"
)

// DomainScoresFile 是域名分数据集名。
const DomainScoresFile = "domain_scores"

// affinityThreshold 对齐 DomainAffinity.cpp:19：总分超过它才开始排序。
const affinityThreshold = 20

// domainStat 是单个域名的统计。
type domainStat struct {
	Score    int `json:"score"`
	Failures int `json:"failures"`
}

// domainScores 是持久化形态。
type domainScores struct {
	Domains map[string]domainStat `json:"domains"`
}

// DomainAffinity 记录/查询域名分数并据此排序候选 URL。
type DomainAffinity struct {
	st *store.Store

	mu      sync.Mutex
	loaded  bool
	enabled bool
	scores  map[string]domainStat
}

// NewDomainAffinity 构造域名亲和；默认启用。
func NewDomainAffinity(st *store.Store) *DomainAffinity {
	return &DomainAffinity{st: st, enabled: true, scores: map[string]domainStat{}}
}

// SetEnabled 开/关排序（关闭时 Rank 原样返回，但仍可记录）。
func (d *DomainAffinity) SetEnabled(enabled bool) {
	if d == nil {
		return
	}
	d.mu.Lock()
	d.enabled = enabled
	d.mu.Unlock()
}

func (d *DomainAffinity) load() {
	if d.loaded {
		return
	}
	d.loaded = true
	if d.st == nil {
		return
	}
	var stored domainScores
	found, err := d.st.Read(DomainScoresFile, &stored)
	if err != nil || !found || stored.Domains == nil {
		return
	}
	d.scores = stored.Domains
}

func (d *DomainAffinity) save() {
	if d.st == nil {
		return
	}
	_ = d.st.Write(DomainScoresFile, domainScores{Domains: d.scores}, false)
}

// Rank 按域名分数稳定降序重排 urls；未启用、候选少于 2、域名不可解析或总分
// 未超过阈值时原样返回（返回副本，调用方可安全使用）。
func (d *DomainAffinity) Rank(urls []string) []string {
	out := append([]string(nil), urls...)
	if d == nil || len(urls) < 2 {
		return out
	}
	d.mu.Lock()
	defer d.mu.Unlock()
	d.load()
	if !d.enabled {
		return out
	}
	if d.totalLocked() <= affinityThreshold {
		return out
	}
	weights := make(map[string]int, len(out))
	for _, u := range out {
		host := domainOf(u)
		if host == "" {
			return out // 有一个不可解析就完全不排序（保守）
		}
		weights[u] = d.scores[host].Score
	}
	sort.SliceStable(out, func(i, j int) bool {
		return weights[out[i]] > weights[out[j]]
	})
	return out
}

// Observe 记录一次某 URL 的播放成功/失败。
func (d *DomainAffinity) Observe(rawURL string, success bool) {
	if d == nil {
		return
	}
	host := domainOf(rawURL)
	if host == "" {
		return
	}
	d.mu.Lock()
	defer d.mu.Unlock()
	d.load()
	stat := d.scores[host]
	if success {
		if stat.Score < 1<<31-1 {
			stat.Score++
		}
		stat.Failures = 0
	} else {
		if stat.Failures > 0 && stat.Score > 0 {
			stat.Score--
		}
		if stat.Failures < 1<<31-1 {
			stat.Failures++
		}
	}
	d.scores[host] = stat
	d.save()
}

// DomainScore 返回某域名的当前分数（诊断/UI 用）。
func (d *DomainAffinity) DomainScore(host string) (score, failures int) {
	if d == nil {
		return 0, 0
	}
	d.mu.Lock()
	defer d.mu.Unlock()
	d.load()
	stat := d.scores[strings.ToLower(host)]
	return stat.Score, stat.Failures
}

// Reset 清空所有分数。
func (d *DomainAffinity) Reset() {
	if d == nil {
		return
	}
	d.mu.Lock()
	defer d.mu.Unlock()
	d.scores = map[string]domainStat{}
	d.loaded = true
	if d.st != nil {
		_ = d.st.Remove(DomainScoresFile)
	}
}

func (d *DomainAffinity) totalLocked() int {
	total := 0
	for _, stat := range d.scores {
		total += stat.Score
	}
	return total
}

// domainOf 对齐 DomainAffinity.cpp:26-45：http(s) 主机、无 userinfo、含点、
// 非 IP 字面量。不可解析或不合规返回空串。
func domainOf(value string) string {
	u, err := url.Parse(value)
	if err != nil {
		return ""
	}
	if u.Scheme != "http" && u.Scheme != "https" {
		return ""
	}
	if u.User != nil {
		return ""
	}
	host := strings.ToLower(u.Hostname())
	if host == "" || !strings.Contains(host, ".") {
		return ""
	}
	// 排除 IPv4/IPv6 字面量（上游 QHostAddress(host).isNull() 为真才接受）。
	if isIPLiteral(host) {
		return ""
	}
	return host
}

func isIPLiteral(host string) bool {
	// IPv4：全是数字与点。
	allDigitsDots := true
	for i := 0; i < len(host); i++ {
		c := host[i]
		if !(c >= '0' && c <= '9' || c == '.') {
			allDigitsDots = false
			break
		}
	}
	if allDigitsDots {
		return true
	}
	// IPv6：含冒号（url.Hostname 已去方括号）。
	return strings.Contains(host, ":")
}
