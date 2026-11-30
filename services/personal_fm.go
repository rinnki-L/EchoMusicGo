package services

// 私人 FM 编排：预览取批（play）/ 不喜欢反馈（garbage）。
//
// 端点契约见 api/personal_fm（对齐上游 module/personal_fm.rs）。本层只做两件事：
//  1. 把上游 controller 组装的 FM 请求（ApiClient.h:161-169 的 FmRequest）映射成
//     api/personal_fm.Query，逐字对齐参数名与默认值；
//  2. 用 store 里的设备/账号身份合成一次请求快照。
//
// 逐字对齐的字段语义（上游 services/playback/PersonalFmController.cpp 实测）：
//   - action：登录预览/切歌池用 login/change_song_pool，取下一批用 play，
//     不喜欢用 garbage；缺省 play。
//   - mode：normal/small/peak/radio，缺省 normal。
//   - song_pool_id：0..2（>2 由 api 层拒绝，报 input 错误）。
//   - remain_songcnt：上游传当前缓冲剩余数；本层无状态，Next 传 0，
//     调用方需要时用 Fetch 显式指定。
//   - hash：曲目 hash；songid：优先 audio_id，其次 MixSongID（上游
//     parameters() 的 `audio_id > 0 ? audio_id : track->songId` 回退链）；
//     cur_mark：personal_fm.mark；playtime：播放位置秒数。
//
// 错误纪律（AGENTS.md 硬约束）：只透传 api 层错误或返回固定文案，绝不把
// URL、签名 query、token 拼进 error。

import (
	"context"
	"fmt"
	"strconv"
	"strings"

	"probe/api/personal_fm"
	"probe/domain"
	"probe/store"
)

// FMRequest 是私人 FM 请求的组装形态，对齐上游 ApiClient::FmRequest
// （ApiClient.h:161-169）。零值即「normal 模式、play 动作、pohot 0、无曲目反馈」。
type FMRequest struct {
	Mode          personal_fm.Mode
	Action        personal_fm.Action
	SongPoolID    uint32
	RemainSongCnt uint32
	IsOverplay    bool
	Hash          string
	SongID        *uint64
	Playtime      *uint64
	CurMark       string
}

// PersonalFMService 是私人 FM 的编排入口。零值不可用，必须用 NewPersonalFM。
type PersonalFMService struct {
	st     *store.Store
	client EndpointCaller
}

// NewPersonalFM 构造私人 FM 服务。st 用于合成身份，client 是端点传输。
func NewPersonalFM(st *store.Store, client EndpointCaller) *PersonalFMService {
	return &PersonalFMService{st: st, client: client}
}

func (s *PersonalFMService) ready() error {
	if s == nil || s.st == nil {
		return fmt.Errorf("services: 缺少存储")
	}
	if s.client == nil {
		return fmt.Errorf("services: 缺少传输客户端")
	}
	return nil
}

// Next 取下一批私人 FM 歌曲（Action=play）。上游取下一批时 remain_songcnt
// 传当前缓冲剩余数；本层不持有缓冲，传 0，等价于「从头取一批」。
func (s *PersonalFMService) Next(ctx context.Context) ([]personal_fm.FmSong, error) {
	return s.Fetch(ctx, FMRequest{Action: personal_fm.ActionPlay})
}

// Fetch 按给定请求取一批 FM 歌曲。action/mode 为空时由 api 层回落到缺省值
// （play / normal），与上游 serde 默认一致。
func (s *PersonalFMService) Fetch(ctx context.Context, req FMRequest) ([]personal_fm.FmSong, error) {
	if err := s.ready(); err != nil {
		return nil, err
	}
	id, err := Identity(s.st)
	if err != nil {
		return nil, err
	}
	res, apiErr := personal_fm.Execute(ctx, s.client, id, personal_fm.Query{
		Mode:          req.Mode,
		Action:        req.Action,
		SongPoolID:    req.SongPoolID,
		RemainSongCnt: req.RemainSongCnt,
		IsOverplay:    req.IsOverplay,
		Hash:          req.Hash,
		SongID:        req.SongID,
		Playtime:      req.Playtime,
		CurMark:       req.CurMark,
	})
	if apiErr != nil {
		return nil, apiErr
	}
	if res == nil {
		return nil, nil
	}
	return res.Songs, nil
}

// Garbage 把一首曲目标记为「不喜欢」（Action=garbage）。song 提供 hash 与
// songid 回退来源，mark 是 personal_fm.mark，playtimeMS 是当前播放位置毫秒
// （上游 reportAdvance 用 positionMs()/1000）。playtimeMS<=0 时不带 playtime。
//
// 反馈失败只返回错误供调用方提示，不影响后续换歌（上游也把反馈当旁路）。
func (s *PersonalFMService) Garbage(ctx context.Context, song domain.SearchSong, mark string, playtimeMS uint64) error {
	req := FMRequest{
		Action:  personal_fm.ActionGarbage,
		Hash:    song.Hash,
		SongID:  fmAudioID(song),
		CurMark: strings.TrimSpace(mark),
	}
	if sec := playtimeMS / 1000; playtimeMS > 0 && sec > 0 {
		req.Playtime = &sec
	}
	_, err := s.Fetch(ctx, req)
	return err
}

// fmAudioID 对齐上游 parameters() 的 songid 回退链：优先 audio_id（>0），
// 否则把 MixSongID（song.ID，十进制字符串）解析成数字；都无法得到时返回 nil，
// 由 api 层省略 songid 字段。
func fmAudioID(song domain.SearchSong) *uint64 {
	if song.AudioID != nil && *song.AudioID != 0 {
		v := *song.AudioID
		return &v
	}
	if n, err := strconv.ParseUint(strings.TrimSpace(song.ID), 10, 64); err == nil && n != 0 {
		return &n
	}
	return nil
}
