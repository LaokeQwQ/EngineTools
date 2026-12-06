package database

import (
	"database/sql"
	"errors"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"sync"
	"testing"
)

func TestBackupAndRestoreWALReplay(t *testing.T) {
	dbPath := createTestEngineDB(t, "wal-uuid")
	backupDirPath := filepath.Join(t.TempDir(), "Backup %20 #1")
	withTempBackupDir(t, backupDirPath)

	// Open DB in WAL mode and disable auto-checkpoint so writes live only in m.db-wal.
	liveDB, err := sql.Open("sqlite3", sqliteURI(dbPath, "mode=rw&_busy_timeout=5000"))
	if err != nil {
		t.Fatalf("open live db: %v", err)
	}
	if _, err := liveDB.Exec(`PRAGMA journal_mode=WAL; PRAGMA wal_autocheckpoint=0;`); err != nil {
		t.Fatalf("enable WAL: %v", err)
	}
	if _, err := liveDB.Exec(`
		INSERT INTO Track (id, title, artist, path, isAvailable, isAnalyzed, bpmAnalyzed, key)
		VALUES (1, 'WAL Track', 'DJ WAL', '../Music/wal.mp3', 1, 1, 128.0, 0)
	`); err != nil {
		t.Fatalf("insert WAL track: %v", err)
	}

	// Confirm uncheckpointed WAL file exists and has data while liveDB is open.
	walInfo, err := os.Stat(dbPath + "-wal")
	if err != nil || walInfo.Size() == 0 {
		t.Fatalf("expected non-empty WAL file before online backup, err=%v", err)
	}

	// Perform online backup while WAL is active and uncheckpointed.
	backupPath, err := BackupDatabase("wal_snapshot", dbPath)
	if err != nil {
		t.Fatalf("BackupDatabase failed: %v", err)
	}

	// Write a second track after backup so live DB diverges from backup.
	if _, err := liveDB.Exec(`
		INSERT INTO Track (id, title, artist, path, isAvailable, isAnalyzed, bpmAnalyzed, key)
		VALUES (2, 'Post-Backup Track', 'DJ Later', '../Music/later.mp3', 1, 1, 130.0, 1)
	`); err != nil {
		t.Fatalf("insert post-backup track: %v", err)
	}
	if err := liveDB.Close(); err != nil {
		t.Fatalf("close live db: %v", err)
	}

	// Leave stale companion files beside m.db to simulate a hard-killed Engine DJ process.
	if err := os.WriteFile(dbPath+"-wal", []byte("corrupt-stale-wal-bytes"), 0644); err != nil {
		t.Fatalf("write stale wal: %v", err)
	}
	if err := os.WriteFile(dbPath+"-shm", []byte("corrupt-stale-shm-bytes"), 0644); err != nil {
		t.Fatalf("write stale shm: %v", err)
	}
	if err := os.WriteFile(dbPath+"-journal", []byte("corrupt-stale-journal"), 0644); err != nil {
		t.Fatalf("write stale journal: %v", err)
	}

	if err := RestoreDatabase(filepath.Base(backupPath), dbPath); err != nil {
		t.Fatalf("RestoreDatabase failed: %v", err)
	}

	// Stale companion files and rollback file must be cleaned up.
	for _, suffix := range []string{"-wal", "-shm", "-journal", ".restore-bak"} {
		if _, err := os.Stat(dbPath + suffix); !os.IsNotExist(err) {
			t.Errorf("expected %s to be removed after restore, stat err=%v", dbPath+suffix, err)
		}
	}

	// Restored DB must have ONLY Track 1 (from WAL) and pass integrity_check.
	count, err := CountTracks(dbPath)
	if err != nil {
		t.Fatalf("CountTracks after restore failed: %v", err)
	}
	if count != 1 {
		t.Fatalf("expected 1 track after restore (WAL track only), got %d", count)
	}

	report, err := RepairDatabase(dbPath)
	if err != nil {
		t.Fatalf("RepairDatabase after restore failed: %v\n%s", err, report)
	}
}

