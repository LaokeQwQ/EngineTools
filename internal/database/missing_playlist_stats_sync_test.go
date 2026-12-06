package database

import (
	"database/sql"
	"path/filepath"
	"testing"
)

func TestRemoveMissingTracksCascadeAndPlaylistLinkRepair(t *testing.T) {
	const usbUUID = "usb-db-uuid"
	const desktopUUID = "desktop-origin-uuid"

	dbPath := createTestEngineDB(t, usbUUID)
	db, err := sql.Open("sqlite3", sqliteURI(dbPath, "mode=rw&_foreign_keys=on"))
	if err != nil {
		t.Fatalf("open db: %v", err)
	}

	// Seed 4 tracks:
	// 1: available (must be skipped even if passed to RemoveMissingTracks)
	// 2: missing local track (with PerformanceData, PreparelistEntity, local PlaylistEntity)
	// 3: missing packed USB track (originDatabaseUuid=desktopUUID, originTrackId=99)
	// 4: available local track
	_, err = db.Exec(`
		INSERT INTO Track (id, title, artist, path, filename, isAvailable, originDatabaseUuid, originTrackId) VALUES
			(1, 'Alive A', 'Art', '../Music/a.mp3', 'a.mp3', 1, NULL, NULL),
			(2, 'Missing Local', 'Art', '../Music/missing_local.mp3', 'missing_local.mp3', 0, NULL, NULL),
			(3, 'Missing Packed', 'Art', '../Music/missing_packed.mp3', 'missing_packed.mp3', 0, ?, 99),
			(4, 'Alive B', 'Art', '../Music/b.mp3', 'b.mp3', 1, NULL, NULL);

		INSERT INTO PerformanceData (trackId, trackData) VALUES
			(1, X'01'), (2, X'02'), (3, X'03'), (4, X'04');

		INSERT INTO PreparelistEntity (id, trackId, trackNumber) VALUES
			(1, 2, 1), (2, 3, 2), (3, 4, 3);

		INSERT INTO Playlist (id, title, parentListId, isPersisted) VALUES
			(10, 'Local Chain', 0, 1),
			(20, 'Packed Chain', 0, 1);

		-- Local Chain: pe 101 (track 1) -> pe 102 (track 2, missing) -> pe 103 (track 4)
		INSERT INTO PlaylistEntity (id, listId, trackId, databaseUuid, nextEntityId) VALUES
			(101, 10, 1, ?, 102),
			(102, 10, 2, ?, 103),
			(103, 10, 4, ?, 0);

		-- Packed Chain: pe 201 (track 1) -> pe 202 (origin desktopUUID, trackId 99 -> track 3) -> pe 203 (track 4)
		INSERT INTO PlaylistEntity (id, listId, trackId, databaseUuid, nextEntityId) VALUES
			(201, 20, 1, ?, 202),
			(202, 20, 99, ?, 203),
			(203, 20, 4, ?, 0);
	`, desktopUUID, usbUUID, usbUUID, usbUUID, usbUUID, desktopUUID, usbUUID)
	if err != nil {
		t.Fatalf("seed db: %v", err)
	}
	_ = db.Close()

	// FindMissingTracks should find tracks 2 and 3.
	missing, err := FindMissingTracks(dbPath)
	if err != nil {
		t.Fatalf("FindMissingTracks failed: %v", err)
	}
	if len(missing) != 2 {
		t.Fatalf("expected 2 missing tracks, got %d", len(missing))
	}

	// Pass available track 1 along with missing tracks 2 and 3 (and duplicate 2).
	deleted, err := RemoveMissingTracks([]int{1, 2, 2, 3}, dbPath)
	if err != nil {
		t.Fatalf("RemoveMissingTracks failed: %v", err)
	}
	if deleted != 2 {
		t.Fatalf("expected 2 tracks deleted (skipping available track 1), got %d", deleted)
	}

	// Verify DB integrity, FK cascade, and nextEntityId link repair.
	verifyDB, err := sql.Open("sqlite3", sqliteURI(dbPath, readOnlyQuery))
	if err != nil {
		t.Fatalf("open verify db: %v", err)
	}
	defer verifyDB.Close()

	var fkViolations int
	fkRows, err := verifyDB.Query("PRAGMA foreign_key_check")
	if err != nil {
		t.Fatalf("foreign_key_check: %v", err)
	}
	for fkRows.Next() {
		fkViolations++
	}
	_ = fkRows.Close()
	if fkViolations != 0 {
		t.Fatalf("expected 0 foreign key violations, got %d", fkViolations)
	}

	var perfCount, prepCount int
	if err := verifyDB.QueryRow(`SELECT COUNT(*) FROM PerformanceData WHERE trackId IN (2, 3)`).Scan(&perfCount); err != nil {
		t.Fatalf("count PerformanceData: %v", err)
	}
	if perfCount != 0 {
		t.Errorf("expected PerformanceData for tracks 2 & 3 to cascade delete, remaining=%d", perfCount)
	}
	if err := verifyDB.QueryRow(`SELECT COUNT(*) FROM PreparelistEntity WHERE trackId IN (2, 3)`).Scan(&prepCount); err != nil {
		t.Fatalf("count PreparelistEntity: %v", err)
	}
	if prepCount != 0 {
		t.Errorf("expected PreparelistEntity for tracks 2 & 3 to cascade delete, remaining=%d", prepCount)
	}

	// Check nextEntityId repair from trigger_before_delete_PlaylistEntity.
	var next101, next201 int
	if err := verifyDB.QueryRow(`SELECT nextEntityId FROM PlaylistEntity WHERE id = 101`).Scan(&next101); err != nil {
		t.Fatalf("query pe 101: %v", err)
	}
	if next101 != 103 {
		t.Errorf("expected pe 101 nextEntityId to be repaired to 103, got %d", next101)
	}
	if err := verifyDB.QueryRow(`SELECT nextEntityId FROM PlaylistEntity WHERE id = 201`).Scan(&next201); err != nil {
		t.Fatalf("query pe 201: %v", err)
	}
	if next201 != 203 {
		t.Errorf("expected pe 201 nextEntityId to be repaired to 203, got %d", next201)
	}

	// Confirm track 1 still exists.
	count, err := CountTracks(dbPath)
	if err != nil || count != 2 {
		t.Fatalf("expected 2 remaining tracks (1 & 4), got count=%d err=%v", count, err)
	}
}

