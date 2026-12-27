package store

// 听歌统计聚合：直接复用 SQLite 里已有的 play_history（每次起播写一行）与
// songs 缓存（歌名/歌手/专辑/封面），不新增数据源，也不改播放路径。
//
// 口径说明：
//   - 「次数」= play_history 的行数。播放历史在每次起播时写一行（
//     services.PlaybackService.Play / 自动续播的 SetNext 都写），因此一行即
//     一次起播。
//   - 「时长」= 各行 listened_ms 之和。listened_ms 由切歌/退出时按媒体播放
//     位置回填（见 AddPlayedDuration 与 schema v2），默认 0，旧数据不影响计数。
//   - 「周」= 本周一 00:00（本地时区）至今；「全部」= 不限时间。
//
// 歌手/专辑的聚合在 Go 侧完成：songs.artists 是 JSON 数组，跨行按 JSON 分组
// 需要 JSON1 扩展，而 modernc 的可用性不保证；单机统计曲目数量有限，先在
// SQL 里按 song_id 聚合，再在内存里按歌曲元数据累计到歌手/专辑即可。

import (
	"sort"
	"strings"
	"time"

	"probe/domain"
)

// StatEntry 是统计榜单的一项（一首歌 / 一位歌手 / 一张专辑）。
type StatEntry struct {
	// Key 是聚合主键：歌曲为 song_id，歌手为小写名，专辑为 album_id（缺省退标题）。
	Key        string
	Title      string
	Subtitle   string
	CoverURL   string
	PlayCount  int64
	ListenedMS int64
}

// StatWindow 是一个时间窗口内的统计。
type StatWindow struct {
	// Since 是窗口起点（零值表示不限时间，「全部」窗口）。
	Since           time.Time
	TotalPlays      int64
	TotalListenedMS int64
	TopSongs        []StatEntry
	TopArtists      []StatEntry
	TopAlbums       []StatEntry
}

// PlayStats 是「周 / 全部」两个窗口的统计结果。
type PlayStats struct {
	Week StatWindow
	All  StatWindow
}

// PlayStats 聚合播放历史。limit 是每个榜单返回的条数（<=0 取 10，上限 100）。
// now 用于确定「本周」起点，便于测试注入。
func (l *Library) PlayStats(now time.Time, limit int) (PlayStats, error) {
	if l == nil || l.db == nil {
		return PlayStats{}, errNilStore
	}
	if limit <= 0 {
		limit = 10
	}
	if limit > 100 {
		limit = 100
	}
	all, err := l.statWindow(time.Time{}, limit)
	if err != nil {
		return PlayStats{}, err
	}
	week, err := l.statWindow(startOfWeek(now), limit)
	if err != nil {
		return PlayStats{}, err
	}
	return PlayStats{Week: week, All: all}, nil
}

