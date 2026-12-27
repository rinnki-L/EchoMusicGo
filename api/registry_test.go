// 注册表机检放在外部测试包 api_test：由它空导入所有端点包以触发 init() 注册，
// 避免 api 包反过来 import 端点子包造成循环依赖。
// 后续每搬一个端点，在此加一条空导入即可纳入机检。
package api_test

import (
	"context"
	"strings"
	"testing"

	"probe/api"
	"probe/api/user_playlist"
	"probe/apiutil"

	// 空导入触发各端点的 init() 注册。
	_ "probe/api/captcha_sent"
	_ "probe/api/get_verify_info"
	_ "probe/api/login"
	_ "probe/api/login_cellphone"
	_ "probe/api/login_qr_check"
	_ "probe/api/login_qr_key"
	_ "probe/api/login_token"
	_ "probe/api/lyric"
	_ "probe/api/playback"
	_ "probe/api/playlist_detail"
	_ "probe/api/playlist_track_all"
	_ "probe/api/playlist_track_all_new"
	_ "probe/api/register_dev"

	// S4 第二批：P2 写操作与历史（2026-11-30）
	_ "probe/api/album_songs"
	_ "probe/api/artist_albums"
	_ "probe/api/artist_author"
	_ "probe/api/artist_info"
	_ "probe/api/artist_lists"
	_ "probe/api/artist_memory"
	_ "probe/api/artist_memory_listened"
	_ "probe/api/artist_song_hotword"
	_ "probe/api/artist_song_hotword_songs"
	_ "probe/api/artist_songs"
	_ "probe/api/home_discover"
	_ "probe/api/krm_audio"
	_ "probe/api/personal_fm"
	_ "probe/api/playlist_add"
	_ "probe/api/playlist_del"
	_ "probe/api/playlist_tracks_add"
	_ "probe/api/playlist_tracks_del"
	_ "probe/api/playlist_tracks_sort"
	_ "probe/api/playlist_update"
	_ "probe/api/rank_audio"
	_ "probe/api/search"
	_ "probe/api/sidedt"
	_ "probe/api/top_album"
	_ "probe/api/top_song"
	_ "probe/api/user_detail"
	_ "probe/api/user_history"
	_ "probe/api/user_info"
	_ "probe/api/user_playlist"
	_ "probe/api/user_preference"
	_ "probe/api/user_preference_update"
	_ "probe/api/user_vip_detail"
	_ "probe/api/verify_user_info"

	// P2 云盘（user_cloud*）
	_ "probe/api/user_cloud"
	_ "probe/api/user_cloud_del"
	_ "probe/api/user_cloud_match"
	_ "probe/api/user_cloud_upload"
	_ "probe/api/user_cloud_url"

	// 方向 B（账号安全与资料管理）
	_ "probe/api/login_device"
	_ "probe/api/login_device_kick"
	_ "probe/api/user_avatar_upload"
	_ "probe/api/user_update"
	_ "probe/api/user_update_avatar"

	// B1（可分发版）：会员 / 资产 6 端点
	_ "probe/api/user_batch_union_vipinfo"
	_ "probe/api/user_grade_info"
	_ "probe/api/user_grade_progress"
	_ "probe/api/user_purchased_albums"
	_ "probe/api/user_purchased_songs"
	_ "probe/api/youth_listen_level_rank"

	// B2（可分发版）：歌单补齐 3 端点
	_ "probe/api/import_playlist"
	_ "probe/api/playlist_sort"
	_ "probe/api/playlist_tags"

	// B3（可分发版）：登录方式 6 端点
	_ "probe/api/login_openplat"
	_ "probe/api/login_qq"
	_ "probe/api/login_qq_qr_check"
	_ "probe/api/login_qq_qr_create"
	_ "probe/api/login_wx_check"
	_ "probe/api/login_wx_create"

	// 补齐：歌单封面上传 / 听歌上报（CSCC）
	_ "probe/api/playlist_pic_upload"
	_ "probe/api/user_listen_report"

	// L1-P1（逐批登记）
	_ "probe/api/ai_free_scene"
	_ "probe/api/ai_free_scene_recommend"
	// 免费听分页歌曲流 + 概念推荐卡（W3）。
	_ "probe/api/ai_recommend_song"
	_ "probe/api/album_audios"
	_ "probe/api/album_detail"
	_ "probe/api/artist_detail"
	_ "probe/api/comment_count"
	_ "probe/api/comment_image_upload"
	_ "probe/api/comment_rank_newest"
	_ "probe/api/comment_rank_topliked"
	_ "probe/api/discovery_card_recommend"
	_ "probe/api/discovery_card_single"
	_ "probe/api/discovery_card_tag"
	_ "probe/api/everyday_history"
	_ "probe/api/everyday_more"
	_ "probe/api/everyday_recommend"
	_ "probe/api/everyday_style_recommend"
	_ "probe/api/favorite_count"
	_ "probe/api/longaudio_album_detail"
	_ "probe/api/play_page_related"
	_ "probe/api/rank_list"
	_ "probe/api/rank_top"
	_ "probe/api/search_default"
	_ "probe/api/search_hot"
	_ "probe/api/search_lyric"
	_ "probe/api/search_suggest"
	_ "probe/api/song_exponent"
	_ "probe/api/song_exponent_rank"
	_ "probe/api/song_exponent_trend"
	_ "probe/api/song_ranking"
	_ "probe/api/top_ip"
	_ "probe/api/top_playlist"
	_ "probe/api/youth_audio_cover"
	_ "probe/api/youth_audio_extend"
	_ "probe/api/youth_classify_songs"
	_ "probe/api/youth_classify_version"

	// 播放页皮肤资源：动态专辑封面 / KTV 背景视频。
	_ "probe/api/album_dycover"
	_ "probe/api/ktv_bg_video"

	// MV / 视频（2026-12-27 重新接入：详情/取址/权限/音频MV/收藏增删查）
	_ "probe/api/kmr_audio_mv"
	_ "probe/api/mv_collect"
	_ "probe/api/mv_collect_del"
	_ "probe/api/user_video_collect"
	_ "probe/api/video_detail"
	_ "probe/api/video_privilege"
	_ "probe/api/video_url"

	// t6b 传输线：概念听歌排行/云历史
	_ "probe/api/youth_listen_rank"
	_ "probe/api/youth_listen_rank_total"
	_ "probe/api/youth_playhistory_get"
	_ "probe/api/youth_playhistory_upload"

	// 音效广场与音效文件（2026-12-27：市场/音效师/耳机品牌与型号/耳机匹配）
	_ "probe/api/effects_artist"
	_ "probe/api/effects_brand"
	_ "probe/api/effects_brand_detail"
	_ "probe/api/effects_match"
	_ "probe/api/get_model"

	// 社交关系 12 端点（feat/t7-social）
	_ "probe/api/artist_follow"
	_ "probe/api/artist_unfollow"
	_ "probe/api/blacklist"
	_ "probe/api/blacklist_list"
	_ "probe/api/user_fans"
	_ "probe/api/user_follow"
	_ "probe/api/user_follow_add"
	_ "probe/api/user_follow_chat"
	_ "probe/api/user_follow_del"
	_ "probe/api/user_follow_message"
	_ "probe/api/user_friends"
	_ "probe/api/user_visitors"

	// 一起听（扩展 P3）：房间 / 队列同步 / 聊天
	_ "probe/api/listen_together_chat"
	_ "probe/api/listen_together_music"
	_ "probe/api/listen_together_room"

	// t7 听歌识曲：原始 PCM 指纹上传
	_ "probe/api/audio_match"

	// W5 弹幕：歌曲弹幕读/发 + MV 弹幕读/发
	_ "probe/api/song_barrage"
	_ "probe/api/song_barrage_send"
	_ "probe/api/video_barrage"
	_ "probe/api/video_barrage_send"

	// 歌曲长尾（2026-12-27 重新移植）：音质权限 / 歌手图片 / 高潮段 / 上榜详情
	_ "probe/api/images_audio"
	_ "probe/api/privilege_lite"
	_ "probe/api/song_climax"
	_ "probe/api/song_ranking_filter"
)

