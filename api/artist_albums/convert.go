package artist_albums

import (
	"probe/apierr"
	"probe/domain"
	"probe/domain/jsonutil"
)

// Convert 是纯函数：原始响应 → Page<AlbumSummary>。对齐 artist_albums.rs:63-101。
func Convert(raw []byte, page, pageSize uint32) (*domain.Page[domain.AlbumSummary], error) {
	var w wire
	if err := jsonutil.Decode(raw, &w); err != nil {
		return nil, apierr.Decode()
	}
	if failure := apierr.Success(w.Status, w.ErrorCode); failure != nil {
		return nil, failure
	}
	var rows []wireAlbum
	if len(w.Data) > 0 {
		if err := jsonutil.Decode(w.Data, &rows); err != nil {
			return nil, apierr.Decode()
		}
	}
	items := make([]domain.AlbumSummary, 0, len(rows))
	for _, album := range rows {
		artists := make([]domain.ArtistRef, 0, len(album.Authors))
		for _, author := range album.Authors {
			if author.AuthorName == "" {
				continue
			}
			artists = append(artists, domain.ArtistRef{ID: author.AuthorID, Name: author.AuthorName})
		}
		if len(artists) == 0 && album.AuthorName != "" {
			artists = append(artists, domain.ArtistRef{Name: album.AuthorName})
		}
		items = append(items, domain.AlbumSummary{
			ID:          album.AlbumID,
			Title:       album.AlbumName,
			Artists:     artists,
			CoverURL:    domain.CoverURL(album.SizableCover),
			PublishedAt: album.PublishDate,
		})
	}
	return &domain.Page[domain.AlbumSummary]{
		Page:     &page,
		PageSize: &pageSize,
		Total:    w.Total,
		Items:    items,
	}, nil
}