func TestBackupSanitizationCollisionAndListOrder(t *testing.T) {
	dbPath := createTestEngineDB(t, "backup-list-uuid")
	backupDirPath := t.TempDir()
	withTempBackupDir(t, backupDirPath)

	// Note with control chars, Windows illegal chars, and >64 runes.
	dirtyNote := "\x00\r\n\tbefore/sync:v1*?<>" + strings.Repeat("a", 80) + "..."
	p1, err := BackupDatabase(dirtyNote, dbPath)
	if err != nil {
		t.Fatalf("first backup failed: %v", err)
	}
	base1 := filepath.Base(p1)
	if strings.ContainsAny(base1, "\x00\r\n\t:*?\"<>|") {
		t.Errorf("sanitized backup filename still contains illegal/control chars: %q", base1)
	}
	_, parsedNote, _, _, _ := parseBackupFilename(base1)
	if len([]rune(parsedNote)) > maxBackupNoteLen {
		t.Errorf("sanitized note length %d exceeds max %d", len([]rune(parsedNote)), maxBackupNoteLen)
	}

	// Rapid same-second backups without notes must never collide.
	p2, err := BackupDatabase("", dbPath)
	if err != nil {
		t.Fatalf("second backup failed: %v", err)
	}
	p3, err := BackupDatabase("", dbPath)
	if err != nil {
		t.Fatalf("third backup failed: %v", err)
	}
	if p2 == p3 {
		t.Fatalf("expected unique filenames for rapid backups, both got %q", p2)
	}

	// Add synthetic older and newer backups to verify Date formatting & newest-first order.
	olderPath := filepath.Join(backupDirPath, "m_2025-01-01_08-00-00.db")
	newerPath := filepath.Join(backupDirPath, "m_2099-12-31_23-59-59_pre_gig_set.db")
	if err := CopyFile(dbPath, olderPath); err != nil {
		t.Fatalf("copy older: %v", err)
	}
	if err := CopyFile(dbPath, newerPath); err != nil {
		t.Fatalf("copy newer: %v", err)
	}

	backups, err := ListBackups()
	if err != nil {
		t.Fatalf("ListBackups failed: %v", err)
	}
	if len(backups) != 5 {
		t.Fatalf("expected 5 backups, got %d", len(backups))
	}

	if backups[0].Filename != "m_2099-12-31_23-59-59_pre_gig_set.db" {
		t.Errorf("expected newest backup first, got %q", backups[0].Filename)
	}
	if backups[0].Date != "2099-12-31 23:59:59" || backups[0].Note != "pre_gig_set" {
		t.Errorf("unexpected parsed newest backup: %+v", backups[0])
	}

	last := backups[len(backups)-1]
	if last.Filename != "m_2025-01-01_08-00-00.db" {
		t.Errorf("expected oldest backup last, got %q", last.Filename)
	}
	if last.Date != "2025-01-01 08:00:00" || strings.HasSuffix(last.Date, ".db") {
		t.Errorf("Date must not retain .db suffix, got %q", last.Date)
	}
	if last.Note != "" {
		t.Errorf("expected empty note for older backup, got %q", last.Note)
	}
}