func TestRemoveMissingTracksRollbackOnError(t *testing.T) {
	const dbUUID = "rollback-uuid"
	dbPath := createTestEngineDB(t, dbUUID)
	db, err := sql.Open("sqlite3", sqliteURI(dbPath, "mode=rw&_foreign_keys=on"))
	if err != nil {
		t.Fatalf("open db: %v", err)
	}
	_, err = db.Exec(`
		INSERT INTO Track (id, title, isAvailable) VALUES (1, 'M1', 0), (2, 'M2', 0);
		INSERT INTO PerformanceData (trackId, trackData) VALUES (1, X'AA'), (2, X'BB');
		INSERT INTO Playlist (id, title, parentListId, isPersisted) VALUES (1, 'P', 0, 1);
		INSERT INTO PlaylistEntity (id, listId, trackId, databaseUuid, nextEntityId) VALUES
			(10, 1, 1, ?, 11),
			(11, 1, 2, ?, 0);
		CREATE TRIGGER fail_delete_track_2
		BEFORE DELETE ON Track
		WHEN OLD.id = 2
		BEGIN
			SELECT RAISE(ABORT, 'simulated sqlite failure');
		END;
	`, dbUUID, dbUUID)
	if err != nil {
		t.Fatalf("seed rollback db: %v", err)
	}
	_ = db.Close()

	deleted, err := RemoveMissingTracks([]int{1, 2}, dbPath)
	if err == nil {
		t.Fatalf("expected RemoveMissingTracks to fail and rollback, got deleted=%d err=nil", deleted)
	}

	// Track 1, its PerformanceData, and its PlaylistEntity must all be rolled back intact.
	verifyDB, err := sql.Open("sqlite3", sqliteURI(dbPath, readOnlyQuery))
	if err != nil {
		t.Fatalf("open verify db: %v", err)
	}
	defer verifyDB.Close()

	var tracks, perfs, entities int
	_ = verifyDB.QueryRow(`SELECT COUNT(*) FROM Track`).Scan(&tracks)
	_ = verifyDB.QueryRow(`SELECT COUNT(*) FROM PerformanceData`).Scan(&perfs)
	_ = verifyDB.QueryRow(`SELECT COUNT(*) FROM PlaylistEntity`).Scan(&entities)
	if tracks != 2 || perfs != 2 || entities != 2 {
		t.Fatalf("transaction did not fully roll back: tracks=%d perfs=%d entities=%d", tracks, perfs, entities)
	}
}

