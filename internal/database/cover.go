package database

import (
	"database/sql"
	"fmt"
)

// TrackPath is the minimal data needed for cover-art processing.
type TrackPath struct {
	ID   int    `json:"id"`
	Path string `json:"path"`
}

// GetAllTrackPaths returns the file paths of every available track with a non-empty path.
func GetAllTrackPaths(target ...string) ([]TrackPath, error) {
	dbPath, err := resolveOperationLibrary(target)
	if err != nil {
		return nil, fmt.Errorf("no Engine Library found: %w", err)
	}

	db, err := openReadOnly(dbPath)
	if err != nil {
		return nil, err
	}
	defer db.Close()

	rows, err := db.Query(`
		SELECT id, COALESCE(path,'')
		FROM Track
		WHERE isAvailable = 1 AND path IS NOT NULL AND path != ''
		ORDER BY id
	`)
	if err != nil {
		return nil, fmt.Errorf("query failed: %w", err)
	}
	defer rows.Close()

	var tracks []TrackPath
	for rows.Next() {
		var t TrackPath
		if err := rows.Scan(&t.ID, &t.Path); err != nil {
			return nil, fmt.Errorf("failed to scan track path: %w", err)
		}
		if t.Path != "" {
			t.Path = ResolveTrackPath(dbPath, t.Path)
			tracks = append(tracks, t)
		}
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("failed iterating track paths: %w", err)
	}
	if tracks == nil {
		tracks = []TrackPath{}
	}
	return tracks, nil
}

// GetPlaylistTrackPaths returns file paths for all available tracks in the given
// playlist (matching both local and Sync Manager packed USB tracks) in
// nextEntityId order.
func GetPlaylistTrackPaths(playlistID int, target ...string) ([]TrackPath, error) {
	dbPath, err := resolveOperationLibrary(target)
	if err != nil {
		return nil, fmt.Errorf("no Engine Library found: %w", err)
	}

	db, err := openReadOnly(dbPath)
	if err != nil {
		return nil, err
	}
	defer db.Close()

	rows, err := db.Query(`
		SELECT pe.id, COALESCE(pe.nextEntityId, 0),
			t.id, COALESCE(t.path,''), COALESCE(t.isAvailable, 0)
		FROM PlaylistEntity pe
		LEFT JOIN Track t ON `+playlistTrackJoinOn+`
		WHERE pe.listId = ?
		ORDER BY pe.id
	`, playlistID)
	if err != nil {
		return nil, fmt.Errorf("query failed: %w", err)
	}
	defer rows.Close()

	var entries []linkedPlaylistItem[TrackPath]
	for rows.Next() {
		var entityID, nextEntityID int
		var trackID sql.NullInt64
		var rawPath string
		var isAvailable int
		if err := rows.Scan(&entityID, &nextEntityID, &trackID, &rawPath, &isAvailable); err != nil {
			return nil, fmt.Errorf("failed to scan playlist track path: %w", err)
		}
		entry := linkedPlaylistItem[TrackPath]{
			entityID:     entityID,
			nextEntityID: nextEntityID,
		}
		if trackID.Valid && isAvailable == 1 && rawPath != "" {
			entry.hasItem = true
			entry.item = TrackPath{
				ID:   int(trackID.Int64),
				Path: ResolveTrackPath(dbPath, rawPath),
			}
		}
		entries = append(entries, entry)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("failed iterating playlist track paths: %w", err)
	}

	return orderPlaylistItems(entries), nil
}