func TestRestoreDatabaseRejectsTraversalSymlinkAndCorrupt(t *testing.T) {
	dbPath := createTestEngineDB(t, "restore-sec-uuid")
	backupDirPath := t.TempDir()
	withTempBackupDir(t, backupDirPath)

	// Insert a marker track to confirm failed restores never overwrite live m.db.
	liveDB, err := sql.Open("sqlite3", sqliteURI(dbPath, "mode=rw"))
	if err != nil {
		t.Fatalf("open live db: %v", err)
	}
	if _, err := liveDB.Exec(`INSERT INTO Track (id, title, isAvailable) VALUES (1, 'Original', 1)`); err != nil {
		t.Fatalf("insert marker: %v", err)
	}
	_ = liveDB.Close()

	// Outside file for traversal / symlink tests
	outsideDB := filepath.Join(t.TempDir(), "outside.db")
	if err := CopyFile(dbPath, outsideDB); err != nil {
		t.Fatalf("copy outside: %v", err)
	}
	symlinkPath := filepath.Join(backupDirPath, "link.db")
	if err := os.Symlink(outsideDB, symlinkPath); err != nil {
		t.Fatalf("create symlink: %v", err)
	}

	// Directory disguised as .db
	dirAsDB := filepath.Join(backupDirPath, "dir.db")
	if err := os.MkdirAll(dirAsDB, 0755); err != nil {
		t.Fatalf("mkdir dir.db: %v", err)
	}

	// Non-SQLite text file
	notSQLite := filepath.Join(backupDirPath, "not_sqlite.db")
	if err := os.WriteFile(notSQLite, []byte("not a sqlite file at all"), 0644); err != nil {
		t.Fatalf("write not_sqlite: %v", err)
	}

	// Corrupt SQLite file (valid 16-byte header, corrupted page payload)
	corruptDB := filepath.Join(backupDirPath, "corrupt.db")
	rawBytes, err := os.ReadFile(dbPath)
	if err != nil {
		t.Fatalf("read db: %v", err)
	}
	corrupted := append([]byte(nil), rawBytes...)
	for i := 100; i < len(corrupted); i++ {
		corrupted[i] ^= 0xFF
	}
	if err := os.WriteFile(corruptDB, corrupted, 0644); err != nil {
		t.Fatalf("write corrupt db: %v", err)
	}

	badInputs := []string{
		"",
		".",
		"..",
		".db",
		"../outside.db",
		`..\outside.db`,
		"sub/m.db",
		"foo:bar.db",
		"C:evil.db",
		"setting.json",
		"link.db",
		"dir.db",
		"not_sqlite.db",
		"corrupt.db",
	}
	for _, name := range badInputs {
		if err := RestoreDatabase(name, dbPath); err == nil {
			t.Errorf("RestoreDatabase(%q) unexpectedly succeeded", name)
		}
	}

	// Verify live m.db is completely untouched.
	count, err := CountTracks(dbPath)
	if err != nil || count != 1 {
		t.Fatalf("live db should remain intact with 1 track, got count=%d err=%v", count, err)
	}
}

