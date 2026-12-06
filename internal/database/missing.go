package database

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
)

// MissingTrack represents a track whose file is no longer available on disk.
type MissingTrack struct {
	ID       int    `json:"id"`
	Title    string `json:"title"`
	Artist   string `json:"artist"`
	Path     string `json:"path"`
	Filename string `json:"filename"`
}

// FindMissingTracks returns all tracks where isAvailable = 0.
func FindMissingTracks(target ...string) ([]MissingTrack, error) {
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
		SELECT id, COALESCE(title,''), COALESCE(artist,''),
			COALESCE(path,''), COALESCE(filename,'')
		FROM Track
		WHERE isAvailable = 0
		ORDER BY artist, title
	`)
	if err != nil {
		return nil, fmt.Errorf("failed to query missing tracks: %w", err)
	}
	defer rows.Close()

	var tracks []MissingTrack
	for rows.Next() {
		var t MissingTrack
		if err := rows.Scan(&t.ID, &t.Title, &t.Artist, &t.Path, &t.Filename); err != nil {
			return nil, fmt.Errorf("failed to scan missing track: %w", err)
		}
		t.Path = ResolveTrackPath(dbPath, t.Path)
		tracks = append(tracks, t)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("failed iterating missing tracks: %w", err)
	}
	if tracks == nil {
		tracks = []MissingTrack{}
	}
	return tracks, nil
}

// RemoveMissingTracks deletes the given track IDs from the database within a
// single BEGIN IMMEDIATE transaction with SQLite foreign keys enabled.
//
// Only tracks that are actually unavailable (isAvailable = 0) are removed —
// available tracks are skipped for safety. Before deleting each Track row, any
// referencing PlaylistEntity rows (matching either local databaseUuid or Sync
// Manager originDatabaseUuid/originTrackId) are deleted first so Engine DJ's
// trigger_before_delete_PlaylistEntity repairs nextEntityId links cleanly.
// Foreign key cascades then clean up PerformanceData and PreparelistEntity.
// Any SQL failure rolls back the entire batch and returns an error.
func RemoveMissingTracks(ids []int, target ...string) (int, error) {
	if len(ids) == 0 {
		return 0, nil
	}

	dbPath, err := resolveOperationLibrary(target)
	if err != nil {
		return 0, fmt.Errorf("no Engine Library found: %w", err)
	}

	db, err := openReadWrite(dbPath, "_foreign_keys=on")
	if err != nil {
		return 0, err
	}
	defer db.Close()

	ctx := context.Background()
	conn, err := db.Conn(ctx)
	if err != nil {
		return 0, fmt.Errorf("failed to acquire database connection: %w", err)
	}
	defer conn.Close()

	// Enforce foreign_keys outside the transaction (SQLite ignores changes inside a tx).
	if _, err := conn.ExecContext(ctx, "PRAGMA foreign_keys = ON"); err != nil {
		return 0, fmt.Errorf("failed to enable foreign keys: %w", err)
	}
	var fkEnabled int
	if err := conn.QueryRowContext(ctx, "PRAGMA foreign_keys").Scan(&fkEnabled); err != nil {
		return 0, fmt.Errorf("failed to verify foreign keys pragma: %w", err)
	}
	if fkEnabled != 1 {
		return 0, fmt.Errorf("SQLite foreign key enforcement is disabled")
	}

	if _, err := conn.ExecContext(ctx, "BEGIN IMMEDIATE"); err != nil {
		return 0, fmt.Errorf("failed to begin transaction: %w", err)
	}
	committed := false
	defer func() {
		if !committed {
			_, _ = conn.ExecContext(ctx, "ROLLBACK")
		}
	}()

	var localUUID string
	if err := conn.QueryRowContext(ctx, `SELECT COALESCE(uuid, '') FROM Information LIMIT 1`).Scan(&localUUID); err != nil && !errors.Is(err, sql.ErrNoRows) {
		return 0, fmt.Errorf("failed to read local database uuid: %w", err)
	}

	seen := make(map[int]struct{}, len(ids))
	deleted := 0
	for _, id := range ids {
		if _, dup := seen[id]; dup {
			continue
		}
		seen[id] = struct{}{}

		var originUUID sql.NullString
		var originTrackID sql.NullInt64
		err := conn.QueryRowContext(ctx, `
			SELECT originDatabaseUuid, originTrackId
			FROM Track
			WHERE id = ? AND isAvailable = 0
		`, id).Scan(&originUUID, &originTrackID)
		if errors.Is(err, sql.ErrNoRows) {
			continue
		}
		if err != nil {
			return 0, fmt.Errorf("failed to query track %d: %w", id, err)
		}

		// Delete matching PlaylistEntity rows first so trigger_before_delete_PlaylistEntity
		// repairs the nextEntityId linked list for both local and Sync Manager packed tracks.
		if originUUID.Valid && originUUID.String != "" && originTrackID.Valid && originTrackID.Int64 > 0 {
			if _, err := conn.ExecContext(ctx, `
				DELETE FROM PlaylistEntity
				WHERE ((databaseUuid = ? OR databaseUuid IS NULL OR databaseUuid = '') AND trackId = ?)
				   OR (databaseUuid = ? AND trackId = ?)
			`, localUUID, id, originUUID.String, originTrackID.Int64); err != nil {
				return 0, fmt.Errorf("failed to delete playlist entries for track %d: %w", id, err)
			}
		} else {
			if _, err := conn.ExecContext(ctx, `
				DELETE FROM PlaylistEntity
				WHERE (databaseUuid = ? OR databaseUuid IS NULL OR databaseUuid = '') AND trackId = ?
			`, localUUID, id); err != nil {
				return 0, fmt.Errorf("failed to delete playlist entries for track %d: %w", id, err)
			}
		}

		res, err := conn.ExecContext(ctx, `DELETE FROM Track WHERE id = ? AND isAvailable = 0`, id)
		if err != nil {
			return 0, fmt.Errorf("failed to delete track %d: %w", id, err)
		}
		n, err := res.RowsAffected()
		if err != nil {
			return 0, fmt.Errorf("failed to read rows affected for track %d: %w", id, err)
		}
		deleted += int(n)
	}

	if _, err := conn.ExecContext(ctx, "COMMIT"); err != nil {
		return 0, fmt.Errorf("failed to commit track removal: %w", err)
	}
	committed = true
	return deleted, nil
}
