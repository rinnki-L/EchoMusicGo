// Package api 是协议层的单一入口：注册表（registry.go）+ 端点契约类型。
//
// 设计目标：上游 echo-api 的 134 个 operation 集中登记在一张表里，替代上游
// Request 枚举 + execute_request 大 match + api_routes 白名单的三处手工同步。
// 见 docs/architecture/01-architecture.md §4。
package api

import (
	"context"

	"probe/apiutil"
)

// Operation 是端点标识。常量集见 03-api-catalog.md 的 134 条清单。
// 值采用上游 serde operation 的 snake_case，便于与上游对照。
type Operation string

// Operation 常量。按 03-api-catalog.md / 07-l1-p0-contracts.md 分批补充。
const (
	OpSearch           Operation = "search"
	OpSongUrlAuthMerge Operation = "song_url_auth_merge"

	// L1-P0：登录 6 + 用户信息 3 + 歌词 1 + 歌单链路 6。
	OpLoginQrKey          Operation = "login_qr_key"
	OpLoginQrCheck        Operation = "login_qr_check"
	OpLoginToken          Operation = "login_token"
	OpLoginCellphone      Operation = "login_cellphone"
	OpCaptchaSent         Operation = "captcha_sent"
	OpLogin               Operation = "login"
	OpUserDetail          Operation = "user_detail"
	OpUserInfo            Operation = "user_info"
	OpUserVipDetail       Operation = "user_vip_detail"
	OpLyric               Operation = "lyric"
	OpUserPlaylist        Operation = "user_playlist"
	OpPlaylistDetail      Operation = "playlist_detail"
	OpPlaylistTrackAllNew Operation = "playlist_track_all_new"
	OpPlaylistTrackAll    Operation = "playlist_track_all"
	OpGetVerifyInfo       Operation = "get_verify_info"
	OpUserVerify          Operation = "user_verify"
	// 登录验证码（CAPTCHA）确认链路：verify_user_info 提交验证码，
	// sidedt 是它在 QML 侧的 operation（本地指纹 + 提交，lib.rs:255-258/615/741）。
	OpVerifyUserInfo Operation = "verify_user_info"
	OpSidedt         Operation = "sidedt"

	// L1-P1：45 个端点（operation 值对齐上游 lib.rs Request 枚举）。
	OpTopSong                Operation = "top_song"
	OpTopAlbum               Operation = "top_album"
	OpTopPlaylist            Operation = "top_playlist"
	OpTopIp                  Operation = "top_ip"
	OpEverydayRecommend      Operation = "everyday_recommend"
	OpEverydayStyleRecommend Operation = "everyday_style_recommend"
	OpPersonalFm             Operation = "personal_fm"
	OpHomeDiscover           Operation = "home_discover"
	OpRankTop                Operation = "rank_top"
	OpRankList               Operation = "rank_list"
	OpRankAudio              Operation = "rank_audio"
	OpDiscoveryCardRecommend Operation = "discovery_card_recommend"
	OpDiscoveryCardSingle    Operation = "discovery_card_single"
	OpDiscoveryCardTag       Operation = "discovery_card_tag"
	OpAiRecommendSong        Operation = "ai_recommend_song"
	OpAlbumDetail            Operation = "album_detail"
	OpAlbumSongs             Operation = "album_songs"
	OpAlbumDycover           Operation = "album_dycover"
	OpArtistDetail           Operation = "artist_detail"
	OpArtistSongs            Operation = "artist_songs" // 上游 operation=artist_songs，module=artist_audios_new.rs
	OpArtistAlbums           Operation = "artist_albums"
	OpArtistLists            Operation = "artist_lists"
	OpImagesAudio            Operation = "images_audio"
	OpKmrAudioMv             Operation = "kmr_audio_mv"
	OpCommentMusic           Operation = "comment_music"
	OpCommentAlbum           Operation = "comment_album"
	OpCommentPlaylist        Operation = "comment_playlist"
	OpCommentFloor           Operation = "comment_floor"
	OpCommentMusicClassify   Operation = "comment_music_classify"
	OpCommentMusicHotword    Operation = "comment_music_hotword"
	OpCommentCount           Operation = "comment_count"
	OpFavoriteCount          Operation = "favorite_count"
	OpSongBarrage            Operation = "song_barrage"
	OpSongBarrageSend        Operation = "song_barrage_send"
	OpVideoBarrage           Operation = "video_barrage"
	OpVideoBarrageSend       Operation = "video_barrage_send"
	OpSearchHot              Operation = "search_hot"
	OpSearchDefault          Operation = "search_default"
	OpSearchSuggest          Operation = "search_suggest"
	OpSearchLyric            Operation = "search_lyric"
	OpKrmAudio               Operation = "krm_audio"
	OpPrivilegeLite          Operation = "privilege_lite"
	OpSongClimax             Operation = "song_climax"
	OpSongRanking            Operation = "song_ranking"
	OpSongRankingFilter      Operation = "song_ranking_filter"

	// S0 先行：设备注册（原 P2，但他是所有真机请求的前置，提到 L0 之后）。
	OpRegisterDev Operation = "register_dev"

	// P2 写操作（S4 第二批，cloud 传输）：歌单增删改/曲目增删序/历史/偏好。
	OpPlaylistAdd          Operation = "playlist_add"
	OpPlaylistDel          Operation = "playlist_del"
	OpPlaylistUpdate       Operation = "playlist_update"
	OpPlaylistTracksAdd    Operation = "playlist_tracks_add"
	OpPlaylistTracksDel    Operation = "playlist_tracks_del"
	OpPlaylistTracksSort   Operation = "playlist_tracks_sort"
	OpUserHistory          Operation = "user_history"
	OpUserPreference       Operation = "user_preference"
	OpUserPreferenceUpdate Operation = "user_preference_update"

	// P2 云盘（user_cloud*）：列表/取址/删除/匹配/上传（BSS + add_files）。
	OpUserCloud       Operation = "user_cloud"
	OpUserCloudURL    Operation = "user_cloud_url"
	OpUserCloudDel    Operation = "user_cloud_del"
	OpUserCloudMatch  Operation = "user_cloud_match"
	OpUserCloudUpload Operation = "user_cloud_upload"

	// 方向 B（账号安全与资料管理）：登录设备列表/踢线 + 资料编辑/头像上传与更新。
	OpLoginDevice      Operation = "login_device"
	OpLoginDeviceKick  Operation = "login_device_kick"
	OpUserUpdate       Operation = "user_update"
	OpUserAvatarUpload Operation = "user_avatar_upload"
	OpUserUpdateAvatar Operation = "user_update_avatar"

	// B1（可分发版）：会员 / 资产 6 端点。
	// user_grade_progress 的 operation 与 user_grade_info 共用 module/user_grade_info.rs
	// （上游 lib.rs:351-358 的 ⚠ 历史遗留，见 03-api-catalog.md §6）。
	OpUserBatchUnionVipinfo Operation = "user_batch_union_vipinfo"
	OpUserPurchasedSongs    Operation = "user_purchased_songs"
	OpUserPurchasedAlbums   Operation = "user_purchased_albums"
	OpUserGradeInfo         Operation = "user_grade_info"
	OpUserGradeProgress     Operation = "user_grade_progress"
	OpYouthListenLevelRank  Operation = "youth_listen_level_rank"

	// B2（可分发版）：歌单补齐 3 端点。
	OpPlaylistTags   Operation = "playlist_tags"
	OpImportPlaylist Operation = "import_playlist"
	OpPlaylistSort   Operation = "playlist_sort"

	// B3（可分发版）：登录方式 6 端点（QQ / 微信）。
	OpLoginQq         Operation = "login_qq"
	OpLoginOpenplat   Operation = "login_openplat"
	OpLoginQqQrCreate Operation = "login_qq_qr_create"
	OpLoginQqQrCheck  Operation = "login_qq_qr_check"
	OpLoginWxCreate   Operation = "login_wx_create"
	OpLoginWxCheck    Operation = "login_wx_check"

	// B4（可分发版）：评论写 5 端点。
	OpCommentMusicSend    Operation = "comment_music_send"
	OpCommentAlbumSend    Operation = "comment_album_send"
	OpCommentPlaylistSend Operation = "comment_playlist_send"
	OpCommentFloorSend    Operation = "comment_floor_send"
	OpCommentMusicDel     Operation = "comment_music_del"

	// D（可分发版）：MV/视频 6 端点。
	OpVideoDetail      Operation = "video_detail"
	OpVideoPrivilege   Operation = "video_privilege"
	OpVideoUrl         Operation = "video_url"
	OpUserVideoCollect Operation = "user_video_collect"
	OpMvCollect        Operation = "mv_collect"
	OpMvCollectDel     Operation = "mv_collect_del"

	// 补齐：歌单封面上传 / 听歌上报（CSCC）。
	OpPlaylistPicUpload Operation = "playlist_pic_upload"
	OpUserListenReport  Operation = "user_listen_report"
)