func TestRestoreDatabasePreservesCompanionsOnSwapFailure(t *testing.T) {
	dbPath := createTestEngineDB(t, "swap-fail-uuid")
	backupDirPath := t.TempDir()
	withTempBackupDir(t, backupDirPath)

	// Create a valid backup of the initial empty DB.
	backupPath, err := BackupDatabase("clean_backup", dbPath)
	if err != nil {
		t.Fatalf("BackupDatabase failed: %v", err)
	}

	// Mutate live DB and create companion -wal, -shm, and -journal files whose
	// contents MUST survive intact if the final rename over m.db fails.
	liveDB, err := sql.Open("sqlite3", sqliteURI(dbPath, "mode=rw"))
	if err != nil {
		t.Fatalf("open live db: %v", err)
	}
	if _, err := liveDB.Exec(`INSERT INTO Track (id, title, isAvailable) VALUES (1, 'Live Unsaved', 1)`); err != nil {
		t.Fatalf("insert live track: %v", err)
	}
	_ = liveDB.Close()

	wantCompanions := map[string]string{
		"-wal":     "live-uncheckpointed-wal-payload",
		"-shm":     "live-shm-payload",
		"-journal": "live-hot-journal-payload",
	}
	for suffix, content := range wantCompanions {
		if err := os.WriteFile(dbPath+suffix, []byte(content), 0644); err != nil {
			t.Fatalf("write %s: %v", suffix, err)
		}
	}

	origRename := renameFileFunc
	renameFileFunc = func(oldpath, newpath string) error {
		return errors.New("simulated Windows file lock on m.db")
	}
	t.Cleanup(func() { renameFileFunc = origRename })

	if err := RestoreDatabase(filepath.Base(backupPath), dbPath); err == nil {
		t.Fatalf("expected RestoreDatabase to fail when final swap fails")
	}

	// Verify all companion files were rolled back intact and no .restore-bak* leftovers remain.
	for suffix, want := range wantCompanions {
		got, err := os.ReadFile(dbPath + suffix)
		if err != nil {
			t.Fatalf("companion %s was lost on failed restore: %v", suffix, err)
		}
		if string(got) != want {
			t.Errorf("companion %s content = %q, want %q", suffix, string(got), want)
		}
		if _, err := os.Stat(dbPath + ".restore-bak" + suffix); !os.IsNotExist(err) {
			t.Errorf("staged rollback companion %s leftover still exists", dbPath+".restore-bak"+suffix)
		}
	}
	if _, err := os.Stat(dbPath + ".restore-bak"); !os.IsNotExist(err) {
		t.Errorf("rollback file %s leftover still exists", dbPath+".restore-bak")
	}

	// Remove synthetic non-SQLite companion bytes before querying live m.db, and verify live track is intact.
	for suffix := range wantCompanions {
		_ = os.Remove(dbPath + suffix)
	}
	count, err := CountTracks(dbPath)
	if err != nil || count != 1 {
		t.Fatalf("expected live m.db to remain intact with 1 track, got count=%d err=%v", count, err)
	}
}

func TestFindInDriveValidation(t *testing.T) {
	invalidDrives := []string{
		"",
		"C",
		"C:\\",
		"C:/",
		"CD:",
		"1:",
		"::",
		`\\server\share`,
		"../D:",
		"D:foo",
	}
	for _, d := range invalidDrives {
		_, err := FindInDrive(d)
		if err == nil || !strings.Contains(err.Error(), "invalid drive letter") {
			t.Errorf("FindInDrive(%q) = %v, want invalid drive letter error", d, err)
		}
	}
}

func TestFindEngineLibraryDesktopPriorityAndV1Rejection(t *testing.T) {
	ClearLibraryPath()
	t.Cleanup(ClearLibraryPath)

	origListDrives := listDrivesFunc
	listDrivesFunc = func() []string { return nil }
	t.Cleanup(func() { listDrivesFunc = origListDrives })

	// 1. Desktop Database2 (v3) must win over legacy LOCALAPPDATA EnginePrime (v1).
	fakeHome := t.TempDir()
	fakeLocalAppData := t.TempDir()
	t.Setenv("USERPROFILE", fakeHome)
	t.Setenv("HOME", fakeHome)
	t.Setenv("LOCALAPPDATA", fakeLocalAppData)
	t.Setenv("APPDATA", t.TempDir())

	v1Path := filepath.Join(fakeLocalAppData, "EnginePrime", "Database", "m.db")
	createV1EnginePrimeDB(t, v1Path)

	// When only v1 exists, FindEngineLibrary must return a clear unsupported schema error.
	if _, err := FindEngineLibrary(); err == nil || !strings.Contains(err.Error(), "schema version 1") {
		t.Fatalf("expected unsupported schema v1 error, got: %v", err)
	}

	// Now create standard Engine DJ 2.x–5.x desktop DB at %USERPROFILE%\Music\Engine Library\Database2\m.db.
	desktopDBPath := filepath.Join(fakeHome, "Music", "Engine Library", "Database2", "m.db")
	db := createEngineDBAt(t, desktopDBPath, "desktop-v3", 3)
	_ = db.Close()

	found, err := FindEngineLibrary()
	if err != nil {
		t.Fatalf("FindEngineLibrary failed: %v", err)
	}
	if found != filepath.Clean(desktopDBPath) {
		t.Fatalf("FindEngineLibrary() = %q, want %q", found, desktopDBPath)
	}
}

