package user_video_collect

import (
	"encoding/json"
	"strings"

	"probe/apierr"
	"probe/domain"
	"probe/domain/jsonutil"
)

type wireEnvelope struct {
	Status    uint32          `json:"status"`
	ErrorCode int64           `json:"error_code"`
	Data      json.RawMessage `json:"data"`
}

type wireData struct {
	CTotal *uint64   `json:"ctotal"`
	Ver    *uint64   `json:"ver"`
	Info   []wireRow `json:"info"`
}

type wireRow struct {
	VideoID        *uint64        `json:"video_id"`
	VideoIDBefore  *uint64        `json:"video_id_before"`
	VideoName      string         `json:"video_name"`
	Remark         string         `json:"remark"`
	Intro          string         `json:"intro"`
	Provider       string         `json:"provider"`
	Timelength     *uint64        `json:"timelength"`
	Picsize        *uint64        `json:"picsize"`
	Hdpic          string         `json:"hdpic"`
	LdHash         string         `json:"ld_hash"`
	SdHash         string         `json:"sd_hash"`
	HdHash         string         `json:"hd_hash"`
	FhdHash        string         `json:"fhd_hash"`
	QhdHash        string         `json:"qhd_hash"`
	MkvSdHash      string         `json:"mkv_sd_hash"`
	MkvQhdHash     string         `json:"mkv_qhd_hash"`
	MvHash         string         `json:"mv_hash"`
	LdFilesize     *uint64        `json:"ld_filesize"`
	SdFilesize     *uint64        `json:"sd_filesize"`
	HdFilesize     *uint64        `json:"hd_filesize"`
	FhdFilesize    *uint64        `json:"fhd_filesize"`
	QhdFilesize    *uint64        `json:"qhd_filesize"`
	MkvSdFilesize  *uint64        `json:"mkv_sd_filesize"`
	MkvQhdFilesize *uint64        `json:"mkv_qhd_filesize"`
	IsPublish      *uint32        `json:"is_publish"`
	IsShort        *uint32        `json:"is_short"`
	UserID         *uint64        `json:"user_id"`
	UserPic        string         `json:"user_pic"`
	CollectTime    *uint64        `json:"collect_time"`
	RelateSong     wireRelateSong `json:"relate_song"`
}

type wireRelateSong struct {
	ID          string            `json:"id"`
	RelateSongs []wireRelatedSong `json:"relate_songs"`
}

type wireRelatedSong struct {
	AlbumAudioID  *uint64 `json:"album_audio_id"`
	AudioInfoHash string  `json:"audio_info_hash"`
	AuthorName    string  `json:"author_name"`
	SongName      string  `json:"song_name"`
	SongCover     string  `json:"song_cover"`
	IsOriginal    *uint32 `json:"is_original_song"`
	IsVip         *uint32 `json:"is_vip"`
	Privilege     *uint32 `json:"privilege"`
	LikeRate      *uint64 `json:"like_rate"`
	StartPosition *uint64 `json:"start_position"`
}

// Convert 对齐 user_video_collect.rs:convert：20017 → authentication；否则 success。
func Convert(raw []byte, page, pageSize uint32) (*VideoPage, error) {
	var env wireEnvelope
	if err := jsonutil.Decode(raw, &env); err != nil {
		return nil, apierr.Decode()
	}
	if env.Status != 1 && env.ErrorCode == 20017 {
		return nil, apierr.Authentication(20017)
	}
	if failure := apierr.Success(env.Status, env.ErrorCode); failure != nil {
		return nil, failure
	}
	root, err := jsonutil.Parse(env.Data)
	if err != nil {
		return nil, apierr.Decode()
	}
	obj, ok := root.(map[string]any)
	if !ok {
		return nil, apierr.Decode()
	}
	var d wireData
	if err := jsonutil.FromValue(obj, &d); err != nil {
		return nil, apierr.Decode()
	}
	items := make([]VideoSummary, 0, len(d.Info))
	for i := range d.Info {
		items = append(items, convertRow(&d.Info[i]))
	}
	pg := page
	ps := pageSize
	return &VideoPage{
		Page:     domain.Page[VideoSummary]{Page: &pg, PageSize: &ps, Total: d.CTotal, Items: items},
		Revision: d.Ver,
	}, nil
}

func convertRow(r *wireRow) VideoSummary {
	artist := ""
	if len(r.RelateSong.RelateSongs) > 0 {
		artist = r.RelateSong.RelateSongs[0].AuthorName
	}
	if r.Provider != "" {
		artist = r.Provider
	}
	cover := ""
	if r.Hdpic != "" {
		cover = strings.ReplaceAll(r.Hdpic, "{size}", "400")
	}
	variants := []VideoVariant{
		{"ld", nonEmpty(r.LdHash), r.LdFilesize},
		{"sd", nonEmpty(r.SdHash), r.SdFilesize},
		{"hd", nonEmpty(r.HdHash), r.HdFilesize},
		{"fhd", nonEmpty(r.FhdHash), r.FhdFilesize},
		{"qhd", nonEmpty(r.QhdHash), r.QhdFilesize},
		{"mkv_sd", nonEmpty(r.MkvSdHash), r.MkvSdFilesize},
		{"mkv_qhd", nonEmpty(r.MkvQhdHash), r.MkvQhdFilesize},
		{"mv", nonEmpty(r.MvHash), nil},
	}
	var related *VideoRelatedSong
	if len(r.RelateSong.RelateSongs) > 0 {
		f := r.RelateSong.RelateSongs[0]
		related = &VideoRelatedSong{
			AlbumAudioID: f.AlbumAudioID, AudioHash: nonEmpty(f.AudioInfoHash),
			Name: nonEmpty(f.SongName), Artist: nonEmpty(f.AuthorName),
			CoverURL: coverPtr(f.SongCover), OriginalCode: f.IsOriginal, VipCode: f.IsVip,
			Privilege: f.Privilege, LikeRate: f.LikeRate, StartPositionM: f.StartPosition,
		}
	}
	return VideoSummary{
		ID: orPtr(r.VideoID, r.VideoIDBefore), PreviousID: r.VideoIDBefore,
		Title: r.VideoName, Artist: artist, Provider: r.Provider, CoverURL: cover,
		PreviewSizeBytes: r.Picsize, DurationMS: r.Timelength, CollectedAtSec: r.CollectTime,
		Published: r.IsPublish, Short: r.IsShort, AuthorID: r.UserID,
		AuthorAvatarURL: coverPtr(r.UserPic), Remark: r.Remark, Intro: r.Intro,
		RelateSongID: nonEmpty(r.RelateSong.ID), RelatedSong: related, Variants: variants,
	}
}

func nonEmpty(s string) *string {
	if s == "" {
		return nil
	}
	return &s
}

func coverPtr(s string) *string {
	if s == "" {
		return nil
	}
	v := domain.CoverURL(s)
	return &v
}

// or 返回第一个非 nil 指针（video_id 为空时回退 video_id_before）。
func orPtr(a, b *uint64) *uint64 {
	if a != nil {
		return a
	}
	return b
}
