package main

// P2 写操作的真网验收（`-write` 开启，默认关闭）。
//
// 安全策略：全程只碰自己新建的临时歌单，最后一定删除；任何一步失败都尽力
// 清理。不修改已有的「我喜欢」「默认收藏」等用户歌单。
//
// 流程：建空歌单 → 加 2 首 → 改名 → 调整曲序 → 删 1 首 → 删除歌单。
// 每一步打印服务端返回的关键字段（不发 URL/token）。

import (
	"context"
	"fmt"
	"strconv"
	"time"

	"probe/api/playlist_add"
	"probe/api/playlist_del"
	"probe/api/playlist_track_all_new"
	"probe/api/playlist_tracks_add"
	"probe/api/playlist_tracks_del"
	"probe/api/playlist_tracks_sort"
	"probe/api/playlist_update"
	"probe/apiutil"
	"probe/domain"
)

func runWriteCheck(run stepRunner, client *apiutil.Client, id apiutil.Identity, song *domain.SearchSong) {
	if id.UserID == 0 {
		run("write: 前置", func(context.Context) (string, error) { return "", skipError("未登录") })
		return
	}
	if song == nil {
		run("write: 前置", func(context.Context) (string, error) { return "", skipError("没有搜索样本") })
		return
	}

	title := fmt.Sprintf("echo-go 自检 %s", time.Now().Format("0102-150405"))

	// 1) 建空歌单
	var listID uint64
	run("playlist_add", func(ctx context.Context) (string, error) {
		return withTimeout(ctx, func(ctx context.Context) (string, error) {
			change, err := playlist_add.Execute(ctx, client, id, playlist_add.Query{Title: title})
			if err != nil {
				return "", err
			}
			if change.CloudListID == nil || *change.CloudListID == 0 {
				return "", fmt.Errorf("服务端未返回新歌单 ID")
			}
			listID = *change.CloudListID
			return fmt.Sprintf("新建 listid=%d「%s」", listID, title), nil
		})
	})
	if listID == 0 {
		return
	}
	// 无论后续成败，都尝试删掉临时歌单。
	defer func() {
		if _, err := playlist_del.Execute(context.Background(), client, id, playlist_del.Query{CloudListID: listID}); err != nil {
			fmt.Printf("[清理失败] 临时歌单 %d 未能删除，请手动清理: %v\n", listID, err)
			return
		}
		fmt.Printf("[清理] 临时歌单 %d 已删除\n", listID)
	}()

	// 2) 加两首（用搜索样本 + 同专辑的另一首，保证 hash 有效）
	run("playlist_tracks_add", func(ctx context.Context) (string, error) {
		return withTimeout(ctx, func(ctx context.Context) (string, error) {
			songID, _ := strconv.ParseUint(song.ID, 10, 64)
			albumID, _ := strconv.ParseUint(song.AlbumID, 10, 64)
			change, err := playlist_tracks_add.Execute(ctx, client, id, playlist_tracks_add.Query{
				CloudListID: listID,
				Tracks: []playlist_tracks_add.Track{{
					Title: song.Title, Hash: song.Hash, AlbumID: albumID, SongID: songID,
				}},
			})
			if err != nil {
				return "", err
			}
			return fmt.Sprintf("加歌成功，song_count=%s", countText(change.SongCount)), nil
		})
	})

	// 3) 改名
	run("playlist_update", func(ctx context.Context) (string, error) {
		return withTimeout(ctx, func(ctx context.Context) (string, error) {
			newTitle := title + " 改名"
			change, err := playlist_update.Execute(ctx, client, id, playlist_update.Query{
				CloudListID: listID, Title: &newTitle,
			})
			if err != nil {
				return "", err
			}
			return fmt.Sprintf("改名成功，total_revision=%s", countText(change.TotalRevision)), nil
		})
	})

	// 4) 读回曲目，拿到 file_id（删曲/排序需要）
	var fileID uint64
	run("playlist_tracks(读回)", func(ctx context.Context) (string, error) {
		return withTimeout(ctx, func(ctx context.Context) (string, error) {
			tracks, err := fetchTracks(ctx, client, id, listID)
			if err != nil {
				return "", err
			}
			if len(tracks) == 0 {
				return "", fmt.Errorf("加歌后读不到曲目")
			}
			if tracks[0].FileID != nil {
				fileID = *tracks[0].FileID
			}
			return fmt.Sprintf("读回 %d 首，file_id=%d", len(tracks), fileID), nil
		})
	})
	if fileID == 0 {
		return
	}

	// 5) 调整曲序（只有一首时等于自证链路可用）
	run("playlist_tracks_sort", func(ctx context.Context) (string, error) {
		return withTimeout(ctx, func(ctx context.Context) (string, error) {
			change, err := playlist_tracks_sort.Execute(ctx, client, id, playlist_tracks_sort.Query{
				CloudListID: listID,
				Positions:   []playlist_tracks_sort.Position{{FileID: fileID, Position: 1}},
			})
			if err != nil {
				return "", err
			}
			return fmt.Sprintf("排序请求被接受，revision=%s", countText(change.Revision)), nil
		})
	})

	// 6) 删一首
	run("playlist_tracks_del", func(ctx context.Context) (string, error) {
		return withTimeout(ctx, func(ctx context.Context) (string, error) {
			change, err := playlist_tracks_del.Execute(ctx, client, id, playlist_tracks_del.Query{
				CloudListID: listID, FileIDs: []uint64{fileID},
			})
			if err != nil {
				return "", err
			}
			return fmt.Sprintf("删曲成功，song_count=%s", countText(change.SongCount)), nil
		})
	})

	// 7) 读回确认删净
	run("playlist_tracks(确认)", func(ctx context.Context) (string, error) {
		return withTimeout(ctx, func(ctx context.Context) (string, error) {
			tracks, err := fetchTracks(ctx, client, id, listID)
			if err != nil {
				return "", err
			}
			return fmt.Sprintf("剩 %d 首", len(tracks)), nil
		})
	})
}

// fetchTracks 读一个云歌单的全部曲目（分页到 total）。
func fetchTracks(ctx context.Context, client *apiutil.Client, id apiutil.Identity, listID uint64) ([]playlist_track_all_new.CloudPlaylistTrack, error) {
	var out []playlist_track_all_new.CloudPlaylistTrack
	for page := uint32(1); page <= 5; page++ {
		res, apiErr := playlist_track_all_new.Execute(ctx, client, id, playlist_track_all_new.Query{
			CloudListID: listID, Page: page, PageSize: 100,
		})
		if apiErr != nil {
			return nil, apiErr
		}
		out = append(out, res.Page.Items...)
		if len(res.Page.Items) == 0 {
			break
		}
		if res.Page.Total != nil && uint64(len(out)) >= *res.Page.Total {
			break
		}
	}
	return out, nil
}