// TestRegistryInvariants 守住注册表的核心不变量：
// 1. 已注册端点的 Op/SnakeName/Upstream 字段完整且一致；
// 2. 每个端点的 Upstream 都指向 module/<op>.rs 形式的上游文件；
// 3. 无重复注册（Register 已保证，这里再断言 All 不含重复 Op）。
func TestRegistryInvariants(t *testing.T) {
	entries := api.All()
	seen := map[api.Operation]bool{}
	for _, e := range entries {
		if seen[e.Op] {
			t.Errorf("重复注册: %s", e.Op)
		}
		seen[e.Op] = true

		if string(e.Op) != e.SnakeName {
			t.Errorf("%s: Op 与 SnakeName 不一致 (%s)", e.Op, e.SnakeName)
		}
		if !strings.HasPrefix(e.Upstream, "module/") || !strings.HasSuffix(e.Upstream, ".rs") {
			t.Errorf("%s: Upstream 应形如 module/<op>.rs，实际 %q", e.Op, e.Upstream)
		}
		wantFile := "module/" + e.SnakeName + ".rs"
		// 上游少数 operation 名与 module 文件名不一致（历史遗留，见 03-api-catalog.md）。
		upstreamOverrides := map[string]string{
			"artist_songs":        "module/artist_audios_new.rs", // Request::ArtistSongs → module/artist_audios_new.rs
			"user_grade_progress": "module/user_grade_info.rs",   // Request::UserGradeProgress → 同一 module（03 清单 ⚠）
		}
		if override, ok := upstreamOverrides[e.SnakeName]; ok {
			wantFile = override
		}
		if e.Upstream != wantFile {
			t.Errorf("%s: Upstream=%q，期望 %q（若属历史遗留请更新本测试白名单）", e.Op, e.Upstream, wantFile)
		}
		if e.NewQuery == nil || e.Handler == nil {
			t.Errorf("%s: NewQuery/Handler 不能为 nil", e.Op)
		}
	}

	if len(entries) == 0 {
		t.Fatal("注册表为空——端点 init() 未触发")
	}
}

