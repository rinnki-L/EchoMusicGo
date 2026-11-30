package services

// 歌单写操作编排：新建 / 改名 / 删除 / 加歌 / 删歌 / 排序。
//
// 上游契约见 api/playlist_{add,del,update} 与 api/playlist_tracks_{add,del,sort}；
// 本层只做四件事：
//  1. ready() 校验依赖；从 store 合成一次登录态身份快照（写操作都要账号态）。
//  2. 把面向界面的入参映射成各端点的 Query（逐字对齐上游字段，不自行增减）。
//  3. 透传 api 层错误或返回固定文案；绝不把 URL/签名 query/token 拼进 error。
//  4. Tracks() 提供一次「新鲜曲目读取」，带上写操作需要的 file_id 与 revision
//     （playlist_tracks_* 的 file ID 必须来自新鲜读取，见 playlist_tracks_del.rs:1）。
//
// 依赖方向：services → api/apierr/apiutil/store，不 import ui。
//
// 测试缝说明：playlist_del / playlist_update / playlist_tracks_sort 在 api 包内部
// 用未导出的包级加密缝（信封随机 seed），服务层单测拿不到固定 seed、无法构造
// 可解密的响应；因此这三个端点做成可注入的执行函数字段，生产默认直连 api.Execute，
// 单测可替换以验证入参映射与错误透传（装包/加解密由 api 包自己的 op_test 覆盖）。
// playlist_add / playlist_tracks_add / playlist_tracks_del 走明文请求，直接对
// 传输层 fake 断言真实 Execute 即可。

import (
	"context"
	"fmt"

	"probe/api/playlist_add"
	"probe/api/playlist_del"
	"probe/api/playlist_track_all_new"
	"probe/api/playlist_tracks_add"
	"probe/api/playlist_tracks_del"
	"probe/api/playlist_tracks_sort"
	"probe/api/playlist_update"
	"probe/apierr"
	"probe/apiutil"
	"probe/domain"
	"probe/store"
)

// 歌单曲目分页参数。playlist_track_all_new 的 PageSize 上限 300
// （playlist_track_all_new.rs:218-251），与 library 侧同口径。
const playlistWriteTrackPageSize = 300

// playlistWriteTrackMaxPages 防止服务端 total 异常时无限翻页。
const playlistWriteTrackMaxPages = 50

// PlaylistWriteClient 是写操作需要的最小传输能力：明文端点走 RequestEndpoint，
// 加密云端点（del/update/sort）走 RequestCloud。*apiutil.Client 同时满足两者。
type PlaylistWriteClient interface {
	RequestEndpoint(ctx context.Context, id apiutil.Identity, ep apiutil.Endpoint) ([]byte, error)
	RequestCloud(ctx context.Context, id apiutil.Identity, ep apiutil.Endpoint) ([]byte, error)
}

// AddTrack 是「加歌」的入参，逐项对齐 api/playlist_tracks_add.Track。
type AddTrack struct {
	Title   string
	Hash    string
	AlbumID uint64
	SongID  uint64
}

// PlaylistTrackEntry 是一条歌单曲目：歌曲摘要 + 写操作需要的 file_id。
// FileID 为 0 表示该曲目没有可用的 file_id（服务端未下发），界面据此禁用写操作。
type PlaylistTrackEntry struct {
	Song   domain.SongSummary
	FileID uint64
}

// PlaylistTrackSnapshot 是一次新鲜曲目读取的结果：曲目列表 + 歌单 revision。
// Revision 来自 playlist_track_all_new 的 list_ver，供排序（乐观锁）使用。
type PlaylistTrackSnapshot struct {
	Tracks   []PlaylistTrackEntry
	Revision uint64
}

// PlaylistWriteService 是歌单写操作的编排入口。零值不可用，必须用 NewPlaylistWrite。
type PlaylistWriteService struct {
	st     *store.Store
	client PlaylistWriteClient

	// 以下三个字段是加密端点的执行缝，见文件头说明。生产恒指向 api.Execute。
	deleteFn func(ctx context.Context, c playlist_del.Client, id apiutil.Identity, q playlist_del.Query) (*domain.LibraryPlaylistChange, error)
	updateFn func(ctx context.Context, c playlist_update.Client, id apiutil.Identity, q playlist_update.Query) (*domain.LibraryPlaylistChange, error)
	sortFn   func(ctx context.Context, c playlist_tracks_sort.Client, id apiutil.Identity, q playlist_tracks_sort.Query) (*domain.CloudTrackChange, error)
}

// NewPlaylistWrite 构造歌单写服务。st 用于合成登录身份，client 是端点传输。
func NewPlaylistWrite(st *store.Store, client PlaylistWriteClient) *PlaylistWriteService {
	return &PlaylistWriteService{
		st:       st,
		client:   client,
		deleteFn: playlist_del.Execute,
		updateFn: playlist_update.Execute,
		sortFn:   playlist_tracks_sort.Execute,
	}
}

func (s *PlaylistWriteService) ready() error {
	if s == nil || s.st == nil {
		return fmt.Errorf("services: 缺少存储")
	}
	if s.client == nil {
		return fmt.Errorf("services: 缺少传输客户端")
	}
	return nil
}

// Create 新建云歌单，返回 LibraryPlaylistChange（含新歌单 cloud_list_id）。
// 对齐 playlist_add.rs:63-97：标题校验/账号态由 api 层完成。
func (s *PlaylistWriteService) Create(ctx context.Context, title string, private bool) (*domain.LibraryPlaylistChange, error) {
	if err := s.ready(); err != nil {
		return nil, err
	}
	id, err := Identity(s.st)
	if err != nil {
		return nil, err
	}
	return playlist_add.Execute(ctx, s.client, id, playlist_add.Query{Title: title, Private: private})
}

