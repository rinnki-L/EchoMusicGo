package services

// 歌曲资料编排：krm_audio（语言/词曲/BPM/发行）+ song_ranking（上榜记录）。
//
// 端点契约见 api/krm_audio、api/song_ranking（对齐上游 module/krm_audio.rs、
// module/song_ranking.rs）。两个端点都不要求登录，匿名可用。
//
// 身份口径：两者都以 album_audio_id（MixSongID）为键——krm_audio 的 entity_id
// 与 song_ranking 的 album_audio_id 是同一个身份（api/krm_audio/op.go:42-55、
// api/song_ranking/op.go:41-50）。调用方传搜索结果/队列里的 MixSongID 即可。
//
// 两个区块互相独立：krm_audio 失败不影响上榜记录，反之亦然；两者都失败才整体报错。

import (
	"context"
	"fmt"
	"strconv"
	"strings"

	"probe/api/krm_audio"
	"probe/api/song_ranking"
	"probe/apierr"
	"probe/store"
)

// SongFacts 是 krm_audio 映射出的展示事实；空串/空指针表示服务端没给。
type SongFacts struct {
	Title            string
	AlbumTitle       string
	CoverURL         string
	Artists          []string
	PublishedAt      string
	AlbumPublishedAt string
	Language         string
	Lyricist         string
	Composer         string
	BPM              *float64
	TempoDescription string
}

// SongRankingEntry 是一条上榜记录（某个平台榜单里的名次）。
type SongRankingEntry struct {
	PlatformName string
	Position     *uint64
	Times        *uint64
	LastTime     string
}

// SongRanking 是获奖/上榜汇总。Entries 为空也算成功（歌曲没上过榜）。
type SongRanking struct {
	PlatformNum   *uint64
	PlatformTotal *uint64
	Entries       []SongRankingEntry
}

// SongInfo 是「歌曲资料」页的数据。
type SongInfo struct {
	Facts    *SongFacts
	Ranking  *SongRanking
	Failures []string
}

// SongInfoService 是歌曲资料的编排入口。零值不可用，必须用 NewSongInfo。
type SongInfoService struct {
	st     *store.Store
	client EndpointCaller
}

// NewSongInfo 构造歌曲资料服务。st 用于合成身份，client 是端点传输。
func NewSongInfo(st *store.Store, client EndpointCaller) *SongInfoService {
	return &SongInfoService{st: st, client: client}
}

func (s *SongInfoService) ready() error {
	if s == nil || s.st == nil {
		return fmt.Errorf("services: 缺少存储")
	}
	if s.client == nil {
		return fmt.Errorf("services: 缺少传输客户端")
	}
	return nil
}

// Lookup 拉一首歌的资料 + 上榜记录。albumAudioID 是 MixSongID。
func (s *SongInfoService) Lookup(ctx context.Context, albumAudioID uint64) (*SongInfo, error) {
	if err := s.ready(); err != nil {
		return nil, err
	}
	if albumAudioID == 0 {
		return nil, apierr.New(apierr.KindInput, "歌曲标识无效")
	}
	id, err := Identity(s.st)
	if err != nil {
		return nil, err
	}

	out := &SongInfo{}
	var firstErr error
	fail := func(section string, err error) {
		if firstErr == nil {
			firstErr = err
		}
		out.Failures = append(out.Failures, section+"："+firstLine(err.Error()))
	}

	presentations, factsErr := krm_audio.Execute(ctx, s.client, id, krm_audio.Query{
		AlbumAudioIDs: []uint64{albumAudioID},
	})
	if factsErr != nil {
		fail("歌曲资料", factsErr)
	} else {
		out.Facts = songFactsOf(presentations, albumAudioID)
	}

	ranking, rankingErr := song_ranking.Execute(ctx, s.client, id, song_ranking.Query{
		AlbumAudioID: albumAudioID,
	})
	if rankingErr != nil {
		fail("上榜记录", rankingErr)
	} else {
		out.Ranking = songRankingOf(ranking)
	}

	if out.Facts == nil && out.Ranking == nil {
		return nil, firstErr
	}
	return out, nil
}

// songFactsOf 从批量结果里挑出与请求 ID 一致的那条；服务端只回一条时直接用。
func songFactsOf(presentations []krm_audio.SongPresentation, albumAudioID uint64) *SongFacts {
	if len(presentations) == 0 {
		return nil
	}
	want := strconv.FormatUint(albumAudioID, 10)
	pick := &presentations[0]
	for i := range presentations {
		if strings.TrimSpace(presentations[i].ID) == want {
			pick = &presentations[i]
			break
		}
	}
	artists := make([]string, 0, len(pick.Artists))
	for _, artist := range pick.Artists {
		if name := strings.TrimSpace(artist.Name); name != "" {
			artists = append(artists, name)
		}
	}
	facts := &SongFacts{
		Title:            pick.Title,
		AlbumTitle:       pick.AlbumTitle,
		CoverURL:         pick.CoverURL,
		Artists:          artists,
		PublishedAt:      derefString(pick.Information.PublishedAt),
		AlbumPublishedAt: derefString(pick.Information.AlbumPublishedAt),
		Language:         derefString(pick.Information.Language),
		Lyricist:         derefString(pick.Information.Lyricist),
		Composer:         derefString(pick.Information.Composer),
		BPM:              pick.Information.BPM,
		TempoDescription: derefString(pick.Information.TempoDescription),
	}
	return facts
}

// songRankingOf 映射上榜记录；nil 响应按「没上榜」处理。
func songRankingOf(ranking *song_ranking.Ranking) *SongRanking {
	if ranking == nil {
		return &SongRanking{}
	}
	out := &SongRanking{
		PlatformNum:   ranking.PlatformNum,
		PlatformTotal: ranking.PlatformTotal,
		Entries:       make([]SongRankingEntry, 0, len(ranking.Info)),
	}
	for _, item := range ranking.Info {
		out.Entries = append(out.Entries, SongRankingEntry{
			PlatformName: item.PlatformName,
			Position:     item.RankingNum,
			Times:        item.RankingTimes,
			LastTime:     item.LastTime,
		})
	}
	return out
}