// TestLookupKnownOperations 验证已实现的端点都能被查到。
// 后续每搬一个端点，在此加一条断言即可获得"注册生效"的机检。
func TestLookupKnownOperations(t *testing.T) {
	for _, op := range []api.Operation{
		api.OpSearch, api.OpSongUrlAuthMerge,
		api.OpLoginQrKey, api.OpLoginQrCheck, api.OpLoginToken,
		api.OpLogin, api.OpLoginCellphone, api.OpCaptchaSent, api.OpGetVerifyInfo,
		api.OpUserDetail, api.OpUserInfo, api.OpUserVipDetail, api.OpLyric,
		api.OpUserPlaylist, api.OpPlaylistDetail, api.OpPlaylistTrackAllNew,
		api.OpPlaylistTrackAll,
		api.OpVerifyUserInfo, api.OpSidedt,
		api.OpSearchHot, api.OpSearchSuggest, api.OpSearchLyric,
		api.OpSongRanking,
		api.OpCommentCount, api.OpFavoriteCount,
		api.OpSearchDefault, api.OpAlbumDetail, api.OpArtistDetail,
		api.OpAlbumAudios, api.OpLongaudioAlbumDetail,
		api.OpAIFreeScene, api.OpAIFreeSceneRecommend,
		api.OpAIRecommendSong,
		api.OpDiscoveryCardSingle, api.OpDiscoveryCardRecommend, api.OpDiscoveryCardTag,
		api.OpSongExponent, api.OpSongExponentRank, api.OpSongExponentTrend, api.OpPlayPageRelated,
		api.OpArtistInfo, api.OpArtistAuthor, api.OpArtistMemory, api.OpArtistMemoryListened,
		api.OpArtistSongHotword, api.OpArtistSongHotwordSongs,
		api.OpYouthClassifyVersion, api.OpYouthClassifySongs, api.OpYouthAudioExtend, api.OpYouthAudioCover,
		api.OpYouthListenRank, api.OpYouthListenRankTotal, api.OpYouthPlayhistoryGet, api.OpYouthPlayhistoryUpload,
		api.OpListenTogetherRoom, api.OpListenTogetherMusic, api.OpListenTogetherChat,
		api.OpCommentRankTopliked, api.OpCommentRankNewest, api.OpCommentImageUpload,
		api.OpRankTop, api.OpRankList, api.OpTopIp, api.OpTopPlaylist,
		api.OpEverydayRecommend, api.OpEverydayStyleRecommend,
		api.OpEverydayHistory, api.OpEverydayMore,
		api.OpRegisterDev,
		api.OpAlbumSongs, api.OpArtistSongs, api.OpArtistAlbums, api.OpRankAudio,
		api.OpHomeDiscover, api.OpTopSong, api.OpTopAlbum, api.OpPersonalFm,
		api.OpKrmAudio, api.OpArtistLists,
		api.OpPlaylistAdd, api.OpPlaylistDel, api.OpPlaylistUpdate,
		api.OpPlaylistTracksAdd, api.OpPlaylistTracksDel, api.OpPlaylistTracksSort,
		api.OpUserHistory,
		api.OpUserPreference, api.OpUserPreferenceUpdate,
		api.OpUserCloud, api.OpUserCloudURL, api.OpUserCloudDel, api.OpUserCloudMatch, api.OpUserCloudUpload,
		api.OpLoginDevice, api.OpLoginDeviceKick, api.OpUserUpdate,
		api.OpUserAvatarUpload, api.OpUserUpdateAvatar,
		api.OpUserBatchUnionVipinfo, api.OpUserPurchasedSongs, api.OpUserPurchasedAlbums,
		api.OpUserGradeInfo, api.OpUserGradeProgress, api.OpYouthListenLevelRank,
		api.OpPlaylistTags, api.OpImportPlaylist, api.OpPlaylistSort,
		api.OpLoginQq, api.OpLoginOpenplat, api.OpLoginQqQrCreate, api.OpLoginQqQrCheck,
		api.OpLoginWxCreate, api.OpLoginWxCheck,
		api.OpPlaylistPicUpload, api.OpUserListenReport,
		api.OpAlbumDycover, api.OpKtvBgVideo,
		api.OpVideoDetail, api.OpVideoURL, api.OpVideoPrivilege, api.OpKmrAudioMv,
		api.OpMvCollect, api.OpMvCollectDel, api.OpUserVideoCollect,
		api.OpEffectsArtist, api.OpEffectsBrand, api.OpEffectsBrandDetail,
		api.OpEffectsMatch, api.OpGetModel,
		api.OpArtistFollow, api.OpArtistUnfollow, api.OpUserFollow,
		api.OpUserFollowAdd, api.OpUserFollowDel, api.OpUserFollowMessage,
		api.OpUserFollowChat, api.OpUserFans, api.OpUserFriends,
		api.OpUserVisitors, api.OpBlacklist, api.OpBlacklistList,
		api.OpAudioMatch,
		api.OpPrivilegeLite, api.OpImagesAudio, api.OpSongClimax, api.OpSongRankingFilter,
		api.OpSongBarrage, api.OpSongBarrageSend, api.OpVideoBarrage, api.OpVideoBarrageSend,
	} {
		if _, ok := api.Lookup(op); !ok {
			t.Errorf("已实现端点 %s 未在注册表登记", op)
		}
	}
}

