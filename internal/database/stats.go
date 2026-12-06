package database

import (
	"database/sql"
	"fmt"
	"strconv"
	"strings"
	"time"
)

// LibraryStats holds aggregate statistics about the Engine Library.
type LibraryStats struct {
	TotalTracks     int            `json:"totalTracks"`
	TotalDuration   int            `json:"totalDuration"`  // seconds
	TotalFileBytes  int64          `json:"totalFileBytes"` // bytes
	AnalyzedTracks  int            `json:"analyzedTracks"`
	MissingTracks   int            `json:"missingTracks"`
	NeverPlayed     int            `json:"neverPlayed"`
	FileTypes       []KVCount      `json:"fileTypes"`
	TopGenres       []KVCount      `json:"topGenres"`
	BPMDistribution []BPMBucket    `json:"bpmDistribution"`
	RecentlyAdded   []TrackSummary `json:"recentlyAdded"`
}

// PlayStats holds play-history statistics.
type PlayStats struct {
	MostPlayed   []TrackSummary `json:"mostPlayed"`
	RecentPlayed []TrackSummary `json:"recentPlayed"`
	NeverPlayed  []TrackSummary `json:"neverPlayed"`
}

type KVCount struct {
	Key   string `json:"key"`
	Count int    `json:"count"`
}

type BPMBucket struct {
	Range string `json:"range"`
	Count int    `json:"count"`
}

type TrackSummary struct {
	ID         int     `json:"id"`
	Title      string  `json:"title"`
	Artist     string  `json:"artist"`
	BPM        float64 `json:"bpm"`
	Key        int     `json:"key"`
	KeyName    string  `json:"keyName"`
	PlayCount  int     `json:"playCount"`
	LastPlayed string  `json:"lastPlayed"`
	DateAdded  string  `json:"dateAdded"`
}

// formatEpochTimestamp normalizes Engine DJ numeric Unix epoch timestamps
// (seconds or milliseconds) into "YYYY-MM-DD HH:MM:SS" UTC strings while
// leaving already-formatted date strings untouched.
func formatEpochTimestamp(raw string) string {
	s := strings.TrimSpace(raw)
	if s == "" || s == "0" {
		return ""
	}
	if n, err := strconv.ParseInt(s, 10, 64); err == nil {
		if n <= 0 {
			return ""
		}
		if n > 1_000_000_000_000 {
			n /= 1000
		}
		return time.Unix(n, 0).UTC().Format("2006-01-02 15:04:05")
	}
	return s
}

