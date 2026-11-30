package main

// S4 新端点的真网读取验证（默认不跑，-full 开启）。
//
// 只做只读端点：写操作（playlist_* / *_barrage_send / user_preference_update）
// 会改线上数据，不放进自动冒烟。跳过项用 skipError 标注缺少的前置样本。

import (
	"context"
	"fmt"
	"strconv"

	"probe/api/ai_recommend_song"
	"probe/api/album_dycover"
	"probe/api/album_songs"
	"probe/api/artist_albums"
	"probe/api/artist_lists"
	"probe/api/artist_songs"
	"probe/api/home_discover"
	"probe/api/images_audio"
	"probe/api/kmr_audio_mv"
	"probe/api/krm_audio"
	"probe/api/personal_fm"
	"probe/api/privilege_lite"
	"probe/api/rank_audio"
	"probe/api/rankcatalog"
	"probe/api/song_barrage"
	"probe/api/top_album"
	"probe/api/top_song"
	"probe/api/user_cloud"
	"probe/api/user_cloud_url"
	"probe/api/user_history"
	"probe/api/user_preference"
	"probe/apiutil"
	"probe/domain"
)

// s4Samples 是搜索/榜单阶段拿到的样本，供后续端点复用。
type s4Samples struct {
	song   *domain.SearchSong
	ranks  []rankcatalog.Rank
	logged bool
}

// stepRunner 是 main.go 里的结果打印器（通过/失败/跳过 + 计时）。
type stepRunner func(name string, fn func(context.Context) (string, error))

