package domain

// 一起听（Listen Together）房间/歌曲/聊天 DTO。
//
// 逐字段对齐上游 crates/echo-api/src/domain/listen_together.rs。播放仍归房主
// 所有："房间"只是同步事实的载体，本文件不描述任何拿地址/授权的行为。
// 凭证（access_token）永远不进这些响应结构（upstream room.rs 明确排除）。

// ListenTogetherProfile 对齐 domain/listen_together.rs Profile。
type ListenTogetherProfile struct {
	ID                 string         `json:"id"`
	Name               string         `json:"name"`
	AvatarURL          *string        `json:"avatar_url"`
	EnteredAtSeconds   *uint64        `json:"entered_at_seconds"`
	EnteredDurationSec *uint64        `json:"entered_duration_seconds"`
	Extension          map[string]any `json:"extension"`
}

// ListenTogetherRoom 对齐 domain/listen_together.rs Room。
type ListenTogetherRoom struct {
	ID            string                  `json:"id"`
	Name          string                  `json:"name"`
	Owner         ListenTogetherProfile   `json:"owner"`
	MemberCount   *uint64                 `json:"member_count"`
	Capacity      *uint64                 `json:"capacity"`
	PrivacyCode   *uint32                 `json:"privacy_code"`
	ChatCode      *uint32                 `json:"chat_code"`
	ActiveCode    *uint32                 `json:"active_code"`
	BackgroundURL *string                 `json:"background_url"`
	ChannelID     string                  `json:"channel_id"`
	ChannelName   string                  `json:"channel_name"`
	CurrentSong   *ListenTogetherRoomSong `json:"current_song"`
	Members       []ListenTogetherProfile `json:"members"`
	Extension     map[string]any          `json:"extension"`
}

// ListenTogetherRoomPage 对齐 domain/listen_together.rs RoomPage。
type ListenTogetherRoomPage struct {
	Items     []ListenTogetherRoom `json:"items"`
	Ended     *bool                `json:"ended"`
	EndedCode *uint32              `json:"ended_code"`
	Cursor    *uint64              `json:"cursor"`
}

// ListenTogetherRoomSession 对齐 domain/listen_together.rs RoomSession。
// 注意：不含 access_token（凭证不回域）。
type ListenTogetherRoomSession struct {
	RoomID       string                 `json:"room_id"`
	Owner        *bool                  `json:"owner"`
	OwnerCode    *uint32                `json:"owner_code"`
	JoinedAtSec  *uint64                `json:"joined_at_seconds"`
	HeartbeatSec *uint64                `json:"heartbeat_seconds"`
	ActiveCode   *uint32                `json:"active_code"`
	Capacity     *uint64                `json:"capacity"`
	OwnerProfile *ListenTogetherProfile `json:"owner_profile"`
	Name         string                 `json:"name"`
	ChatCode     *uint32                `json:"chat_code"`
	Extension    map[string]any         `json:"extension"`
}

// ListenTogetherMembers 对齐 domain/listen_together.rs Members。
type ListenTogetherMembers struct {
	Items []ListenTogetherProfile `json:"items"`
	Total *uint64                 `json:"total"`
}

// ListenTogetherChatMessage 对齐 domain/listen_together.rs ChatMessage。
type ListenTogetherChatMessage struct {
	ID              string                `json:"id"`
	Author          ListenTogetherProfile `json:"author"`
	Text            string                `json:"text"`
	SentAtSeconds   *uint64               `json:"sent_at_seconds"`
	KindCode        *uint32               `json:"kind_code"`
	MessageTypeCode *uint32               `json:"message_type_code"`
	OnlineCode      *uint32               `json:"online_code"`
	Extension       map[string]any        `json:"extension"`
}

// ListenTogetherChatPage 对齐 domain/listen_together.rs ChatPage。
type ListenTogetherChatPage struct {
	Items         []ListenTogetherChatMessage `json:"items"`
	UnmappedItems []any                       `json:"unmapped_items"`
	Ended         *bool                       `json:"ended"`
	EndedCode     *uint32                     `json:"ended_code"`
}

