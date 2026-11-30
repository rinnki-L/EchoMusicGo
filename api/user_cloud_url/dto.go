package user_cloud_url

// CloudSource 对齐 user_cloud_url.rs:54-62。
type CloudSource struct {
	URLs              []string       `json:"urls"`
	BackupURLs        []string       `json:"backup_urls"`
	FileSizeBytes     *uint64        `json:"file_size_bytes"`
	Extension         string         `json:"extension"`
	Hash              string         `json:"hash"`
	ProviderExtension map[string]any `json:"provider_extension"`
}