func TestManualPathNoSilentFallbackAndRaceSafety(t *testing.T) {
	t.Cleanup(ClearLibraryPath)

	// Set up a valid auto-detectable desktop DB.
	fakeHome := t.TempDir()
	t.Setenv("USERPROFILE", fakeHome)
	t.Setenv("HOME", fakeHome)
	desktopDB := filepath.Join(fakeHome, "Music", "Engine Library", "Database2", "m.db")
	db := createEngineDBAt(t, desktopDB, "desktop-uuid", 3)
	_ = db.Close()

	// Pin manualPath to a separate USB DB, then simulate USB disconnect.
	usbDB := createTestEngineDB(t, "usb-uuid")
	SetLibraryPath(usbDB)

	resolved, err := ResolveLibrary()
	if err != nil || resolved != usbDB {
		t.Fatalf("ResolveLibrary() = (%q, %v), want (%q, nil)", resolved, err, usbDB)
	}

	if err := os.Remove(usbDB); err != nil {
		t.Fatalf("remove usb db: %v", err)
	}
	if resolved, err := ResolveLibrary(); err == nil {
		t.Fatalf("expected error when pinned manualPath disappears, instead silently fell back to %q", resolved)
	}

	// Concurrent reads/writes under -race.
	var wg sync.WaitGroup
	for i := 0; i < 8; i++ {
		wg.Add(1)
		go func(id int) {
			defer wg.Done()
			for j := 0; j < 50; j++ {
				if (id+j)%3 == 0 {
					SetLibraryPath(desktopDB)
				} else if (id+j)%3 == 1 {
					ClearLibraryPath()
				} else {
					_, _ = ResolveLibrary()
				}
			}
		}(i)
	}
	wg.Wait()
}