// ListenTogetherRoomSongFacts 对齐 domain/listen_together.rs RoomSongFacts。
type ListenTogetherRoomSongFacts struct {
	OriginalHash   string                  `json:"original_hash"`
	OriginalSongID string                  `json:"original_song_id"`
	CanPlayCode    *uint32                 `json:"can_play_code"`
	GentingCode    *uint32                 `json:"genting_code"`
	SourceCode     *uint32                 `json:"source_code"`
	AnchorPlayCode *uint32                 `json:"anchor_play_code"`
	PurchaseCode   *uint32                 `json:"purchase_code"`
	AddedBy        []ListenTogetherProfile `json:"added_by"`
}

// ListenTogetherRoomSong 对齐 domain/listen_together.rs RoomSong。
type ListenTogetherRoomSong struct {
	Song DiscoverySong               `json:"song"`
	Room ListenTogetherRoomSongFacts `json:"room"`
}

// ListenTogetherRoomPlaylist 对齐 domain/listen_together.rs RoomPlaylist。
type ListenTogetherRoomPlaylist struct {
	Items            []ListenTogetherRoomSong `json:"items"`
	Version          string                   `json:"version"`
	Quantity         *uint64                  `json:"quantity"`
	TimestampSeconds *uint64                  `json:"timestamp_seconds"`
	Extension        map[string]any           `json:"extension"`
}

// ListenTogetherRoomPlayback 对齐 domain/listen_together.rs RoomPlayback。
type ListenTogetherRoomPlayback struct {
	Hash             string                   `json:"hash"`
	SongID           string                   `json:"song_id"`
	PositionMS       *uint64                  `json:"position_ms"`
	PauseCode        *uint32                  `json:"pause_code"`
	PlayModeCode     *uint32                  `json:"play_mode_code"`
	TimestampSeconds *uint64                  `json:"timestamp_seconds"`
	Version          string                   `json:"version"`
	Songs            []ListenTogetherRoomSong `json:"songs"`
	ProviderExt      map[string]any           `json:"provider_extension"`
}

// ListenTogetherSongOrder 对齐 domain/listen_together.rs SongOrder。
type ListenTogetherSongOrder struct {
	Song      ListenTogetherRoomSong `json:"song"`
	Requester ListenTogetherProfile  `json:"requester"`
}

// ListenTogetherSongOrders 对齐 domain/listen_together.rs SongOrders。
type ListenTogetherSongOrders struct {
	Items []ListenTogetherSongOrder `json:"items"`
	Total *uint64                   `json:"total"`
}

// ListenTogetherAudioSource 对齐 domain/listen_together.rs AudioSource。
type ListenTogetherAudioSource struct {
	URLs        []string       `json:"urls"`
	DurationMS  *uint64        `json:"duration_ms"`
	SizeBytes   *uint64        `json:"size_bytes"`
	BitRateBPS  *uint64        `json:"bit_rate_bps"`
	Extension   string         `json:"extension"`
	Volume      *float64       `json:"volume"`
	VolumeGain  *float64       `json:"volume_gain"`
	VolumePeak  *float64       `json:"volume_peak"`
	StatusCode  *uint32        `json:"status_code"`
	ProviderExt map[string]any `json:"provider_extension"`
}

// ListenTogetherCommandResult 对齐 domain/listen_together.rs CommandResult。
type ListenTogetherCommandResult struct {
	Version   string `json:"version"`
	MessageID string `json:"message_id"`
}

// ListenTogetherAudioRef 对齐 domain/listen_together.rs AudioRef。
type ListenTogetherAudioRef struct {
	Hash   string `json:"hash"`
	SongID string `json:"song_id"`
}

// ListenTogetherInitialPlayback 对齐 domain/listen_together.rs InitialPlayback。
type ListenTogetherInitialPlayback struct {
	Audio      ListenTogetherAudioRef `json:"audio"`
	PositionMS uint64                 `json:"position_ms"`
	Playing    bool                   `json:"playing"`
	PlayMode   uint8                  `json:"play_mode"`
}