// statWindow 计算一个时间窗口的统计；since 为零表示不限时间。
func (l *Library) statWindow(since time.Time, limit int) (StatWindow, error) {
	w := StatWindow{}
	where := ""
	var args []any
	if !since.IsZero() {
		w.Since = since
		where = " WHERE played_at >= ?"
		args = append(args, since.Unix())
	}

	// 总量：行数即次数，listened_ms 的和即时长。
	if err := l.db.QueryRow(
		`SELECT COUNT(*), COALESCE(SUM(listened_ms), 0) FROM play_history`+where,
		args...,
	).Scan(&w.TotalPlays, &w.TotalListenedMS); err != nil {
		return w, libErr("store: 无法读取播放统计", err)
	}

	// 按歌曲聚合（不设上限，歌手/专辑需要全量累计后再取前 N）。
	rows, err := l.db.Query(
		`SELECT song_id, COUNT(*), COALESCE(SUM(listened_ms), 0)
		   FROM play_history`+where+`
		  GROUP BY song_id`,
		args...,
	)
	if err != nil {
		return w, libErr("store: 无法读取播放统计", err)
	}
	perSong := make(map[string]StatEntry, 32)
	ids := make([]string, 0, 32)
	for rows.Next() {
		var (
			songID string
			plays  int64
			ms     int64
		)
		if err := rows.Scan(&songID, &plays, &ms); err != nil {
			rows.Close()
			return w, libErr("store: 无法读取播放统计", err)
		}
		if songID == "" {
			continue
		}
		perSong[songID] = StatEntry{Key: songID, PlayCount: plays, ListenedMS: ms}
		ids = append(ids, songID)
	}
	if err := rows.Err(); err != nil {
		rows.Close()
		return w, libErr("store: 无法读取播放统计", err)
	}
	rows.Close()

	if len(ids) == 0 {
		return w, nil
	}

	// 回查歌曲元数据；缺失的按占位处理，不让整页统计失败。
	meta, err := l.SongsByIDs(ids)
	if err != nil {
		return w, err
	}

	artists := make(map[string]*StatEntry, 16)
	albums := make(map[string]*StatEntry, 16)
	songs := make([]StatEntry, 0, len(perSong))
	for _, id := range ids {
		e := perSong[id]
		song, ok := meta[id]
		if ok {
			e.Title = strings.TrimSpace(song.Title)
			e.Subtitle = joinArtistNames(song.Artists)
			e.CoverURL = song.CoverURL
		}
		if e.Title == "" {
			e.Title = "未知曲目"
		}
		songs = append(songs, e)
		if !ok {
			continue
		}

		// 歌手：一首歌多位歌手时每位都计一次本曲次数。
		names := artistNames(song.Artists)
		for _, name := range names {
			key := strings.ToLower(name)
			ae := artists[key]
			if ae == nil {
				ae = &StatEntry{Key: key, Title: name}
				artists[key] = ae
			}
			ae.PlayCount += e.PlayCount
			ae.ListenedMS += e.ListenedMS
		}

		// 专辑：优先 album_id，缺省用标题；两者都没有则不统计。
		albumTitle := ""
		if song.AlbumTitle != nil {
			albumTitle = strings.TrimSpace(*song.AlbumTitle)
		}
		albumKey := strings.TrimSpace(song.AlbumID)
		if albumKey == "" {
			albumKey = albumTitle
		}
		if albumKey != "" {
			ae := albums[albumKey]
			if ae == nil {
				ae = &StatEntry{Key: albumKey, Title: albumTitle}
				albums[albumKey] = ae
			}
			if ae.Title == "" {
				ae.Title = albumTitle
			}
			ae.PlayCount += e.PlayCount
			ae.ListenedMS += e.ListenedMS
			if ae.CoverURL == "" {
				ae.CoverURL = song.CoverURL
			}
		}
	}

	w.TopSongs = topEntries(songs, limit)
	w.TopArtists = topEntries(statEntryValues(artists), limit)
	w.TopAlbums = topEntries(statEntryValues(albums), limit)
	return w, nil
}

// topEntries 按次数倒序、同次数按标题升序，取前 limit 条。
func topEntries(entries []StatEntry, limit int) []StatEntry {
	if len(entries) == 0 {
		return nil
	}
	sort.SliceStable(entries, func(i, j int) bool {
		if entries[i].PlayCount != entries[j].PlayCount {
			return entries[i].PlayCount > entries[j].PlayCount
		}
		return entries[i].Title < entries[j].Title
	})
	if limit > 0 && len(entries) > limit {
		entries = entries[:limit]
	}
	return entries
}

// statEntryValues 把 map 里的 *StatEntry 取成切片（值拷贝），供排序。
func statEntryValues(m map[string]*StatEntry) []StatEntry {
	out := make([]StatEntry, 0, len(m))
	for _, e := range m {
		out = append(out, *e)
	}
	return out
}

// startOfWeek 返回 now 所在周的周一 00:00（本地时区）。周日按本周最后一天处理。
func startOfWeek(now time.Time) time.Time {
	now = now.Local()
	wd := int(now.Weekday()) // Sunday = 0
	if wd == 0 {
		wd = 7 // 把周日当作一周的第 7 天
	}
	day := time.Date(now.Year(), now.Month(), now.Day(), 0, 0, 0, 0, now.Location())
	return day.AddDate(0, 0, -(wd - 1))
}

// artistNames 提取非空歌手名；结果保序去重，全部为空时返回「未知歌手」。
func artistNames(artists []domain.ArtistRef) []string {
	out := make([]string, 0, len(artists))
	seen := make(map[string]struct{}, len(artists))
	for _, a := range artists {
		name := strings.TrimSpace(a.Name)
		if name == "" {
			continue
		}
		key := strings.ToLower(name)
		if _, ok := seen[key]; ok {
			continue
		}
		seen[key] = struct{}{}
		out = append(out, name)
	}
	if len(out) == 0 {
		return []string{"未知歌手"}
	}
	return out
}

// joinArtistNames 把歌手名拼成「A、B」形态，供歌曲榜单的副标题展示。
func joinArtistNames(artists []domain.ArtistRef) string {
	return strings.Join(artistNames(artists), "、")
}