// handlerMock 只实现 api.Client 的最小方法，用于验证 Handler 的返回值语义。
type handlerMock struct{ raw []byte }

func (m handlerMock) RequestEndpoint(context.Context, apiutil.Identity, apiutil.Endpoint) ([]byte, error) {
	return m.raw, nil
}

// TestHandlerReturnsNilErrorOnSuccess 守住 typed-nil 陷阱：
// Execute 返回 (*DTO, *apierr.ApiError) 时，Handler 若直接 `return Execute(...)`，
// 成功时会把 typed-nil 的 *ApiError 变成非 nil error。这里用 user_playlist 作金丝雀，
// 其余同类端点的修复见 LESSON §二。
func TestHandlerReturnsNilErrorOnSuccess(t *testing.T) {
	entry, ok := api.Lookup(api.OpUserPlaylist)
	if !ok {
		t.Fatal("user_playlist 未注册")
	}
	query, ok := entry.NewQuery().(*user_playlist.Query)
	if !ok {
		t.Fatalf("NewQuery 返回 %T", entry.NewQuery())
	}
	query.Page, query.PageSize = 1, 1
	raw := []byte(`{"status":1,"error_code":0,"data":{"info":[],"list_count":0}}`)
	id := apiutil.Identity{UserID: 1, Token: "t", MID: "m", DFID: "d"}

	dto, err := entry.Handler(context.Background(), handlerMock{raw: raw}, id, query)
	if err != nil {
		t.Fatalf("成功响应被 Handler 报成错误（typed-nil?）: %v", err)
	}
	if dto == nil {
		t.Fatal("成功响应返回了 nil DTO")
	}
}
