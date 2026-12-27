package album_audios

import (
	"encoding/json"
	"net/url"
	"strings"

	"probe/api/album_detail"
	"probe/api/album_songs"
	"probe/apierr"
	"probe/domain"
	"probe/domain/jsonutil"
)

// AlbumAudios 对齐 album_audios.rs:15-59 的输出：album_songs 的曲目页 + 增强后的
// 专辑详情 detail（时长/标签/曲风/评分/动态封面）。
type AlbumAudios struct {
	Detail    *album_detail.AlbumDetail           `json:"detail"`
	Page      domain.Page[album_songs.AlbumTrack] `json:"page"`
	DiscCount *uint32                             `json:"disc_count"`
}

// Convert 是纯函数：原始响应 → AlbumAudios。对齐 album_audios.rs:15-83。
func Convert(raw []byte, page, pageSize uint32) (*AlbumAudios, error) {
	var w wire
	if err := jsonutil.Decode(raw, &w); err != nil {
		return nil, apierr.Decode()
	}
	if failure := apierr.Success(w.Status, w.ErrorCode); failure != nil {
		return nil, failure
	}
	var root wireRoot
	if len(w.Data) > 0 {
		if err := jsonutil.Decode(w.Data, &root); err != nil {
			return nil, apierr.Decode()
		}
	}

	detail, err := album_detail.FromAlbum(root.AlbumInfo)
	if err != nil {
		return nil, err
	}
	var extra wireAlbumExtra
	if len(root.AlbumInfo) > 0 {
		_ = jsonutil.Decode(root.AlbumInfo, &extra)
	}
	detail.VideoURLs = albumURLs(extra.Dycover)
	detail.DurationMS = extra.AlbumAudiosTimelength
	detail.TagType = tagType(extra.AlbumTags)
	detail.Tags = tagDescs(extra.AlbumTags)
	detail.Style = extra.StyleTag
	detail.Summary = extra.ShortIntroV2
	detail.RatingCount = extra.GradeCount
	detail.Rating = extra.Grade
	detail.ProviderExtension = root.AlbumInfo

	var sd wireSongData
	if len(root.SongData) > 0 {
		if err := jsonutil.Decode(root.SongData, &sd); err != nil {
			return nil, apierr.Decode()
		}
	}
	songData := root.SongData
	if len(songData) == 0 {
		songData = json.RawMessage("{}")
	}
	// 已知裁剪：album_songs.AlbumTrack 未建模 artists 的 avatar 与逐曲原始
	// provider_extension；这两项上游有下发但下游暂未使用，按需再补，不留空占位。
	tracks, err := album_songs.FromSongs(songData, sd.Extra.DiscCnt, page, pageSize)
	if err != nil {
		return nil, err
	}
	return &AlbumAudios{
		Detail:    detail,
		Page:      tracks.Page,
		DiscCount: tracks.DiscCount,
	}, nil
}

// tagType 对齐 album_audios.rs:46-49：第一条 desc 非空的 tag 的 type。
func tagType(tags []wireTag) *uint64 {
	for _, t := range tags {
		if strings.TrimSpace(t.Desc) != "" {
			return t.Type
		}
	}
	return nil
}

// tagDescs 对齐 album_audios.rs:50-55：所有 desc 非空的标签文案。
func tagDescs(tags []wireTag) []string {
	out := make([]string, 0, len(tags))
	for _, t := range tags {
		if strings.TrimSpace(t.Desc) != "" {
			out = append(out, t.Desc)
		}
	}
	return out
}

// albumURLs 对齐 album_dycover.rs:66-95 的 Video::urls：h264_url + 备份，逐条
// 校验 http/https、有 host、无凭证，去重；空/非法一律丢弃。
func albumURLs(raw json.RawMessage) []string {
	if len(raw) == 0 {
		return nil
	}
	var v wireDycover
	if err := jsonutil.Decode(raw, &v); err != nil {
		return nil
	}
	urls := make([]string, 0, 1+len(v.H264BackupURL))
	all := append([]string{v.H264URL}, v.H264BackupURL...)
	for _, u := range all {
		u = strings.TrimSpace(u)
		if u == "" {
			continue
		}
		parsed, err := url.Parse(u)
		if err != nil || (parsed.Scheme != "http" && parsed.Scheme != "https") || parsed.Host == "" || parsed.User != nil {
			continue
		}
		dup := false
		for _, existing := range urls {
			if existing == u {
				dup = true
				break
			}
		}
		if !dup {
			urls = append(urls, u)
		}
	}
	return urls
}