func runS4(run stepRunner, client *apiutil.Client, id apiutil.Identity, s s4Samples) {
	run("top_song", func(ctx context.Context) (string, error) {
		return withTimeout(ctx, func(ctx context.Context) (string, error) {
			res, err := top_song.Execute(ctx, client, id)
			if err != nil {
				return "", err
			}
			return fmt.Sprintf("%d 首", len(res.Songs)), nil
		})
	})

	run("top_album", func(ctx context.Context) (string, error) {
		return withTimeout(ctx, func(ctx context.Context) (string, error) {
			res, err := top_album.Execute(ctx, client, id)
			if err != nil {
				return "", err
			}
			return fmt.Sprintf("%d 个地区", len(res.Regions)), nil
		})
	})

	run("home_discover", func(ctx context.Context) (string, error) {
		return withTimeout(ctx, func(ctx context.Context) (string, error) {
			res, err := home_discover.Execute(ctx, client, id, home_discover.Query{PageSize: 4})
			if err != nil {
				return "", err
			}
			return fmt.Sprintf("%d 个推荐项 / %d 未映射", len(res.Items), len(res.UnmappedItems)), nil
		})
	})

	run("rank_audio", func(ctx context.Context) (string, error) {
		rankID, ok := firstRankID(s.ranks)
		if !ok {
			return "", skipError("没有榜单样本")
		}
		return withTimeout(ctx, func(ctx context.Context) (string, error) {
			res, err := rank_audio.Execute(ctx, client, id, rank_audio.Query{RankID: rankID})
			if err != nil {
				return "", err
			}
			return fmt.Sprintf("rank %d：%d 首（total %s）", rankID, len(res.Songs), countText(res.Total)), nil
		})
	})

	run("album_songs", func(ctx context.Context) (string, error) {
		albumID, ok := songAlbumID(s.song)
		if !ok {
			return "", skipError("搜索样本缺专辑 ID")
		}
		return withTimeout(ctx, func(ctx context.Context) (string, error) {
			res, err := album_songs.Execute(ctx, client, id, album_songs.Query{ID: albumID, Page: 1, PageSize: 10})
			if err != nil {
				return "", err
			}
			return fmt.Sprintf("%d 首（disc %s）", len(res.Page.Items), countText32(res.DiscCount)), nil
		})
	})

	run("artist_songs", func(ctx context.Context) (string, error) {
		artistID, ok := firstArtistID(s.song)
		if !ok {
			return "", skipError("搜索样本缺歌手 ID")
		}
		return withTimeout(ctx, func(ctx context.Context) (string, error) {
			res, err := artist_songs.Execute(ctx, client, id, artist_songs.Query{
				ID: artistID, Page: 1, PageSize: 10, Sort: "new",
			})
			if err != nil {
				return "", err
			}
			return fmt.Sprintf("%d 首", len(res.Items)), nil
		})
	})

	run("artist_albums", func(ctx context.Context) (string, error) {
		artistID, ok := firstArtistID(s.song)
		if !ok {
			return "", skipError("搜索样本缺歌手 ID")
		}
		return withTimeout(ctx, func(ctx context.Context) (string, error) {
			res, err := artist_albums.Execute(ctx, client, id, artist_albums.Query{
				ID: artistID, Page: 1, PageSize: 10, Sort: "hot",
			})
			if err != nil {
				return "", err
			}
			return fmt.Sprintf("%d 张专辑", len(res.Items)), nil
		})
	})

	run("artist_lists", func(ctx context.Context) (string, error) {
		return withTimeout(ctx, func(ctx context.Context) (string, error) {
			res, err := artist_lists.Execute(ctx, client, id, artist_lists.Query{Sex: 1, Category: 1, Musician: 0})
			if err != nil {
				return "", err
			}
			return fmt.Sprintf("%d 组 / %d 性别筛选", len(res.Groups), len(res.SexFilters)), nil
		})
	})

	run("krm_audio", func(ctx context.Context) (string, error) {
		mixID, ok := songMixID(s.song)
		if !ok {
			return "", skipError("搜索样本缺 mixsongid")
		}
		return withTimeout(ctx, func(ctx context.Context) (string, error) {
			res, err := krm_audio.Execute(ctx, client, id, krm_audio.Query{AlbumAudioIDs: []uint64{mixID}})
			if err != nil {
				return "", err
			}
			return fmt.Sprintf("%d 条资源", len(res)), nil
		})
	})

	run("privilege_lite", func(ctx context.Context) (string, error) {
		if s.song == nil || len(s.song.Hash) != 32 {
			return "", skipError("搜索样本缺 hash")
		}
		albumID, ok := songAlbumID(s.song)
		var albumPtr *uint64
		if ok {
			albumPtr = &albumID
		}
		return withTimeout(ctx, func(ctx context.Context) (string, error) {
			res, err := privilege_lite.Execute(ctx, client, id, privilege_lite.Query{
				Resources: []privilege_lite.ResourceQuery{{Hash: s.song.Hash, AlbumID: albumPtr}},
			})
			if err != nil {
				return "", err
			}
			return fmt.Sprintf("%d 条权益", len(res)), nil
		})
	})

	run("kmr_audio_mv", func(ctx context.Context) (string, error) {
		mixID, ok := songMixID(s.song)
		if !ok {
			return "", skipError("搜索样本缺 mixsongid")
		}
		return withTimeout(ctx, func(ctx context.Context) (string, error) {
			res, err := kmr_audio_mv.Execute(ctx, client, id, kmr_audio_mv.Query{AlbumAudioID: mixID})
			if err != nil {
				return "", err
			}
			return fmt.Sprintf("%d 个 MV", len(res)), nil
		})
	})

	run("ai_recommend_song", func(ctx context.Context) (string, error) {
		return withTimeout(ctx, func(ctx context.Context) (string, error) {
			res, err := ai_recommend_song.Execute(ctx, client, id, ai_recommend_song.Query{Page: 1, PageSize: 10, Source: 2})
			if err != nil {
				return "", err
			}
			return fmt.Sprintf("%d 首", len(res.Songs)), nil
		})
	})

	run("personal_fm", func(ctx context.Context) (string, error) {
		if !s.logged {
			return "", skipError("未登录")
		}
		return withTimeout(ctx, func(ctx context.Context) (string, error) {
			res, err := personal_fm.Execute(ctx, client, id, personal_fm.Query{})
			if err != nil {
				return "", err
			}
			return fmt.Sprintf("%d 首（batch %s）", len(res.Songs), orDash(res.BatchMark)), nil
		})
	})

	// 云盘：列表 + 取址。列表要求登录态；取址用列表第一条的 hash。
	var cloudFirstFile *user_cloud.CloudFileTrack
	run("user_cloud", func(ctx context.Context) (string, error) {
		if !s.logged {
			return "", skipError("未登录")
		}
		return withTimeout(ctx, func(ctx context.Context) (string, error) {
			page, err := user_cloud.Execute(ctx, client, id, user_cloud.Query{Page: 1, PageSize: 20})
			if err != nil {
				return "", err
			}
			cloudFirstFile = nil
			if len(page.Page.Items) > 0 {
				cloudFirstFile = &page.Page.Items[0]
			}
			return fmt.Sprintf("%d 个文件", len(page.Page.Items)), nil
		})
	})

	run("user_cloud_url", func(ctx context.Context) (string, error) {
		if !s.logged {
			return "", skipError("未登录")
		}
		if cloudFirstFile == nil {
			return "", skipError("云盘为空")
		}
		return withTimeout(ctx, func(ctx context.Context) (string, error) {
			src, err := user_cloud_url.Execute(ctx, client, id, user_cloud_url.Query{
				Hash: cloudFirstFile.Song.Hash,
				Name: cloudFirstFile.SourceFileName,
			})
			if err != nil {
				return "", err
			}
			return fmt.Sprintf("主链 %d 条 / 备份 %d 条", len(src.URLs), len(src.BackupURLs)), nil
		})
	})

	run("album_dycover", func(ctx context.Context) (string, error) {
		mixID, ok := songMixID(s.song)
		if !ok {
			return "", skipError("搜索样本缺 mixsongid")
		}
		albumID, _ := songAlbumID(s.song)
		return withTimeout(ctx, func(ctx context.Context) (string, error) {
			res, err := album_dycover.Execute(ctx, client, id, album_dycover.Query{AlbumAudioID: mixID, AlbumID: albumID})
			if err != nil {
				return "", err
			}
			if res == nil {
				return "无动态封面", nil
			}
			return fmt.Sprintf("album %s：%d 个地址", res.AlbumID, len(res.URLs)), nil
		})
	})

	run("images_audio", func(ctx context.Context) (string, error) {
		audioID, ok := songAudioID(s.song)
		if !ok || s.song == nil {
			return "", skipError("搜索样本缺 audio_id")
		}
		mixID, _ := songMixID(s.song)
		resource := images_audio.Resource{
			AudioID: audioID, Hash: s.song.Hash, AlbumAudioID: mixID, Filename: s.song.Title,
		}
		return withTimeout(ctx, func(ctx context.Context) (string, error) {
			res, err := images_audio.Execute(ctx, client, id, images_audio.Query{
				Resources: []images_audio.Resource{resource}, Count: 5,
			})
			if err != nil {
				return "", err
			}
			return fmt.Sprintf("%d 组歌手图片", len(res)), nil
		})
	})

	run("song_barrage", func(ctx context.Context) (string, error) {
		if s.song == nil || len(s.song.Hash) != 32 {
			return "", skipError("搜索样本缺 hash")
		}
		return withTimeout(ctx, func(ctx context.Context) (string, error) {
			res, err := song_barrage.Execute(ctx, client, id, song_barrage.Query{
				Hash: s.song.Hash, Page: 1, PageSize: 10,
			})
			if err != nil {
				return "", err
			}
			return fmt.Sprintf("%d 条弹幕（total %s）", len(res.Comments), countText(res.Total)), nil
		})
	})

	run("user_history", func(ctx context.Context) (string, error) {
		if !s.logged {
			return "", skipError("未登录")
		}
		return withTimeout(ctx, func(ctx context.Context) (string, error) {
			res, err := user_history.Execute(ctx, client, id, user_history.Query{})
			if err != nil {
				return "", err
			}
			return fmt.Sprintf("%d 条历史", len(res.Items)), nil
		})
	})

	run("user_preference", func(ctx context.Context) (string, error) {
		if !s.logged {
			return "", skipError("未登录")
		}
		return withTimeout(ctx, func(ctx context.Context) (string, error) {
			res, err := user_preference.Execute(ctx, client, id)
			if err != nil {
				return "", err
			}
			return fmt.Sprintf("mode=%s", orDash(derefString(res.RecommendationMode))), nil
		})
	})
}

