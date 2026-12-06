package database

import (
	"database/sql"
	"fmt"
)

type PlaylistInfo struct {
	ID       int    `json:"id"`
	Title    string `json:"title"`
	ParentID int    `json:"parentId"`
	Count    int    `json:"count"`
}

type TrackInfo struct {
	ID       int     `json:"id"`
	Title    string  `json:"title"`
	Artist   string  `json:"artist"`
	Album    string  `json:"album"`
	Genre    string  `json:"genre"`
	BPM      float64 `json:"bpm"`
	Length   int     `json:"length"`
	Filename string  `json:"filename"`
	Path     string  `json:"path"`
	Key      int     `json:"key"`
	KeyName  string  `json:"keyName"`
	Camelot  string  `json:"camelot"`
	Rating   int     `json:"rating"`
}

// playlistTrackJoinOn matches PlaylistEntity rows to their Track rows for both
// local tracks (pe.databaseUuid matches local Information.uuid or is empty/NULL)
// and Sync Manager packed USB tracks (pe.databaseUuid/pe.trackId matches
// Track.originDatabaseUuid/Track.originTrackId).
const playlistTrackJoinOn = `
	(
		((pe.databaseUuid = (SELECT uuid FROM Information LIMIT 1) OR pe.databaseUuid IS NULL OR pe.databaseUuid = '') AND pe.trackId = t.id)
		OR (pe.databaseUuid IS NOT NULL AND pe.databaseUuid != '' AND pe.databaseUuid = t.originDatabaseUuid AND t.originTrackId IS NOT NULL AND t.originTrackId > 0 AND pe.trackId = t.originTrackId)
	)
`

type linkedPlaylistItem[T any] struct {
	entityID     int
	nextEntityID int
	hasItem      bool
	item         T
}

// orderPlaylistItems reconstructs Engine DJ's playlist track order using the
// PlaylistEntity.nextEntityId singly-linked list, falling back cleanly to pe.id
// order when links are missing, forked, or cyclic.
func orderPlaylistItems[T any](entries []linkedPlaylistItem[T]) []T {
	if len(entries) == 0 {
		return []T{}
	}

	byEntityID := make(map[int][]int, len(entries))
	for i, e := range entries {
		byEntityID[e.entityID] = append(byEntityID[e.entityID], i)
	}

	referenced := make(map[int]bool, len(entries))
	for _, e := range entries {
		if e.nextEntityID > 0 {
			if _, ok := byEntityID[e.nextEntityID]; ok {
				referenced[e.nextEntityID] = true
			}
		}
	}

	visitedEntity := make(map[int]bool, len(entries))
	result := make([]T, 0, len(entries))

	walkFrom := func(startEntityID int) {
		curr := startEntityID
		for curr > 0 && !visitedEntity[curr] {
			indices, ok := byEntityID[curr]
			if !ok {
				break
			}
			visitedEntity[curr] = true
			next := 0
			for _, idx := range indices {
				e := entries[idx]
				if e.hasItem {
					result = append(result, e.item)
				}
				if next == 0 && e.nextEntityID > 0 {
					next = e.nextEntityID
				}
			}
			curr = next
		}
	}

	// First walk from every list head (entities not referenced as nextEntityId)
	// in pe.id order.
	for _, e := range entries {
		if !referenced[e.entityID] && !visitedEntity[e.entityID] {
			walkFrom(e.entityID)
		}
	}

	// Fallback for cyclic or disconnected components so no tracks are ever dropped.
	for _, e := range entries {
		if !visitedEntity[e.entityID] {
			walkFrom(e.entityID)
		}
	}

	return result
}

// ListPlaylists returns all persisted playlists in the target (or active) library.
func ListPlaylists(target ...string) ([]PlaylistInfo, error) {
	dbPath, err := resolveOperationLibrary(target)
	if err != nil {
		return nil, err
	}

	db, err := openReadOnly(dbPath)
	if err != nil {
		return nil, err
	}
	defer db.Close()

	rows, err := db.Query(`
		SELECT p.id, COALESCE(p.title, ''), COALESCE(p.parentListId, 0),
			COALESCE((
				SELECT COUNT(*)
				FROM PlaylistEntity pe
				JOIN Track t ON ` + playlistTrackJoinOn + `
				WHERE pe.listId = p.id
			), 0) AS trackCount
		FROM Playlist p
		WHERE p.isPersisted = 1
		ORDER BY COALESCE(p.title, ''), p.id
	`)
	if err != nil {
		return nil, fmt.Errorf("failed to query playlists: %w", err)
	}
	defer rows.Close()

	var playlists []PlaylistInfo
	for rows.Next() {
		var p PlaylistInfo
		if err := rows.Scan(&p.ID, &p.Title, &p.ParentID, &p.Count); err != nil {
			return nil, fmt.Errorf("failed to scan playlist: %w", err)
		}
		playlists = append(playlists, p)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("failed iterating playlists: %w", err)
	}

	if playlists == nil {
		playlists = []PlaylistInfo{}
	}
	return playlists, nil
}

// GetPlaylistTracks returns all tracks belonging to playlistID in Engine DJ's
// nextEntityId order, matching both local and Sync Manager packed USB tracks.
func GetPlaylistTracks(playlistID int, target ...string) ([]TrackInfo, error) {
	dbPath, err := resolveOperationLibrary(target)
	if err != nil {
		return nil, err
	}

	db, err := openReadOnly(dbPath)
	if err != nil {
		return nil, err
	}
	defer db.Close()

	rows, err := db.Query(`
		SELECT pe.id, COALESCE(pe.nextEntityId, 0),
			t.id, COALESCE(t.title,''), COALESCE(t.artist,''), COALESCE(t.album,''),
			COALESCE(t.genre,''), COALESCE(NULLIF(t.bpmAnalyzed, 0), NULLIF(t.bpm, 0), 0),
			COALESCE(t.length, 0), COALESCE(t.filename,''), COALESCE(t.path,''),
			COALESCE(t.key, -1), COALESCE(t.rating, 0)
		FROM PlaylistEntity pe
		LEFT JOIN Track t ON `+playlistTrackJoinOn+`
		WHERE pe.listId = ?
		ORDER BY pe.id
	`, playlistID)
	if err != nil {
		return nil, fmt.Errorf("failed to query tracks: %w", err)
	}
	defer rows.Close()

	var entries []linkedPlaylistItem[TrackInfo]
	for rows.Next() {
		var entityID, nextEntityID int
		var trackID sql.NullInt64
		var t TrackInfo
		if err := rows.Scan(
			&entityID, &nextEntityID,
			&trackID, &t.Title, &t.Artist, &t.Album,
			&t.Genre, &t.BPM,
			&t.Length, &t.Filename, &t.Path,
			&t.Key, &t.Rating,
		); err != nil {
			return nil, fmt.Errorf("failed to scan playlist track: %w", err)
		}
		entry := linkedPlaylistItem[TrackInfo]{
			entityID:     entityID,
			nextEntityID: nextEntityID,
		}
		if trackID.Valid {
			t.ID = int(trackID.Int64)
			t.Path = ResolveTrackPath(dbPath, t.Path)
			t.KeyName = KeyName(t.Key)
			t.Camelot = KeyCamelot(t.Key)
			entry.hasItem = true
			entry.item = t
		}
		entries = append(entries, entry)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("failed iterating playlist tracks: %w", err)
	}

	return orderPlaylistItems(entries), nil
}