func TestRepairDatabaseNoStat1AndErrorReporting(t *testing.T) {
	// 1. Healthy DB: succeeds and must NOT create sqlite_stat1.
	dbPath := createTestEngineDB(t, "repair-ok-uuid")
	report, err := RepairDatabase(dbPath)
	if err != nil {
		t.Fatalf("RepairDatabase on healthy db failed: %v\n%s", err, report)
	}
	if !strings.Contains(report, "Integrity check: OK") || !strings.Contains(report, "Foreign key check: OK") || !strings.Contains(report, "Reindex: completed") {
		t.Errorf("unexpected repair report:\n%s", report)
	}
	if strings.Contains(report, "Analyze") {
		t.Errorf("repair report must not mention ANALYZE:\n%s", report)
	}

	db, err := sql.Open("sqlite3", sqliteURI(dbPath, readOnlyQuery))
	if err != nil {
		t.Fatalf("open db: %v", err)
	}
	var statCount int
	if err := db.QueryRow(`SELECT COUNT(*) FROM sqlite_master WHERE name LIKE 'sqlite_stat%'`).Scan(&statCount); err != nil {
		t.Fatalf("query sqlite_master: %v", err)
	}
	_ = db.Close()
	if statCount != 0 {
		t.Fatalf("RepairDatabase created sqlite_stat table (%d found); must not run ANALYZE", statCount)
	}

	// 2. DB with foreign key violation: must return non-nil error and detail in report.
	fkDBPath := createTestEngineDB(t, "repair-fk-uuid")
	fkDB, err := sql.Open("sqlite3", sqliteURI(fkDBPath, "mode=rw&_foreign_keys=off"))
	if err != nil {
		t.Fatalf("open fk db: %v", err)
	}
	if _, err := fkDB.Exec(`INSERT INTO PerformanceData (trackId, trackData) VALUES (9999, X'DEADBEEF')`); err != nil {
		t.Fatalf("insert orphan PerformanceData: %v", err)
	}
	_ = fkDB.Close()

	fkReport, fkErr := RepairDatabase(fkDBPath)
	if fkErr == nil {
		t.Fatalf("expected error from RepairDatabase on FK violation, got nil\n%s", fkReport)
	}
	if !strings.Contains(fkReport, "Foreign key check: 1 error") {
		t.Errorf("expected FK error count in report:\n%s", fkReport)
	}

	// 3. Corrupt index/B-tree DB: multi-row integrity_check must abort REINDEX and return error.
	corruptPath := createTestEngineDB(t, "repair-corrupt-uuid")
	cDB, err := sql.Open("sqlite3", sqliteURI(corruptPath, "mode=rw"))
	if err != nil {
		t.Fatalf("open corrupt db: %v", err)
	}
	if _, err := cDB.Exec(`
		CREATE INDEX idx_track_title ON Track(title);
		INSERT INTO Track (id, title, isAvailable) VALUES (1, 'Alpha', 1), (2, 'Beta', 1), (3, 'Gamma', 1);
	`); err != nil {
		t.Fatalf("seed corrupt db: %v", err)
	}
	_ = cDB.Close()

	// Corrupt bytes in the table/index pages (well past the 100-byte header) so integrity_check reports errors.
	raw, err := os.ReadFile(corruptPath)
	if err != nil {
		t.Fatalf("read corrupt db: %v", err)
	}
	// Replace occurrences of "Alpha" in index/table pages without breaking the header.
	idx := strings.Index(string(raw), "Alpha")
	if idx <= 100 {
		t.Fatalf("could not locate payload page offset for corruption test")
	}
	// Modify only one copy (table vs index) to produce a genuine SQLite index mismatch integrity_check error!
	raw[idx] = 'Z'
	if err := os.WriteFile(corruptPath, raw, 0644); err != nil {
		t.Fatalf("write corrupted db: %v", err)
	}

	cReport, cErr := RepairDatabase(corruptPath)
	if cErr == nil {
		t.Fatalf("expected RepairDatabase to fail on corrupted index mismatch, report:\n%s", cReport)
	}
	if !strings.Contains(cReport, "Reindex skipped") {
		t.Errorf("expected REINDEX to be aborted on integrity failure, report:\n%s", cReport)
	}
}

func TestOptimizeCountTracksAndDirectoryRejection(t *testing.T) {
	dbPath := createTestEngineDB(t, "opt-uuid")
	if err := OptimizeDatabase(dbPath); err != nil {
		t.Fatalf("OptimizeDatabase failed: %v", err)
	}

	// Non-existent m.db must fail (never SQLITE_OPEN_CREATE an empty file).
	missingPath := filepath.Join(t.TempDir(), "Engine Library", "Database2", "m.db")
	if err := OptimizeDatabase(missingPath); err == nil {
		t.Fatalf("OptimizeDatabase on missing path should fail")
	}
	if _, err := os.Stat(missingPath); !os.IsNotExist(err) {
		t.Fatalf("OptimizeDatabase must not create missing m.db")
	}

	// Directory named m.db must be rejected.
	dirNamedMDB := filepath.Join(t.TempDir(), "m.db")
	if err := os.MkdirAll(dirNamedMDB, 0755); err != nil {
		t.Fatalf("mkdir m.db: %v", err)
	}
	if _, err := CountTracks(dirNamedMDB); err == nil {
		t.Fatalf("CountTracks should reject directory named m.db")
	}

	// V1 DB must be rejected with error by CountTracks (not silently return 0).
	v1Path := filepath.Join(t.TempDir(), "m.db")
	createV1EnginePrimeDB(t, v1Path)
	if _, err := CountTracks(v1Path); err == nil {
		t.Fatalf("CountTracks should return error on v1 schema")
	}
}