// Rename 修改歌单标题（并保留原有描述/标签/排序/封面不变）。
// 对齐 playlist_update.rs 的 Query：TotalRevision 是乐观锁（取自歌单 list_ver），
// SortIndex 是歌单在用户列表中的排序值，Kind 是 owned/collected。
// Description/Tags 传空串、CoverReference 传 nil：不传 title 之外的可选字段时，
// 上游只改 name；这里只做「改标题」这一件事，不覆盖其它元数据。
func (s *PlaylistWriteService) Rename(ctx context.Context, cloudListID uint64, title string, revision uint64, sortIndex int64, kind playlist_update.Kind) (*domain.LibraryPlaylistChange, error) {
	if err := s.ready(); err != nil {
		return nil, err
	}
	id, err := Identity(s.st)
	if err != nil {
		return nil, err
	}
	return s.updateFn(ctx, s.client, id, playlist_update.Query{
		CloudListID:   cloudListID,
		Kind:          kind,
		TotalRevision: revision,
		SortIndex:     sortIndex,
		Title:         &title,
	})
}

// Delete 删除云歌单。对齐 playlist_del.rs：即使新建时 type=0，删除一律 type=1。
func (s *PlaylistWriteService) Delete(ctx context.Context, cloudListID uint64) (*domain.LibraryPlaylistChange, error) {
	if err := s.ready(); err != nil {
		return nil, err
	}
	id, err := Identity(s.st)
	if err != nil {
		return nil, err
	}
	return s.deleteFn(ctx, s.client, id, playlist_del.Query{CloudListID: cloudListID})
}

// AddTracks 往歌单加歌（1..=300 首，由 api 层校验）。
func (s *PlaylistWriteService) AddTracks(ctx context.Context, cloudListID uint64, tracks []AddTrack) (*domain.CloudTrackChange, error) {
	if err := s.ready(); err != nil {
		return nil, err
	}
	id, err := Identity(s.st)
	if err != nil {
		return nil, err
	}
	converted := make([]playlist_tracks_add.Track, 0, len(tracks))
	for _, t := range tracks {
		converted = append(converted, playlist_tracks_add.Track{
			Title: t.Title, Hash: t.Hash, AlbumID: t.AlbumID, SongID: t.SongID,
		})
	}
	return playlist_tracks_add.Execute(ctx, s.client, id, playlist_tracks_add.Query{
		CloudListID: cloudListID,
		Tracks:      converted,
	})
}

// RemoveTracks 从歌单移出曲目（file_id 必须来自 Tracks 的新鲜读取）。
func (s *PlaylistWriteService) RemoveTracks(ctx context.Context, cloudListID uint64, fileIDs []uint64) (*domain.CloudTrackChange, error) {
	if err := s.ready(); err != nil {
		return nil, err
	}
	id, err := Identity(s.st)
	if err != nil {
		return nil, err
	}
	return playlist_tracks_del.Execute(ctx, s.client, id, playlist_tracks_del.Query{
		CloudListID: cloudListID,
		FileIDs:     fileIDs,
	})
}

// SortTracks 按给定 fileID 顺序重排曲目：第 i 个 fileID 的 position 写 i（从 0 起）。
// revision 是歌单 list_ver 乐观锁，取自 Tracks 的返回。
func (s *PlaylistWriteService) SortTracks(ctx context.Context, cloudListID uint64, revision uint64, fileIDs []uint64) (*domain.CloudTrackChange, error) {
	if err := s.ready(); err != nil {
		return nil, err
	}
	id, err := Identity(s.st)
	if err != nil {
		return nil, err
	}
	positions := make([]playlist_tracks_sort.Position, 0, len(fileIDs))
	for i, fileID := range fileIDs {
		positions = append(positions, playlist_tracks_sort.Position{
			FileID:   fileID,
			Position: uint32(i),
		})
	}
	return s.sortFn(ctx, s.client, id, playlist_tracks_sort.Query{
		CloudListID: cloudListID,
		Revision:    revision,
		Positions:   positions,
	})
}

// Tracks 读取一个云歌单的全部曲目（分页到 total），保留 file_id 与 revision。
// 只读；不写 SQLite 缓存（缓存由 LibraryService 负责，此处只为写操作提供新鲜数据）。
func (s *PlaylistWriteService) Tracks(ctx context.Context, cloudListID uint64) (*PlaylistTrackSnapshot, error) {
	if err := s.ready(); err != nil {
		return nil, err
	}
	if cloudListID == 0 {
		return nil, apierr.New(apierr.KindInput, "云歌单或文件 ID 无效")
	}
	id, err := Identity(s.st)
	if err != nil {
		return nil, err
	}

	snapshot := &PlaylistTrackSnapshot{}
	var total *uint64
	for page := uint32(1); page <= playlistWriteTrackMaxPages; page++ {
		res, apiErr := playlist_track_all_new.Execute(ctx, s.client, id, playlist_track_all_new.Query{
			CloudListID: cloudListID,
			Page:        page,
			PageSize:    playlistWriteTrackPageSize,
		})
		if apiErr != nil {
			return nil, apiErr
		}
		if res == nil {
			break
		}
		total = res.Page.Total
		if snapshot.Revision == 0 && res.Revision != nil {
			snapshot.Revision = *res.Revision
		}
		for _, track := range res.Page.Items {
			entry := PlaylistTrackEntry{Song: track.Song}
			if track.FileID != nil {
				entry.FileID = *track.FileID
			}
			snapshot.Tracks = append(snapshot.Tracks, entry)
		}
		if len(res.Page.Items) == 0 {
			break
		}
		if total != nil && uint64(len(snapshot.Tracks)) >= *total {
			break
		}
	}
	return snapshot, nil
}