// Client 是端点 Execute 依赖的最小传输接口。
// apiutil.Client 天然满足；测试注入假实现以断言请求装配。
type Client interface {
	RequestEndpoint(ctx context.Context, id apiutil.Identity, ep apiutil.Endpoint) ([]byte, error)
}

// ExtendedClient 是带 cloud / clear_defaults 传输变体的客户端；
// apiutil.Client 天然满足。普通端点只依赖 Client，需要特殊传输的端点
// 在 Handler 里断言本接口，断言失败返回固定 internal 文案。
type ExtendedClient interface {
	Client
	RequestCloud(ctx context.Context, id apiutil.Identity, ep apiutil.Endpoint) ([]byte, error)
	RequestComment(ctx context.Context, id apiutil.Identity, ep apiutil.Endpoint) ([]byte, error)
	RequestDiscovery(ctx context.Context, id apiutil.Identity, ep apiutil.Endpoint) ([]byte, error)
	RequestClearDefaults(ctx context.Context, id apiutil.Identity, ep apiutil.Endpoint) ([]byte, error)
}

// Handler 是端点的统一执行签名。Query 用 any，由注册项保证与端点的具体类型对应。
// 返回 any 是端点产出的稳定 DTO（由 endpoint 包定义，ui/services 消费）。
type Handler func(ctx context.Context, c Client, id apiutil.Identity, query any) (dto any, err error)

// Entry 是注册表的元数据，既用于执行分发，也用于机检与跟进上游更新。
type Entry struct {
	Op         Operation // 本包 Operation 常量
	SnakeName  string    // 上游 operation 值（snake_case），与 Op 值一致便于对照
	Upstream   string    // 上游源文件，如 "module/search.rs"
	NewQuery   func() any
	Handler    Handler
	OriginHint string // 文档用途，不参与传输
}
