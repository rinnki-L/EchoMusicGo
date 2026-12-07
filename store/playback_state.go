package store

import "probe/domain"

// PlaybackStateFile 是上次播放状态的 JSON 数据集名：队列、当前下标、进度
// 与播放模式，用于「启动恢复上次播放」。
const PlaybackStateFile = "playback_state"

// PlaybackState 是持久化的播放现场。Items 只存歌曲摘要（歌名/歌手/封面/
// hash 等），恢复时重建队列；PositionMs 是当前曲目进度。
type PlaybackState struct {
	Items      []domain.SongSummary `json:"items"`
	Index      int                  `json:"index"`
	PositionMs int64                `json:"position_ms"`
	PlayMode   string               `json:"play_mode,omitempty"`
	// Playing 记录退出瞬间是否正在播放：true 表示下次启动恢复后自动续播，
	// false（含旧版本无此字段的缺省值）表示恢复为暂停态、等用户起播。
	Playing bool `json:"playing,omitempty"`
}

// LoadPlaybackState 读取上次播放状态；文件不存在返回 found=false。
func LoadPlaybackState(st *Store) (state PlaybackState, found bool, err error) {
	if st == nil {
		return PlaybackState{}, false, errNilStore
	}
	found, err = st.Read(PlaybackStateFile, &state)
	return state, found, err
}

// SavePlaybackState 写入上次播放状态。
func SavePlaybackState(st *Store, state PlaybackState) error {
	if st == nil {
		return errNilStore
	}
	if state.PlayMode == "" {
		state.PlayMode = PlayModeSequence
	}
	return st.Write(PlaybackStateFile, state, false)
}
