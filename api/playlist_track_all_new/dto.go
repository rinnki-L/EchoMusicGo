package playlist_track_all_new

import (
	"probe/api/playlistsong"
	"probe/domain"
)

// CloudPlaylistTrack 对齐 playlist_track_all_new.rs:73-81。
type CloudPlaylistTrack struct {
	Song               domain.SongSummary    `json:"song"`
	Metadata           playlistsong.Metadata `json:"metadata"`
	FileID             *uint64               `json:"file_id"`
	SortIndex          *int64                `json:"sort_index"`
	FileSortIndex      *int64                `json:"file_sort_index"`
	CollectedAtSeconds *uint64               `json:"collected_at_seconds"`
}

// CloudPlaylistTracks 对齐 playlist_track_all_new.rs:82-88。
type CloudPlaylistTracks struct {
	Page         domain.Page[CloudPlaylistTrack] `json:"page"`
	UserID       *uint64                         `json:"user_id"`
	CloudListID  *uint64                         `json:"cloud_list_id"`
	Revision     *uint64                         `json:"revision"`
}