// GetLibraryStats returns aggregate statistics for the target (or active) library.
func GetLibraryStats(target ...string) (*LibraryStats, error) {
	dbPath, err := resolveOperationLibrary(target)
	if err != nil {
		return nil, fmt.Errorf("no Engine Library found: %w", err)
	}

	db, err := openReadOnly(dbPath)
	if err != nil {
		return nil, err
	}
	defer db.Close()

	stats := &LibraryStats{
		FileTypes:       []KVCount{},
		TopGenres:       []KVCount{},
		BPMDistribution: []BPMBucket{},
		RecentlyAdded:   []TrackSummary{},
	}

	// Totals (NeverPlayed aligned with PlayStats.NeverPlayed)
	err = db.QueryRow(`
		SELECT
			COUNT(*),
			COALESCE(SUM(length), 0),
			COALESCE(SUM(fileBytes), 0),
			COALESCE(SUM(CASE WHEN isAnalyzed = 1 THEN 1 ELSE 0 END), 0),
			COALESCE(SUM(CASE WHEN isAvailable = 0 THEN 1 ELSE 0 END), 0),
			COALESCE(SUM(CASE WHEN isAvailable = 1 AND (playedIndicator IS NULL OR playedIndicator = 0) THEN 1 ELSE 0 END), 0)
		FROM Track
	`).Scan(&stats.TotalTracks, &stats.TotalDuration, &stats.TotalFileBytes,
		&stats.AnalyzedTracks, &stats.MissingTracks, &stats.NeverPlayed)
	if err != nil {
		return nil, fmt.Errorf("failed to query totals: %w", err)
	}

	// File type breakdown (GROUP BY normalized expression)
	rows, err := db.Query(`
		SELECT UPPER(COALESCE(NULLIF(TRIM(fileType), ''), 'Unknown')) AS normalizedType, COUNT(*)
		FROM Track
		GROUP BY normalizedType
		ORDER BY COUNT(*) DESC, normalizedType ASC
		LIMIT 10
	`)
	if err != nil {
		return nil, fmt.Errorf("failed to query file types: %w", err)
	}
	defer rows.Close()
	for rows.Next() {
		var kv KVCount
		if err := rows.Scan(&kv.Key, &kv.Count); err != nil {
			return nil, fmt.Errorf("failed to scan file type: %w", err)
		}
		stats.FileTypes = append(stats.FileTypes, kv)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("failed iterating file types: %w", err)
	}

	// Top genres (GROUP BY normalized expression)
	rows2, err := db.Query(`
		SELECT COALESCE(NULLIF(TRIM(genre), ''), 'Unknown') AS normalizedGenre, COUNT(*)
		FROM Track
		GROUP BY normalizedGenre
		ORDER BY COUNT(*) DESC, normalizedGenre ASC
		LIMIT 10
	`)
	if err != nil {
		return nil, fmt.Errorf("failed to query top genres: %w", err)
	}
	defer rows2.Close()
	for rows2.Next() {
		var kv KVCount
		if err := rows2.Scan(&kv.Key, &kv.Count); err != nil {
			return nil, fmt.Errorf("failed to scan top genre: %w", err)
		}
		stats.TopGenres = append(stats.TopGenres, kv)
	}
	if err := rows2.Err(); err != nil {
		return nil, fmt.Errorf("failed iterating top genres: %w", err)
	}

	// BPM distribution in a single CASE aggregation query using NULLIF fallback
	var bUnder60, b60, b70, b80, b90, b100, b110, b120, b130, b140, b150, b160, b180Plus int
	err = db.QueryRow(`
		SELECT
			COALESCE(SUM(CASE WHEN eff > 0   AND eff < 60  THEN 1 ELSE 0 END), 0),
			COALESCE(SUM(CASE WHEN eff >= 60  AND eff < 70  THEN 1 ELSE 0 END), 0),
			COALESCE(SUM(CASE WHEN eff >= 70  AND eff < 80  THEN 1 ELSE 0 END), 0),
			COALESCE(SUM(CASE WHEN eff >= 80  AND eff < 90  THEN 1 ELSE 0 END), 0),
			COALESCE(SUM(CASE WHEN eff >= 90  AND eff < 100 THEN 1 ELSE 0 END), 0),
			COALESCE(SUM(CASE WHEN eff >= 100 AND eff < 110 THEN 1 ELSE 0 END), 0),
			COALESCE(SUM(CASE WHEN eff >= 110 AND eff < 120 THEN 1 ELSE 0 END), 0),
			COALESCE(SUM(CASE WHEN eff >= 120 AND eff < 130 THEN 1 ELSE 0 END), 0),
			COALESCE(SUM(CASE WHEN eff >= 130 AND eff < 140 THEN 1 ELSE 0 END), 0),
			COALESCE(SUM(CASE WHEN eff >= 140 AND eff < 150 THEN 1 ELSE 0 END), 0),
			COALESCE(SUM(CASE WHEN eff >= 150 AND eff < 160 THEN 1 ELSE 0 END), 0),
			COALESCE(SUM(CASE WHEN eff >= 160 AND eff < 180 THEN 1 ELSE 0 END), 0),
			COALESCE(SUM(CASE WHEN eff >= 180               THEN 1 ELSE 0 END), 0)
		FROM (
			SELECT COALESCE(NULLIF(bpmAnalyzed, 0), NULLIF(bpm, 0), 0) AS eff
			FROM Track
		)
	`).Scan(&bUnder60, &b60, &b70, &b80, &b90, &b100, &b110, &b120, &b130, &b140, &b150, &b160, &b180Plus)
	if err != nil {
		return nil, fmt.Errorf("failed to query BPM distribution: %w", err)
	}

	buckets := []BPMBucket{
		{Range: "< 60", Count: bUnder60},
		{Range: "60-70", Count: b60},
		{Range: "70-80", Count: b70},
		{Range: "80-90", Count: b80},
		{Range: "90-100", Count: b90},
		{Range: "100-110", Count: b100},
		{Range: "110-120", Count: b110},
		{Range: "120-130", Count: b120},
		{Range: "130-140", Count: b130},
		{Range: "140-150", Count: b140},
		{Range: "150-160", Count: b150},
		{Range: "160-180", Count: b160},
		{Range: "180+", Count: b180Plus},
	}
	for _, b := range buckets {
		if b.Count > 0 {
			stats.BPMDistribution = append(stats.BPMDistribution, b)
		}
	}

	// Recently added (last 20 available tracks by dateAdded)
	rows3, err := db.Query(`
		SELECT id, COALESCE(title,''), COALESCE(artist,''),
			COALESCE(NULLIF(bpmAnalyzed, 0), NULLIF(bpm, 0), 0), COALESCE(key, -1),
			COALESCE(CAST(dateAdded AS TEXT), '')
		FROM Track
		WHERE isAvailable = 1
		ORDER BY CAST(dateAdded AS INTEGER) DESC, dateAdded DESC, id DESC
		LIMIT 20
	`)
	if err != nil {
		return nil, fmt.Errorf("failed to query recently added tracks: %w", err)
	}
	defer rows3.Close()
	for rows3.Next() {
		var t TrackSummary
		if err := rows3.Scan(&t.ID, &t.Title, &t.Artist, &t.BPM, &t.Key, &t.DateAdded); err != nil {
			return nil, fmt.Errorf("failed to scan recently added track: %w", err)
		}
		t.KeyName = KeyName(t.Key)
		t.DateAdded = formatEpochTimestamp(t.DateAdded)
		stats.RecentlyAdded = append(stats.RecentlyAdded, t)
	}
	if err := rows3.Err(); err != nil {
		return nil, fmt.Errorf("failed iterating recently added tracks: %w", err)
	}

	return stats, nil
}