func TestResolveTrackPath(t *testing.T) {
	tests := []struct {
		name      string
		dbPath    string
		trackPath string
		want      string
	}{
		{
			name:      "empty track path",
			dbPath:    `E:\Engine Library\Database2\m.db`,
			trackPath: "",
			want:      "",
		},
		{
			name:      "windows parent-relative with forward slashes",
			dbPath:    `E:\Engine Library\Database2\m.db`,
			trackPath: `../Music/House/song.mp3`,
			want:      `E:\Music\House\song.mp3`,
		},
		{
			name:      "windows parent-relative with backslashes",
			dbPath:    `E:\Engine Library\Database2\m.db`,
			trackPath: `..\Music\House\song.mp3`,
			want:      `E:\Music\House\song.mp3`,
		},
		{
			name:      "windows root-relative forward slash",
			dbPath:    `E:\Engine Library\Database2\m.db`,
			trackPath: `/Music/song.mp3`,
			want:      `E:\Music\song.mp3`,
		},
		{
			name:      "windows root-relative backslash",
			dbPath:    `E:\Engine Library\Database2\m.db`,
			trackPath: `\Music\song.mp3`,
			want:      `E:\Music\song.mp3`,
		},
		{
			name:      "windows absolute forward slashes",
			dbPath:    `E:\Engine Library\Database2\m.db`,
			trackPath: `D:/Audio/Tracks/a.mp3`,
			want:      `D:\Audio\Tracks\a.mp3`,
		},
		{
			name:      "windows drive-relative different drive",
			dbPath:    `E:\Engine Library\Database2\m.db`,
			trackPath: `D:Music/song.mp3`,
			want:      `D:\Music\song.mp3`,
		},
		{
			name:      "windows drive-relative same drive with parent traversal",
			dbPath:    `E:\Engine Library\Database2\m.db`,
			trackPath: `E:../Music/song.mp3`,
			want:      `E:\Music\song.mp3`,
		},
		{
			name:      "windows UNC root-relative",
			dbPath:    `\\nas\djshare\Engine Library\Database2\m.db`,
			trackPath: `/Music/song.mp3`,
			want:      `\\nas\djshare\Music\song.mp3`,
		},
		{
			name:      "windows UNC absolute track",
			dbPath:    `E:\Engine Library\Database2\m.db`,
			trackPath: `\\nas\djshare\Music\song.mp3`,
			want:      `\\nas\djshare\Music\song.mp3`,
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			if got := ResolveTrackPath(tc.dbPath, tc.trackPath); got != tc.want {
				t.Errorf("ResolveTrackPath(%q, %q) = %q, want %q", tc.dbPath, tc.trackPath, got, tc.want)
			}
		})
	}

	t.Run("posix relative path", func(t *testing.T) {
		if runtime.GOOS == "windows" {
			t.Skip("POSIX-only path resolution")
		}
		got := ResolveTrackPath(`/tmp/usb/Engine Library/Database2/m.db`, `../Music/song.mp3`)
		want := `/tmp/usb/Music/song.mp3`
		if got != want {
			t.Errorf("ResolveTrackPath = %q, want %q", got, want)
		}
	})
}

func TestSqliteURI(t *testing.T) {
	tests := []struct {
		path  string
		query string
		want  string
	}{
		{
			path:  `/tmp/DJ%20Set #1?/m.db`,
			query: readOnlyQuery,
			want:  `file:/tmp/DJ%2520Set %231%3F/m.db?` + readOnlyQuery,
		},
		{
			path:  `\\server\share\Engine Library\Database2\m.db`,
			query: readOnlyQuery,
			want:  `file:////server/share/Engine Library/Database2/m.db?` + readOnlyQuery,
		},
		{
			path:  `//server/share/DJ%20#1/m.db`,
			query: readWriteQuery,
			want:  `file:////server/share/DJ%2520%231/m.db?` + readWriteQuery,
		},
	}

	for _, tc := range tests {
		if got := sqliteURI(tc.path, tc.query); got != tc.want {
			t.Errorf("sqliteURI(%q, %q) = %q, want %q", tc.path, tc.query, got, tc.want)
		}
	}
}
