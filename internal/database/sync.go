package database

import (
	"fmt"
	"math"
)

// SyncableTrack holds the analysis data that can be written back to a file's tags.
type SyncableTrack struct {
	ID      int     `json:"id"`
	Title   string  `json:"title"`
	Artist  string  `json:"artist"`
	Path    string  `json:"path"`
	BPM     float64 `json:"bpm"`
	Key     int     `json:"key"`
	KeyName string  `json:"keyName"`
	Camelot string  `json:"camelot"`
	ID3Key  string  `json:"id3Key"`
}

// GetSyncableTracks returns all available, analyzed local tracks that have BPM
// or key data from Engine DJ, ready for write-back to ID3 tags.
func GetSyncableTracks(target ...string) ([]SyncableTrack, error) {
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
		SELECT id, COALESCE(title,''), COALESCE(artist,''), COALESCE(path,''),
			COALESCE(NULLIF(bpmAnalyzed, 0), NULLIF(bpm, 0), 0), COALESCE(key, -1)
		FROM Track
		WHERE isAvailable = 1 AND isAnalyzed = 1
			AND path IS NOT NULL AND path != ''
			AND (COALESCE(bpmAnalyzed, 0) > 0 OR COALESCE(bpm, 0) > 0 OR (key IS NOT NULL AND key >= 0))
		ORDER BY artist, title
	`)
	if err != nil {
		return nil, fmt.Errorf("failed to query tracks: %w", err)
	}
	defer rows.Close()

	var tracks []SyncableTrack
	for rows.Next() {
		var t SyncableTrack
		if err := rows.Scan(&t.ID, &t.Title, &t.Artist, &t.Path,
			&t.BPM, &t.Key); err != nil {
			return nil, fmt.Errorf("failed to scan syncable track: %w", err)
		}
		t.Path = ResolveTrackPath(dbPath, t.Path)
		t.BPM = math.Round(t.BPM*100) / 100
		t.KeyName = KeyName(t.Key)
		t.Camelot = KeyCamelot(t.Key)
		t.ID3Key = KeyID3(t.Key)
		tracks = append(tracks, t)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("failed iterating syncable tracks: %w", err)
	}
	if tracks == nil {
		tracks = []SyncableTrack{}
	}
	return tracks, nil
}