// GetPlayStats returns play history statistics for the target (or active) library.
func GetPlayStats(target ...string) (*PlayStats, error) {
	dbPath, err := resolveOperationLibrary(target)
	if err != nil {
		return nil, fmt.Errorf("no Engine Library found: %w", err)
	}

	db, err := openReadOnly(dbPath)
	if err != nil {
		return nil, err
	}
	defer db.Close()

	result := &PlayStats{
		MostPlayed:   []TrackSummary{},
		RecentPlayed: []TrackSummary{},
		NeverPlayed:  []TrackSummary{},
	}

	scanTracks := func(rows *sql.Rows) ([]TrackSummary, error) {
		var list []TrackSummary
		for rows.Next() {
			var t TrackSummary
			if err := rows.Scan(&t.ID, &t.Title, &t.Artist, &t.BPM, &t.Key,
				&t.PlayCount, &t.LastPlayed); err != nil {
				return nil, fmt.Errorf("failed to scan play stat track: %w", err)
			}
			t.KeyName = KeyName(t.Key)
			t.LastPlayed = formatEpochTimestamp(t.LastPlayed)
			list = append(list, t)
		}
		if err := rows.Err(); err != nil {
			return nil, fmt.Errorf("failed iterating play stat tracks: %w", err)
		}
		if list == nil {
			list = []TrackSummary{}
		}
		return list, nil
	}

	// Played tracks sorted by recency (playedIndicator = global ordering counter,
	// NOT a per-track play count — Engine DJ does not record per-track counts)
	rows1, err := db.Query(`
		SELECT id, COALESCE(title,''), COALESCE(artist,''),
			COALESCE(NULLIF(bpmAnalyzed, 0), NULLIF(bpm, 0), 0), COALESCE(key, -1),
			0, COALESCE(CAST(timeLastPlayed AS TEXT), '')
		FROM Track
		WHERE isAvailable = 1 AND playedIndicator > 0
		ORDER BY playedIndicator DESC
		LIMIT 20
	`)
	if err != nil {
		return nil, fmt.Errorf("failed to query played tracks: %w", err)
	}
	result.MostPlayed, err = scanTracks(rows1)
	_ = rows1.Close()
	if err != nil {
		return nil, err
	}

	// Recently played (never place playedIndicator into PlayCount; filter CAST > 0)
	rows2, err := db.Query(`
		SELECT id, COALESCE(title,''), COALESCE(artist,''),
			COALESCE(NULLIF(bpmAnalyzed, 0), NULLIF(bpm, 0), 0), COALESCE(key, -1),
			0, COALESCE(CAST(timeLastPlayed AS TEXT), '')
		FROM Track
		WHERE isAvailable = 1 AND timeLastPlayed IS NOT NULL AND CAST(timeLastPlayed AS INTEGER) > 0
		ORDER BY CAST(timeLastPlayed AS INTEGER) DESC, timeLastPlayed DESC
		LIMIT 20
	`)
	if err != nil {
		return nil, fmt.Errorf("failed to query recently played tracks: %w", err)
	}
	result.RecentPlayed, err = scanTracks(rows2)
	_ = rows2.Close()
	if err != nil {
		return nil, err
	}

	// Never played
	rows3, err := db.Query(`
		SELECT id, COALESCE(title,''), COALESCE(artist,''),
			COALESCE(NULLIF(bpmAnalyzed, 0), NULLIF(bpm, 0), 0), COALESCE(key, -1),
			0, ''
		FROM Track
		WHERE isAvailable = 1 AND (playedIndicator IS NULL OR playedIndicator = 0)
		ORDER BY CAST(dateAdded AS INTEGER) DESC, dateAdded DESC, id DESC
		LIMIT 50
	`)
	if err != nil {
		return nil, fmt.Errorf("failed to query never played tracks: %w", err)
	}
	result.NeverPlayed, err = scanTracks(rows3)
	_ = rows3.Close()
	if err != nil {
		return nil, err
	}

	return result, nil
}