func firstRankID(ranks []rankcatalog.Rank) (uint64, bool) {
	for _, rank := range ranks {
		if rank.ID != nil && *rank.ID != 0 {
			return *rank.ID, true
		}
	}
	return 0, false
}

func countText32(n *uint32) string {
	if n == nil {
		return "?"
	}
	return strconv.FormatUint(uint64(*n), 10)
}

func songAlbumID(song *domain.SearchSong) (uint64, bool) {
	if song == nil {
		return 0, false
	}
	id, err := strconv.ParseUint(song.AlbumID, 10, 64)
	return id, err == nil && id != 0
}

// songMixID 是 album_audio_id（mixsongid）；krm_audio / kmr_audio_mv /
// album_dycover 都用它，而不是 audio_id。
func songMixID(song *domain.SearchSong) (uint64, bool) {
	if song == nil {
		return 0, false
	}
	id, err := strconv.ParseUint(song.ID, 10, 64)
	return id, err == nil && id != 0
}

func songAudioID(song *domain.SearchSong) (uint64, bool) {
	if song == nil || song.AudioID == nil || *song.AudioID == 0 {
		return 0, false
	}
	return *song.AudioID, true
}

func firstArtistID(song *domain.SearchSong) (uint64, bool) {
	if song == nil {
		return 0, false
	}
	for _, artist := range song.Artists {
		if artist.ID != nil && *artist.ID != 0 {
			return *artist.ID, true
		}
	}
	return 0, false
}

func derefString(value *string) string {
	if value == nil {
		return ""
	}
	return *value
}