func TestPlaylistsCrossDBIsolationPackedUSBAndLinkedOrder(t *testing.T) {
	const localUUID = "local-uuid"
	const desktopUUID = "desktop-uuid"
	const foreignUSB = "unrelated-usb-uuid"

	dbPath := createTestEngineDB(t, localUUID)
	db, err := sql.Open("sqlite3", sqliteURI(dbPath, "mode=rw&_foreign_keys=on"))
	if err != nil {
		t.Fatalf("open db: %v", err)
	}

	_, err = db.Exec(`
		INSERT INTO Track (id, title, artist, path, filename, isAvailable, bpmAnalyzed, bpm, key, originDatabaseUuid, originTrackId) VALUES
			(42, 'Local Track 42', 'Local', '../Music/local42.mp3', 'local42.mp3', 1, 0.0, 125, 0, NULL, NULL),
			(7,  'Packed Track',   'Desk',  '../Music/packed7.mp3', 'packed7.mp3', 1, 128.5, 128, NULL, ?, 42),
			(9,  'Third Track',    'Art',   '../Music/third9.mp3',  'third9.mp3',  1, 130.0, 0, 15, NULL, NULL),
			(10, 'Missing Track',  'Art',   '../Music/miss10.mp3',  'miss10.mp3',  0, 120.0, 0, 1, NULL, NULL);

		INSERT INTO Playlist (id, title, parentListId, isPersisted) VALUES
			(1, 'Main Set', 0, 1),
			(2, 'Deleted Playlist', 0, 0),
			(3, NULL, NULL, 1),
			(4, 'Cyclic Set', 0, 1);

		-- Main Set linked order: pe 30 (track 9) -> pe 10 (foreign unresolvable trackId=42, skipped!) -> pe 20 (packed track 7) -> pe 25 (missing track 10) -> pe 15 (local track 42)
		INSERT INTO PlaylistEntity (id, listId, trackId, databaseUuid, nextEntityId) VALUES
			(10, 1, 42, ?, 20),
			(15, 1, 42, ?, 0),
			(20, 1, 42, ?, 25),
			(25, 1, 10, ?, 15),
			(30, 1, 9,  ?, 10);

		-- Playlist 3 has ONLY foreign unresolvable entity -> count must be 0, NOT 1!
		INSERT INTO PlaylistEntity (id, listId, trackId, databaseUuid, nextEntityId) VALUES
			(40, 3, 42, ?, 0);

		-- Cyclic playlist 4: 50 -> 51 -> 50
		INSERT INTO PlaylistEntity (id, listId, trackId, databaseUuid, nextEntityId) VALUES
			(50, 4, 9,  ?, 51),
			(51, 4, 42, ?, 50);
	`, desktopUUID, foreignUSB, localUUID, desktopUUID, localUUID, localUUID, foreignUSB, localUUID, localUUID)
	if err != nil {
		t.Fatalf("seed playlists: %v", err)
	}
	_ = db.Close()

	// 1. ListPlaylists: excludes isPersisted=0, handles NULL title/parentListId, accurate cross-DB count.
	pls, err := ListPlaylists(dbPath)
	if err != nil {
		t.Fatalf("ListPlaylists failed: %v", err)
	}
	if len(pls) != 3 {
		t.Fatalf("expected 3 persisted playlists (excluding isPersisted=0), got %d: %+v", len(pls), pls)
	}
	byID := map[int]PlaylistInfo{}
	for _, p := range pls {
		byID[p.ID] = p
	}
	if byID[1].Count != 4 {
		t.Errorf("Main Set count = %d, want 4 (9, packed 7, missing 10, local 42; excluding foreignUSB)", byID[1].Count)
	}
	if byID[3].Title != "" || byID[3].ParentID != 0 || byID[3].Count != 0 {
		t.Errorf("NULL-title playlist = %+v, want empty title, parent 0, count 0 (foreign track excluded)", byID[3])
	}

	// 2. GetPlaylistTracks: verifies exact nextEntityId order, cross-DB isolation, key=0 vs NULL, BPM fallback.
	tracks, err := GetPlaylistTracks(1, dbPath)
	if err != nil {
		t.Fatalf("GetPlaylistTracks failed: %v", err)
	}
	wantTrackIDs := []int{9, 7, 10, 42}
	if len(tracks) != len(wantTrackIDs) {
		t.Fatalf("got %d tracks, want %d: %+v", len(tracks), len(wantTrackIDs), tracks)
	}
	for i, wantID := range wantTrackIDs {
		if tracks[i].ID != wantID {
			t.Errorf("track[%d].ID = %d, want %d (full order: %+v)", i, tracks[i].ID, wantID, tracks)
		}
	}
	// Track 7 had NULL key -> Key == -1, KeyName == "", Camelot == "".
	if tracks[1].Key != -1 || tracks[1].KeyName != "" || tracks[1].Camelot != "" {
		t.Errorf("NULL key track got Key=%d KeyName=%q Camelot=%q", tracks[1].Key, tracks[1].KeyName, tracks[1].Camelot)
	}
	// Track 42 had bpmAnalyzed=0.0, bpm=125, key=0 (C / 8B).
	if tracks[3].BPM != 125 || tracks[3].Key != 0 || tracks[3].KeyName != "C" || tracks[3].Camelot != "8B" {
		t.Errorf("Track 42 unexpected BPM/Key: %+v", tracks[3])
	}

	// 3. GetPlaylistTrackPaths: excludes unavailable Track 10 and foreign entity, preserves linked order [9, 7, 42].
	paths, err := GetPlaylistTrackPaths(1, dbPath)
	if err != nil {
		t.Fatalf("GetPlaylistTrackPaths failed: %v", err)
	}
	wantPathIDs := []int{9, 7, 42}
	if len(paths) != len(wantPathIDs) {
		t.Fatalf("GetPlaylistTrackPaths got %d items, want %d: %+v", len(paths), len(wantPathIDs), paths)
	}
	for i, wantID := range wantPathIDs {
		if paths[i].ID != wantID {
			t.Errorf("paths[%d].ID = %d, want %d", i, paths[i].ID, wantID)
		}
	}

	// Foreign-only playlist 3 must return 0 tracks (NEVER match local Track 42!).
	foreignPaths, err := GetPlaylistTrackPaths(3, dbPath)
	if err != nil {
		t.Fatalf("GetPlaylistTrackPaths(3) failed: %v", err)
	}
	if len(foreignPaths) != 0 {
		t.Fatalf("expected 0 tracks for foreign-only playlist, got %+v", foreignPaths)
	}

	// 4. Cyclic playlist 4 must terminate cleanly and return both tracks [9, 42].
	cyclicTracks, err := GetPlaylistTracks(4, dbPath)
	if err != nil {
		t.Fatalf("GetPlaylistTracks(4) failed: %v", err)
	}
	if len(cyclicTracks) != 2 || cyclicTracks[0].ID != 9 || cyclicTracks[1].ID != 42 {
		t.Errorf("cyclic playlist unexpected result: %+v", cyclicTracks)
	}

	// 5. GetAllTrackPaths returns available tracks with non-empty path (7, 9, 42).
	allPaths, err := GetAllTrackPaths(dbPath)
	if err != nil {
		t.Fatalf("GetAllTrackPaths failed: %v", err)
	}
	if len(allPaths) != 3 {
		t.Errorf("GetAllTrackPaths got %d tracks, want 3", len(allPaths))
	}
}

