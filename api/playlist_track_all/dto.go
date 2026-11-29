package playlist_track_all

import (
	"probe/api/playlistsong"
	"probe/domain"
)

// PublicPlaylistTrack 对齐 playlist_track_all.rs:63-70。
type PublicPlaylistTrack struct {
	Song               domain.SongSummary    `json:"song"`
	Metadata           playlistsong.Metadata `json:"metadata"`
	FileID             *uint64               `json:"file_id"`
	SortIndex          *int64                `json:"sort_index"`
	CollectedAtSeconds *uint64               `json:"collected_at_seconds"`
}
