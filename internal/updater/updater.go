// Package updater 是对外分发版的轻量更新检查器：查询 GitHub Releases 的最新发布并与
// 当前版本比较，给出「是否有更新 + 下载页」。不做自动下载/替换（安装是平台相关且高风险，
// 交由用户从发布页下载；流程见 README）。
//
// 纯 Go、仅用 net/http；HTTP 客户端与 API base 可注入以便单测。错误文本不打印响应体。
package updater

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"strconv"
	"strings"
	"time"
)

// DefaultAPIBase 是 GitHub Releases API 根。
const DefaultAPIBase = "https://api.github.com"

// Release 是检查结果：最新版本号、发布页、说明与资产。
type Release struct {
	Version     string
	PageURL     string
	Notes       string
	PublishedAt time.Time
	Assets      []Asset
}

// Asset 是发布里的一个下载资产。
type Asset struct {
	Name        string
	DownloadURL string
	Size        int64
}

// Checker 查询 {APIBase}/repos/{Owner}/{Repo}/releases/latest。
type Checker struct {
	HTTPClient *http.Client
	APIBase    string
	Owner      string
	Repo       string
}

// Latest 拉取最新 release。错误不包含响应体（可能很大），只给稳定文案。
func (c Checker) Latest(ctx context.Context) (*Release, error) {
	base := strings.TrimRight(c.APIBase, "/")
	if base == "" {
		base = DefaultAPIBase
	}
	url := fmt.Sprintf("%s/repos/%s/%s/releases/latest", base, c.Owner, c.Repo)
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, url, nil)
	if err != nil {
		return nil, fmt.Errorf("更新检查：请求无效")
	}
	req.Header.Set("Accept", "application/vnd.github+json")
	req.Header.Set("User-Agent", "echo-music-go-updater")
	client := c.HTTPClient
	if client == nil {
		client = http.DefaultClient
	}
	resp, err := client.Do(req)
	if err != nil {
		return nil, fmt.Errorf("更新检查：网络请求失败")
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("更新检查：服务返回 %d（仓库可能无 release）", resp.StatusCode)
	}
	var wire struct {
		TagName     string `json:"tag_name"`
		HTMLURL     string `json:"html_url"`
		Body        string `json:"body"`
		PublishedAt string `json:"published_at"`
		Assets      []struct {
			Name               string `json:"name"`
			BrowserDownloadURL string `json:"browser_download_url"`
			Size               int64  `json:"size"`
		} `json:"assets"`
	}
	if err := json.NewDecoder(resp.Body).Decode(&wire); err != nil {
		return nil, fmt.Errorf("更新检查：响应解析失败")
	}
	if wire.TagName == "" {
		return nil, fmt.Errorf("更新检查：缺少版本号")
	}
	out := &Release{
		Version: strings.TrimPrefix(wire.TagName, "v"),
		PageURL: wire.HTMLURL,
		Notes:   wire.Body,
	}
	if t, err := time.Parse(time.RFC3339, wire.PublishedAt); err == nil {
		out.PublishedAt = t
	}
	for _, a := range wire.Assets {
		out.Assets = append(out.Assets, Asset{Name: a.Name, DownloadURL: a.BrowserDownloadURL, Size: a.Size})
	}
	return out, nil
}

// IsNewer 报告 latest 是否比 current 新。版本形如 x[.y[.z]][-pre]；带 -pre 的当前版本
// 视为同基线的预发布，发布版更新。解析失败返回 false。
func IsNewer(current, latest string) bool {
	cur, curPre, ok1 := parseVersion(current)
	lat, latPre, ok2 := parseVersion(latest)
	if !ok1 || !ok2 {
		return false
	}
	for i := 0; i < 3; i++ {
		if lat[i] != cur[i] {
			return lat[i] > cur[i]
		}
	}
	// 同基线：pre 为空表示正式版，正式版 > 预发布。
	if curPre != "" && latPre == "" {
		return true
	}
	return false
}

func parseVersion(v string) ([3]int, string, bool) {
	v = strings.TrimSpace(strings.TrimPrefix(strings.TrimSpace(v), "v"))
	var out [3]int
	pre := ""
	if i := strings.IndexByte(v, '-'); i >= 0 {
		pre = v[i+1:]
		v = v[:i]
	}
	parts := strings.Split(v, ".")
	if len(parts) == 0 || len(parts) > 3 {
		return out, "", false
	}
	for i, p := range parts {
		n, err := strconv.Atoi(p)
		if err != nil {
			return out, "", false
		}
		out[i] = n
	}
	return out, pre, true
}