func TestStatsPlayStatsAndSyncableTracks(t *testing.T) {
	dbPath := createTestEngineDB(t, "stats-sync-uuid")
	db, err := sql.Open("sqlite3", sqliteURI(dbPath, "mode=rw"))
	if err != nil {
		t.Fatalf("open db: %v", err)
	}

	_, err = db.Exec(`
		INSERT INTO Track (id, title, artist, path, fileType, genre, length, fileBytes, isAvailable, isAnalyzed, bpmAnalyzed, bpm, key, playedIndicator, timeLastPlayed, dateAdded) VALUES
			-- 1: C major (key=0), no BPM -> MUST be included in GetSyncableTracks!
			(1, 'C Major Only', 'Artist A', '../Music/c.mp3', 'mp3', 'House', 200, 5000, 1, 1, 0.0, 0, 0, 5, '1700000000', '1690000000'),
			-- 2: bpmAnalyzed=0 falls back to bpm=124, key=NULL -> Key=-1, fileType uppercase merge
			(2, 'Fallback BPM', 'Artist B', '../Music/fb.mp3', 'MP3', '', 180, 4000, 1, 1, 0.0, 124, NULL, 0, '0', '1695000000'),
			-- 3: Streaming track (empty path) -> MUST be excluded from GetSyncableTracks; BPM < 60 bucket; playedIndicator NULL
			(3, 'Stream Slow', 'Artist C', '', NULL, NULL, 240, 0, 1, 1, 55.0, 0, 15, NULL, '', '1696000000'),
			-- 4: High BPM (185 -> 180+ bucket), key=15 (Bbm / 3A), playedIndicator=10, epoch timestamp
			(4, 'Fast DnB', 'Artist D', '../Music/dnb.flac', 'flac', 'DnB', 300, 30000, 1, 1, 185.0, 0, 15, 10, '1710000000', '1705000000'),
			-- 5: Unavailable track with playedIndicator=0 -> must NOT be counted in NeverPlayed!
			(5, 'Missing Unplayed', 'Artist E', '../Music/miss.mp3', 'mp3', 'House', 100, 1000, 0, 0, 0.0, 0, NULL, 0, NULL, '1680000000');
	`)
	if err != nil {
		t.Fatalf("seed stats db: %v", err)
	}
	_ = db.Close()

	// --- GetLibraryStats ---
	libStats, err := GetLibraryStats(dbPath)
	if err != nil {
		t.Fatalf("GetLibraryStats failed: %v", err)
	}
	if libStats.TotalTracks != 5 || libStats.MissingTracks != 1 || libStats.AnalyzedTracks != 4 {
		t.Errorf("unexpected totals: %+v", libStats)
	}
	// Available tracks with playedIndicator NULL or 0 are tracks 2 and 3 (NOT unavailable track 5).
	if libStats.NeverPlayed != 2 {
		t.Errorf("LibraryStats.NeverPlayed = %d, want 2", libStats.NeverPlayed)
	}

	// FileTypes: mp3(1) + MP3(2) + mp3(5) = 3 merged under "MP3"; NULL(3) -> "UNKNOWN"; flac(4) -> "FLAC".
	ftMap := map[string]int{}
	for _, kv := range libStats.FileTypes {
		ftMap[kv.Key] = kv.Count
	}
	if ftMap["MP3"] != 3 || ftMap["FLAC"] != 1 || ftMap["UNKNOWN"] != 1 || len(libStats.FileTypes) != 3 {
		t.Errorf("unexpected FileTypes (expected case/null grouping): %+v", libStats.FileTypes)
	}

	// TopGenres: House=2, Unknown=2 ("" + NULL merged!), DnB=1.
	genreMap := map[string]int{}
	for _, kv := range libStats.TopGenres {
		genreMap[kv.Key] = kv.Count
	}
	if genreMap["House"] != 2 || genreMap["Unknown"] != 2 || genreMap["DnB"] != 1 || len(libStats.TopGenres) != 3 {
		t.Errorf("unexpected TopGenres (expected empty/null grouping): %+v", libStats.TopGenres)
	}

	// BPMDistribution: < 60 (55.0), 120-130 (fallback bpm=124), 180+ (185.0).
	bpmMap := map[string]int{}
	for _, b := range libStats.BPMDistribution {
		bpmMap[b.Range] = b.Count
	}
	if bpmMap["< 60"] != 1 || bpmMap["120-130"] != 1 || bpmMap["180+"] != 1 || len(libStats.BPMDistribution) != 3 {
		t.Errorf("unexpected BPMDistribution: %+v", libStats.BPMDistribution)
	}

	// --- GetPlayStats ---
	playStats, err := GetPlayStats(dbPath)
	if err != nil {
		t.Fatalf("GetPlayStats failed: %v", err)
	}
	if len(playStats.NeverPlayed) != libStats.NeverPlayed {
		t.Errorf("PlayStats.NeverPlayed (%d) != LibraryStats.NeverPlayed (%d)", len(playStats.NeverPlayed), libStats.NeverPlayed)
	}
	// RecentPlayed must exclude timeLastPlayed='0', '', NULL -> only tracks 4 (1710000000) and 1 (1700000000).
	if len(playStats.RecentPlayed) != 2 {
		t.Fatalf("expected 2 RecentPlayed tracks, got %d: %+v", len(playStats.RecentPlayed), playStats.RecentPlayed)
	}
	if playStats.RecentPlayed[0].ID != 4 || playStats.RecentPlayed[1].ID != 1 {
		t.Errorf("unexpected RecentPlayed order: %+v", playStats.RecentPlayed)
	}
	for _, tr := range playStats.RecentPlayed {
		if tr.PlayCount != 0 {
			t.Errorf("RecentPlayed track %d has PlayCount=%d (must be 0, not playedIndicator)", tr.ID, tr.PlayCount)
		}
	}
	if playStats.RecentPlayed[1].LastPlayed != "2023-11-14 22:13:20" {
		t.Errorf("expected Unix epoch 1700000000 formatted as '2023-11-14 22:13:20', got %q", playStats.RecentPlayed[1].LastPlayed)
	}
	if playStats.RecentPlayed[1].Key != 0 || playStats.RecentPlayed[1].KeyName != "C" {
		t.Errorf("track 1 C major key mismatch: %+v", playStats.RecentPlayed[1])
	}

	// --- GetSyncableTracks ---
	syncable, err := GetSyncableTracks(dbPath)
	if err != nil {
		t.Fatalf("GetSyncableTracks failed: %v", err)
	}
	// Tracks 1 (key=0), 2 (fallback bpm=124), 4 (bpm=185, key=15). Excludes 3 (empty path) and 5 (unavailable).
	if len(syncable) != 3 {
		t.Fatalf("expected 3 syncable tracks, got %d: %+v", len(syncable), syncable)
	}
	bySyncID := map[int]SyncableTrack{}
	for _, s := range syncable {
		bySyncID[s.ID] = s
	}
	t1 := bySyncID[1]
	if t1.Key != 0 || t1.KeyName != "C" || t1.Camelot != "8B" || t1.ID3Key != "C" {
		t.Errorf("syncable track 1 (key=0) wrong: %+v", t1)
	}
	t2 := bySyncID[2]
	if t2.BPM != 124 || t2.Key != -1 || t2.KeyName != "" || t2.Camelot != "" || t2.ID3Key != "" {
		t.Errorf("syncable track 2 (fallback bpm, NULL key) wrong: %+v", t2)
	}
	t4 := bySyncID[4]
	if t4.BPM != 185 || t4.Key != 15 || t4.KeyName != "Bbm" || t4.Camelot != "3A" || t4.ID3Key != "Bbm" {
		t.Errorf("syncable track 4 wrong: %+v", t4)
	}
	wantT4Path := filepath.Clean(filepath.Join(filepath.Dir(filepath.Dir(dbPath)), "..", "Music", "dnb.flac"))
	if t4.Path != wantT4Path {
		t.Errorf("syncable track 4 path = %q, want %q", t4.Path, wantT4Path)
	}
}
