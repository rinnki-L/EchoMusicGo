// Package services 是业务编排层：把 api 的强类型端点适配成 ui/player 需要的函数签名。
// 依赖方向：ui → services → api → apiutil/domain（见 docs/architecture/01-architecture.md）。
// 本文件是 L0 接线用的最小编排：搜索适配 + 取址适配 + 匿名设备身份。
package services

import (
	"context"
	"fmt"
	"strconv"
	"strings"

	"probe/api/playback"
	"probe/api/search"
	"probe/apiutil"
	"probe/domain"
	"probe/player"
)

// AnonymousIdentity 返回匿名设备态身份（仅 L0 联调，禁止进入生产配置）。
// MID/DFID 非空以过 validateIdentity（apiutil/request.go:266-273）；
// UserID=0/Token/T1 空表示未登录。
// 注意：固定 MID + userID=0 会让所有匿名实例共享同一 tracker key
// （apiutil/signature.go:41-46），服务端可能统一限流/封禁；L1 落地
// RegisterDev 端点后必须替换为真实设备 ID。
func AnonymousIdentity() apiutil.Identity {
	return apiutil.Identity{
		MID:  "00000000000000000000000000000000",
		DFID: "0",
	}
}

// SearchFunc 返回 ui.New 需要的搜索函数签名。
// 调 search.ExecuteDTO 直接拿强类型结果，省去 JSON 序列化往返。
func SearchFunc(c search.Client, id apiutil.Identity) func(context.Context, string) ([]domain.SearchSong, error) {
	return func(ctx context.Context, kw string) ([]domain.SearchSong, error) {
		res, err := search.ExecuteDTO(ctx, c, id, domain.SearchQuery{
			Keyword: kw, Kind: domain.KindSong, Page: 1, PageSize: 30,
		})
		if err != nil {
			return nil, err
		}
		page, ok := res.Value.(*domain.Page[domain.SearchSong])
		if !ok || res.Kind != domain.ResultsSongs {
			return nil, fmt.Errorf("搜索结果类型异常: %q", res.Kind)
		}
		return page.Items, nil
	}
}

// ResolveFunc 返回 ui.New 需要的取址函数签名。
// 把 SearchSong 映射成 playback.Query（domain/playback.go:61-69），
// 再把 PlaybackSource 映射成 player.Source。
func ResolveFunc(c playback.Client, id apiutil.Identity) func(context.Context, domain.SearchSong) (player.Source, error) {
	return func(ctx context.Context, s domain.SearchSong) (player.Source, error) {
		songID, err := parseID("歌曲", s.ID)
		if err != nil {
			return player.Source{}, err
		}
		albumID, err := parseID("专辑", s.AlbumID)
		if err != nil {
			return player.Source{}, err
		}
		src, err := playback.Resolve(ctx, c, id, domain.Query{
			Hash: s.Hash, SongID: songID, AlbumID: albumID,
			Quality: domain.QualityStandard, Effect: domain.EffectNone,
		})
		if err != nil {
			return player.Source{}, err
		}
		if src == nil {
			return player.Source{}, fmt.Errorf("音源为空")
		}
		// player.Open 支持主 URL 为空、仅走 Backup 的情况（player.go:52-93），
		// 故只有两者都空才判无可用 URL。
		if len(src.URLs) == 0 && len(src.BackupURLs) == 0 {
			return player.Source{}, fmt.Errorf("音源没有可用 URL")
		}
		out := player.Source{
			Backup:  append([]string(nil), src.BackupURLs...),
			Headers: nil, // tracker URL 已带 key/auth；如需额外 header 在此扩展
		}
		if len(src.URLs) > 0 {
			out.URL = src.URLs[0]
		}
		return out, nil
	}
}

// parseID 把上游文本 ID 解析为 uint64，错误信息固定文案（不回显原始输入）。
func parseID(field, value string) (uint64, error) {
	id, err := strconv.ParseUint(strings.TrimSpace(value), 10, 64)
	if err != nil {
		return 0, fmt.Errorf("%s ID 无效", field)
	}
	return id, nil
}
