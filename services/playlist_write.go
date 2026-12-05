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
	"encoding/base64"
	"fmt"
	"os"
	"strconv"
	"strings"
	"time"

	"probe/api/import_playlist"
	"probe/api/playlist_add"
	"probe/api/playlist_del"
	"probe/api/playlist_pic_upload"
	"probe/api/playlist_sort"
	"probe/api/playlist_tags"
	"probe/api/playlist_track_all_new"
	"probe/api/playlist_tracks_add"
	"probe/api/playlist_tracks_del"
	"probe/api/playlist_tracks_sort"
	"probe/api/playlist_update"
	"probe/api/user_playlist"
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
// 加密云端点（del/update/sort/sortLibrary）走 RequestCloud，导入端点（clear_defaults）
// 走 RequestClearDefaults。*apiutil.Client 同时满足三者。
type PlaylistWriteClient interface {
	RequestEndpoint(ctx context.Context, id apiutil.Identity, ep apiutil.Endpoint) ([]byte, error)
	RequestCloud(ctx context.Context, id apiutil.Identity, ep apiutil.Endpoint) ([]byte, error)
	RequestClearDefaults(ctx context.Context, id apiutil.Identity, ep apiutil.Endpoint) ([]byte, error)
	UploadPlaylistPNG(ctx context.Context, png []byte, params map[string]string) ([]byte, error)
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
// CollectedAt 是服务端下发的收藏时间（Unix 秒，0 表示未给），供「按收藏时间」排序。
type PlaylistTrackEntry struct {
	Song        domain.SongSummary
	FileID      uint64
	CollectedAt uint64
}

// PlaylistTrackSnapshot 是一次新鲜曲目读取的结果：曲目列表 + 歌单 revision。
// Revision 来自 playlist_track_all_new 的 list_ver，供排序（乐观锁）使用。
type PlaylistTrackSnapshot struct {
	Tracks   []PlaylistTrackEntry
	Revision uint64
}

// trackWriteChunk 是 playlist_tracks_add / playlist_tracks_del 的单次上限
// （api/playlist_tracks_add/op.go:88、playlist_tracks_del/op.go:69）。
const trackWriteChunk = 300

// PlaylistWriteService 是歌单写操作的编排入口。零值不可用，必须用 NewPlaylistWrite。
type PlaylistWriteService struct {
	st     *store.Store
	client PlaylistWriteClient

	// 以下三个字段是加密端点的执行缝，见文件头说明。生产恒指向 api.Execute。
	deleteFn func(ctx context.Context, c playlist_del.Client, id apiutil.Identity, q playlist_del.Query) (*domain.LibraryPlaylistChange, error)
	updateFn func(ctx context.Context, c playlist_update.Client, id apiutil.Identity, q playlist_update.Query) (*domain.LibraryPlaylistChange, error)
	sortFn   func(ctx context.Context, c playlist_tracks_sort.Client, id apiutil.Identity, q playlist_tracks_sort.Query) (*domain.CloudTrackChange, error)
	// sortLibraryFn 是 playlist_sort（歌单库顺序）的执行缝，测试可替换以验证入参映射；
	// 生产恒指向 playlist_sort.Execute。
	sortLibraryFn func(ctx context.Context, c playlist_sort.Client, id apiutil.Identity, q playlist_sort.Query) (*playlist_sort.LibraryOrderChange, error)
}

// NewPlaylistWrite 构造歌单写服务。st 用于合成登录身份，client 是端点传输。
func NewPlaylistWrite(st *store.Store, client PlaylistWriteClient) *PlaylistWriteService {
	return &PlaylistWriteService{
		st:            st,
		client:        client,
		deleteFn:      playlist_del.Execute,
		updateFn:      playlist_update.Execute,
		sortFn:        playlist_tracks_sort.Execute,
		sortLibraryFn: playlist_sort.Execute,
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

// SetCover 只更新歌单封面（playlist_update 的 pic 字段）。reference 来自
// UploadCover / UploadCoverFromFile 返回的 Reference；标题/描述/标签不动。
func (s *PlaylistWriteService) SetCover(ctx context.Context, cloudListID uint64, revision uint64, sortIndex int64, kind playlist_update.Kind, reference string) (*domain.LibraryPlaylistChange, error) {
	if err := s.ready(); err != nil {
		return nil, err
	}
	id, err := Identity(s.st)
	if err != nil {
		return nil, err
	}
	ref := reference
	return s.updateFn(ctx, s.client, id, playlist_update.Query{
		CloudListID:    cloudListID,
		Kind:           kind,
		TotalRevision:  revision,
		SortIndex:      sortIndex,
		CoverReference: &ref,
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

// AddSongs 把一批歌曲加入指定歌单：按标题 / hash / 专辑 ID / 歌曲 ID 映射成
// AddTrack，超过单次上限 300 时按服务端上限分批提交。
func (s *PlaylistWriteService) AddSongs(ctx context.Context, cloudListID uint64, songs []domain.SearchSong) error {
	if len(songs) == 0 {
		return fmt.Errorf("services: 没有要加入歌单的歌曲")
	}
	tracks := make([]AddTrack, 0, len(songs))
	for _, song := range songs {
		if strings.TrimSpace(song.Hash) == "" {
			return fmt.Errorf("services: 曲目缺少 hash，无法加入歌单")
		}
		albumID, _ := strconv.ParseUint(strings.TrimSpace(song.AlbumID), 10, 64)
		var songID uint64
		if v, ok := songIDOf(song); ok {
			songID = v
		}
		tracks = append(tracks, AddTrack{
			Title: song.Title, Hash: song.Hash, AlbumID: albumID, SongID: songID,
		})
	}
	for start := 0; start < len(tracks); start += trackWriteChunk {
		end := min(start+trackWriteChunk, len(tracks))
		if _, err := s.AddTracks(ctx, cloudListID, tracks[start:end]); err != nil {
			return err
		}
	}
	return nil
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
			if track.CollectedAtSeconds != nil {
				entry.CollectedAt = *track.CollectedAtSeconds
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

// ---------------- B2：歌单分类标签 / 导入 / 歌单库排序 ----------------

// LibrarySortTarget 是歌单库排序的一格：歌单 ID + 归属（自建/收藏）+ 目标位置。
// 逐项对齐 api/playlist_sort.Position。
type LibrarySortTarget struct {
	CloudListID uint64
	Kind        playlist_sort.Kind
	Position    uint32
}

// Tags 拉歌单分类标签（playlist_tags）。只读；不要求账号态（匿名也可取分类）。
func (s *PlaylistWriteService) Tags(ctx context.Context) ([]playlist_tags.Category, error) {
	if err := s.ready(); err != nil {
		return nil, err
	}
	id, err := Identity(s.st)
	if err != nil {
		return nil, err
	}
	return playlist_tags.Execute(ctx, s.client, id, playlist_tags.Query{})
}

// ImportLink 用歌单分享链接发起导入任务。逐项对齐 import_playlist.rs:273-282。
func (s *PlaylistWriteService) ImportLink(ctx context.Context, url string) (*import_playlist.ImportTask, error) {
	if err := s.ready(); err != nil {
		return nil, err
	}
	id, err := Identity(s.st)
	if err != nil {
		return nil, err
	}
	got, apiErr := import_playlist.Execute(ctx, s.client, id, import_playlist.Query{Action: import_playlist.ActionLink, URL: url})
	if apiErr != nil {
		return nil, apiErr
	}
	task, ok := got.(*import_playlist.ImportTask)
	if !ok {
		return nil, apierr.New(apierr.KindInternal, "导入歌单响应类型异常")
	}
	return task, nil
}

// ImportScreenshot 用截图任务号 + 目标歌单发起导入任务（导入流程的截图阶段）。
func (s *PlaylistWriteService) ImportScreenshot(ctx context.Context, taskSN string, cloudListID uint64, title string) (*import_playlist.ImportTask, error) {
	if err := s.ready(); err != nil {
		return nil, err
	}
	id, err := Identity(s.st)
	if err != nil {
		return nil, err
	}
	got, apiErr := import_playlist.Execute(ctx, s.client, id, import_playlist.Query{
		Action: import_playlist.ActionScreenshot, TaskSN: taskSN, CloudListID: cloudListID, Title: title,
	})
	if apiErr != nil {
		return nil, apiErr
	}
	task, ok := got.(*import_playlist.ImportTask)
	if !ok {
		return nil, apierr.New(apierr.KindInternal, "导入歌单响应类型异常")
	}
	return task, nil
}

// ImportSubmitImage 上传截图（base64，JSON body）。返回固定确认（uploaded=true）。
func (s *PlaylistWriteService) ImportSubmitImage(ctx context.Context, taskSN, imageBase64 string) (*import_playlist.ImportUpload, error) {
	if err := s.ready(); err != nil {
		return nil, err
	}
	id, err := Identity(s.st)
	if err != nil {
		return nil, err
	}
	got, apiErr := import_playlist.Execute(ctx, s.client, id, import_playlist.Query{
		Action: import_playlist.ActionSubmitImage, TaskSN: taskSN, ImageBase64: imageBase64,
	})
	if apiErr != nil {
		return nil, apiErr
	}
	upload, ok := got.(*import_playlist.ImportUpload)
	if !ok {
		return nil, apierr.New(apierr.KindInternal, "导入歌单响应类型异常")
	}
	return upload, nil
}

// ImportStatus 查询一批导入任务的状态（1..=100 个，由 api 层校验）。
func (s *PlaylistWriteService) ImportStatus(ctx context.Context, taskIDs []uint64) ([]import_playlist.ImportTask, error) {
	if err := s.ready(); err != nil {
		return nil, err
	}
	id, err := Identity(s.st)
	if err != nil {
		return nil, err
	}
	got, apiErr := import_playlist.Execute(ctx, s.client, id, import_playlist.Query{Action: import_playlist.ActionStatus, TaskIDs: taskIDs})
	if apiErr != nil {
		return nil, apiErr
	}
	tasks, ok := got.([]import_playlist.ImportTask)
	if !ok {
		return nil, apierr.New(apierr.KindInternal, "导入歌单响应类型异常")
	}
	return tasks, nil
}

// ImportResult 读取导入明细（按歌单 + 分页）。
func (s *PlaylistWriteService) ImportResult(ctx context.Context, cloudListID uint64, page, pageSize uint32) (*import_playlist.ImportResult, error) {
	if err := s.ready(); err != nil {
		return nil, err
	}
	id, err := Identity(s.st)
	if err != nil {
		return nil, err
	}
	got, apiErr := import_playlist.Execute(ctx, s.client, id, import_playlist.Query{
		Action: import_playlist.ActionResult, CloudListID: cloudListID, Page: page, PageSize: pageSize,
	})
	if apiErr != nil {
		return nil, apiErr
	}
	result, ok := got.(*import_playlist.ImportResult)
	if !ok {
		return nil, apierr.New(apierr.KindInternal, "导入歌单响应类型异常")
	}
	return result, nil
}

// ImportCount 读取导入任务计数。
func (s *PlaylistWriteService) ImportCount(ctx context.Context) (*import_playlist.ImportCount, error) {
	if err := s.ready(); err != nil {
		return nil, err
	}
	id, err := Identity(s.st)
	if err != nil {
		return nil, err
	}
	got, apiErr := import_playlist.Execute(ctx, s.client, id, import_playlist.Query{Action: import_playlist.ActionCount})
	if apiErr != nil {
		return nil, apiErr
	}
	count, ok := got.(*import_playlist.ImportCount)
	if !ok {
		return nil, apierr.New(apierr.KindInternal, "导入歌单响应类型异常")
	}
	return count, nil
}

// SortLibrary 重排歌单库（playlist_sort）：先「新鲜读取」user_playlist 的 total_ver
// 作为乐观锁，再提交新顺序。对齐 playlist_write 的「新鲜读取」纪律（见文件头）。
// targets 的 position 由界面按当前展示顺序给出（自建/收藏各自独立编号）。
func (s *PlaylistWriteService) SortLibrary(ctx context.Context, targets []LibrarySortTarget) (*playlist_sort.LibraryOrderChange, error) {
	if err := s.ready(); err != nil {
		return nil, err
	}
	if len(targets) == 0 {
		return nil, apierr.New(apierr.KindInput, "歌单排序数量无效")
	}
	id, err := Identity(s.st)
	if err != nil {
		return nil, err
	}
	revision, apiErr := s.libraryRevision(ctx, id)
	if apiErr != nil {
		return nil, apiErr
	}
	positions := make([]playlist_sort.Position, 0, len(targets))
	for _, t := range targets {
		positions = append(positions, playlist_sort.Position{
			CloudListID: t.CloudListID, Kind: t.Kind, Position: t.Position,
		})
	}
	return s.sortLibraryFn(ctx, s.client, id, playlist_sort.Query{TotalRevision: revision, Positions: positions})
}

// libraryRevision 读一次新鲜的歌单库 total_ver（user_playlist 顶层字段）。
// 缺失时返回 0（服务端不强校验该值，见 AGENTS「total_ver 语义」实测）。
func (s *PlaylistWriteService) libraryRevision(ctx context.Context, id apiutil.Identity) (uint64, *apierr.ApiError) {
	res, apiErr := user_playlist.Execute(ctx, s.client, id, user_playlist.Query{Page: 1, PageSize: 1})
	if apiErr != nil {
		return 0, apiErr
	}
	if res == nil || res.TotalRevision == nil {
		return 0, nil
	}
	return *res.TotalRevision, nil
}

// UploadCover 上传歌单封面 PNG，返回文件名与 custom/ 引用（playlist_pic_upload）。
func (s *PlaylistWriteService) UploadCover(ctx context.Context, png []byte, localDate string) (*playlist_pic_upload.UploadedCover, error) {
	if err := s.ready(); err != nil {
		return nil, err
	}
	return playlist_pic_upload.Execute(ctx, s.client, playlist_pic_upload.Query{
		PngBase64: base64.StdEncoding.EncodeToString(png), LocalDate: localDate,
	})
}

// UploadCoverFromFile 读取本地 PNG 并按本地日历日（yyyyMMdd）上传封面。
func (s *PlaylistWriteService) UploadCoverFromFile(ctx context.Context, path string) (*playlist_pic_upload.UploadedCover, error) {
	if err := s.ready(); err != nil {
		return nil, err
	}
	png, err := os.ReadFile(path)
	if err != nil {
		return nil, apierr.New(apierr.KindInput, "读取封面图片失败")
	}
	return s.UploadCover(ctx, png, time.Now().Format("20060102"))
}
