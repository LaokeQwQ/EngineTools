package database

import (
	"EngineTools/internal/storage"
	"bytes"
	"database/sql"
	"errors"
	"fmt"
	"io"
	"os"
	"path"
	"path/filepath"
	"runtime"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"

	_ "github.com/mattn/go-sqlite3"
)

const (
	sqliteHeaderMagic = "SQLite format 3\x00"
	readOnlyQuery     = "mode=ro&_busy_timeout=5000"
	readWriteQuery    = "mode=rw&_busy_timeout=5000"
	maxBackupNoteLen  = 64
)

// dbRelPaths are the standard relative locations of m.db on an external drive,
// with Engine DJ 2.x–5.x Database2 checked before legacy Engine Prime Database.
var dbRelPaths = []string{
	filepath.Join("Engine Library", "Database2", "m.db"),
	filepath.Join("Engine Library", "Database", "m.db"),
}

// manualPath holds a user-selected library path. When set, it takes strict
// priority over auto-detection and never silently falls back to another drive
// if the selected library becomes unavailable.
var (
	manualPathMu sync.RWMutex
	manualPath   string

	backupMu       sync.Mutex
	backupDirFunc  = defaultBackupDir
	listDrivesFunc = listMountedDrives
	renameFileFunc = os.Rename
)

// SetLibraryPath pins the active library to a specific m.db path.
func SetLibraryPath(p string) {
	manualPathMu.Lock()
	if strings.TrimSpace(p) == "" {
		manualPath = ""
	} else {
		manualPath = filepath.Clean(p)
	}
	manualPathMu.Unlock()
}

// ClearLibraryPath drops the manual selection and returns to auto-detection.
func ClearLibraryPath() {
	manualPathMu.Lock()
	manualPath = ""
	manualPathMu.Unlock()
}

func isASCIIAlpha(b byte) bool {
	return (b >= 'A' && b <= 'Z') || (b >= 'a' && b <= 'z')
}

func isValidDriveLetter(drive string) bool {
	return len(drive) == 2 && isASCIIAlpha(drive[0]) && drive[1] == ':'
}

func hasDrivePrefix(p string) bool {
	return len(p) >= 2 && isASCIIAlpha(p[0]) && p[1] == ':'
}

func isUNCPath(p string) bool {
	return len(p) >= 2 && ((p[0] == '\\' && p[1] == '\\') || (p[0] == '/' && p[1] == '/'))
}

func isFullWindowsAbs(p string) bool {
	if isUNCPath(p) {
		return true
	}
	return hasDrivePrefix(p) && len(p) >= 3 && (p[2] == '\\' || p[2] == '/')
}

func isDriveRelative(p string) bool {
	return hasDrivePrefix(p) && (len(p) == 2 || (p[2] != '\\' && p[2] != '/'))
}

// winVolumeName extracts a Windows drive ("E:") or UNC share ("\\server\share")
// prefix from p regardless of host OS.
func winVolumeName(p string) string {
	if hasDrivePrefix(p) {
		return strings.ToUpper(p[:1]) + ":"
	}
	if isUNCPath(p) {
		norm := strings.ReplaceAll(p, "/", `\`)
		rest := strings.TrimPrefix(norm, `\\`)
		parts := strings.SplitN(rest, `\`, 3)
		if len(parts) >= 2 && parts[0] != "" && parts[1] != "" {
			return `\\` + parts[0] + `\` + parts[1]
		}
	}
	return ""
}

// winClean normalizes a Windows path (drive-letter or UNC) using backslashes
// consistently on both Windows and non-Windows hosts.
func winClean(p string) string {
	vol := winVolumeName(p)
	if vol == "" {
		norm := strings.ReplaceAll(p, `\`, `/`)
		cleaned := path.Clean(norm)
		return strings.ReplaceAll(cleaned, `/`, `\`)
	}
	rest := p[len(vol):]
	rest = strings.ReplaceAll(rest, `\`, `/`)
	if rest == "" {
		return vol + `\`
	}
	cleaned := path.Clean(rest)
	if cleaned == "." {
		return vol + `\`
	}
	if !strings.HasPrefix(cleaned, "/") {
		cleaned = "/" + cleaned
	}
	return vol + strings.ReplaceAll(cleaned, `/`, `\`)
}

// winDir returns the parent directory of a Windows path.
func winDir(p string) string {
	vol := winVolumeName(p)
	if vol == "" {
		norm := strings.ReplaceAll(p, `\`, `/`)
		return strings.ReplaceAll(path.Dir(norm), `/`, `\`)
	}
	rest := strings.ReplaceAll(p[len(vol):], `\`, `/`)
	dir := path.Dir(rest)
	if dir == "." || dir == "/" {
		return vol + `\`
	}
	if !strings.HasPrefix(dir, "/") {
		dir = "/" + dir
	}
	return vol + strings.ReplaceAll(dir, `/`, `\`)
}

// ResolveTrackPath converts a possibly-relative track path from the Engine DJ
// database to an absolute file-system path.
//
// Engine DJ stores track paths relative to the Engine Library directory, so
// "../Music/song.mp3" stored in a DB at "E:\Engine Library\Database2\m.db"
// resolves to "E:\Music\song.mp3".
// Absolute paths, root-relative paths ("/Music/...", "\Music\..."), and
// drive-relative paths ("D:Music/...") are all normalized cleanly.
func ResolveTrackPath(dbFilePath, trackPath string) string {
	if trackPath == "" {
		return ""
	}

	windowsMode := runtime.GOOS == "windows" ||
		hasDrivePrefix(dbFilePath) || isUNCPath(dbFilePath) ||
		hasDrivePrefix(trackPath) || isUNCPath(trackPath)

	if windowsMode {
		// 1. Full Windows absolute path (e.g. "D:\Music\a.mp3", "D:/Music/a.mp3", "\\server\share\a.mp3")
		if isFullWindowsAbs(trackPath) {
			return winClean(trackPath)
		}

		// 2. Drive-relative path (e.g. "D:Music/a.mp3" or "E:../Music/a.mp3")
		if isDriveRelative(trackPath) {
			trackVol := strings.ToUpper(trackPath[:1]) + ":"
			rel := strings.ReplaceAll(trackPath[2:], `\`, `/`)
			dbVol := winVolumeName(dbFilePath)
			if dbVol != "" && strings.EqualFold(trackVol, dbVol) &&
				(rel == "." || rel == ".." || strings.HasPrefix(rel, "./") || strings.HasPrefix(rel, "../")) {
				engineLibraryDir := winDir(winDir(dbFilePath))
				baseRest := strings.ReplaceAll(engineLibraryDir[len(dbVol):], `\`, `/`)
				return winClean(dbVol + path.Join(baseRest, rel))
			}
			return winClean(trackVol + "/" + strings.TrimLeft(rel, "/"))
		}

		// 3. Root-relative path (e.g. "/Music/song.mp3" or "\Music\song.mp3")
		if trackPath[0] == '/' || trackPath[0] == '\\' {
			vol := winVolumeName(dbFilePath)
			if vol == "" && runtime.GOOS == "windows" {
				vol = filepath.VolumeName(dbFilePath)
			}
			if vol != "" {
				return winClean(vol + "/" + strings.TrimLeft(strings.ReplaceAll(trackPath, `\`, `/`), "/"))
			}
			return winClean(trackPath)
		}

		// 4. Relative path anchored to Engine Library dir ("E:\Engine Library\Database2\m.db" -> "E:\Engine Library")
		engineLibraryDir := winDir(winDir(dbFilePath))
		vol := winVolumeName(engineLibraryDir)
		rel := strings.ReplaceAll(trackPath, `\`, `/`)
		if vol != "" {
			baseRest := strings.ReplaceAll(engineLibraryDir[len(vol):], `\`, `/`)
			return winClean(vol + path.Join(baseRest, rel))
		}
		return winClean(path.Join(strings.ReplaceAll(engineLibraryDir, `\`, `/`), rel))
	}

	// POSIX path mode (used on Linux/macOS with POSIX fixture paths)
	normTrack := strings.ReplaceAll(trackPath, `\`, `/`)
	if filepath.IsAbs(normTrack) {
		return filepath.Clean(normTrack)
	}
	engineLibraryDir := filepath.Dir(filepath.Dir(dbFilePath))
	return filepath.Clean(filepath.Join(engineLibraryDir, normTrack))
}

// ResolveLibrary returns the active library path: the manual selection if set
// (returning an explicit error if that selected library is unavailable rather
// than silently falling back to another drive), or auto-detection otherwise.
func ResolveLibrary() (string, error) {
	manualPathMu.RLock()
	p := manualPath
	manualPathMu.RUnlock()

	if p != "" {
		info, err := os.Stat(p)
		if err != nil {
			return "", fmt.Errorf("selected library unavailable: %s: %w", p, err)
		}
		if info.IsDir() {
			return "", fmt.Errorf("selected library path is a directory: %s", p)
		}
		return p, nil
	}
	return FindEngineLibrary()
}

// validateSchema verifies that db conforms to Engine DJ 2.x–5.x schema
// (Information.schemaVersionMajor >= 2), rejecting obsolete Engine Prime v1
// databases with a clear error instead of failing later on missing columns.
func validateSchema(db *sql.DB) error {
	var major int
	err := db.QueryRow(`SELECT schemaVersionMajor FROM Information LIMIT 1`).Scan(&major)
	if err != nil {
		return fmt.Errorf("invalid or unsupported Engine DJ database schema (missing Information.schemaVersionMajor): %w", err)
	}
	if major < 2 {
		return fmt.Errorf("unsupported Engine DJ database schema version %d (Engine Prime v1 is not supported; Engine DJ 2.x or newer required)", major)
	}
	return nil
}

func validateSchemaFile(dbPath string) error {
	db, err := sql.Open("sqlite3", sqliteURI(dbPath, readOnlyQuery))
	if err != nil {
		return fmt.Errorf("failed to open database: %w", err)
	}
	defer db.Close()
	return validateSchema(db)
}

func openReadOnly(dbPath string) (*sql.DB, error) {
	db, err := sql.Open("sqlite3", sqliteURI(dbPath, readOnlyQuery))
	if err != nil {
		return nil, fmt.Errorf("failed to open database: %w", err)
	}
	if err := validateSchema(db); err != nil {
		_ = db.Close()
		return nil, err
	}
	return db, nil
}

func openReadWrite(dbPath, extraQuery string) (*sql.DB, error) {
	query := readWriteQuery
	if extraQuery != "" {
		query += "&" + extraQuery
	}
	db, err := sql.Open("sqlite3", sqliteURI(dbPath, query))
	if err != nil {
		return nil, fmt.Errorf("failed to open database: %w", err)
	}
	if err := validateSchema(db); err != nil {
		_ = db.Close()
		return nil, err
	}
	return db, nil
}

func isRegularDBFile(p string) bool {
	info, err := os.Stat(p)
	return err == nil && !info.IsDir()
}

// FindEngineLibrary locates the Engine Library m.db.
// It prioritizes Engine DJ 2.x–5.x desktop libraries under the user's Music
// folder ("%USERPROFILE%\Music\Engine Library\Database2\m.db"), then scans
// mounted fixed/removable drives for "Engine Library\Database2\m.db", and only
// checks legacy Engine Prime 1.x paths last (returning a clear unsupported
// schema error if only an obsolete v1 library is present).
func FindEngineLibrary() (string, error) {
	var firstSchemaErr error
	tryCandidate := func(c string) (string, bool) {
		if !isRegularDBFile(c) {
			return "", false
		}
		if err := validateSchemaFile(c); err != nil {
			if firstSchemaErr == nil {
				firstSchemaErr = fmt.Errorf("%s: %w", c, err)
			}
			return "", false
		}
		return filepath.Clean(c), true
	}

	// 1. Standard Engine DJ 2.x–5.x desktop library location(s)
	modernRel := filepath.Join("Engine Library", "Database2", "m.db")
	for _, musicDir := range desktopMusicDirs() {
		if found, ok := tryCandidate(filepath.Join(musicDir, modernRel)); ok {
			return found, nil
		}
	}

	// 2. Mounted fixed and removable drives — Engine DJ 2.x–5.x Database2 first
	drives := listDrivesFunc()
	for _, drive := range drives {
		if !isValidDriveLetter(drive) {
			continue
		}
		candidate := filepath.Join(strings.ToUpper(drive)+string(filepath.Separator), modernRel)
		if found, ok := tryCandidate(candidate); ok {
			return found, nil
		}
	}

	// 3. Legacy Engine Prime locations (checked last; rejected if schema < 2)
	var legacyCandidates []string
	if localAppData := os.Getenv("LOCALAPPDATA"); localAppData != "" {
		legacyCandidates = append(legacyCandidates, filepath.Join(localAppData, "EnginePrime", "Database", "m.db"))
	}
	if appData := os.Getenv("APPDATA"); appData != "" {
		legacyCandidates = append(legacyCandidates, filepath.Join(appData, "EnginePrime", "Database", "m.db"))
	}
	legacyRel := filepath.Join("Engine Library", "Database", "m.db")
	for _, drive := range drives {
		if !isValidDriveLetter(drive) {
			continue
		}
		legacyCandidates = append(legacyCandidates, filepath.Join(strings.ToUpper(drive)+string(filepath.Separator), legacyRel))
	}
	for _, c := range legacyCandidates {
		if found, ok := tryCandidate(c); ok {
			return found, nil
		}
	}

	if firstSchemaErr != nil {
		return "", firstSchemaErr
	}
	return "", fmt.Errorf("Engine Library not found")
}

// FindInDrive locates m.db specifically on the given drive letter (e.g. "D:").
// Returns the full path to m.db if found and schema-compatible, otherwise an error.
func FindInDrive(drive string) (string, error) {
	if !isValidDriveLetter(drive) {
		return "", fmt.Errorf("invalid drive letter: %q", drive)
	}
	normalized := strings.ToUpper(drive)
	root := normalized + string(filepath.Separator)

	var firstSchemaErr error
	for _, rel := range dbRelPaths {
		candidate := filepath.Join(root, rel)
		if !isRegularDBFile(candidate) {
			continue
		}
		if err := validateSchemaFile(candidate); err != nil {
			if firstSchemaErr == nil {
				firstSchemaErr = fmt.Errorf("%s: %w", candidate, err)
			}
			continue
		}
		return filepath.Clean(candidate), nil
	}
	if firstSchemaErr != nil {
		return "", firstSchemaErr
	}
	return "", fmt.Errorf("Engine Library not found on drive %s", normalized)
}

// ListDrives returns mounted local fixed and removable drive letters (e.g. "C:", "D:").
func ListDrives() []string {
	drives := listDrivesFunc()
	if drives == nil {
		return []string{}
	}
	return drives
}

type BackupInfo struct {
	Filename string `json:"filename"`
	Date     string `json:"date"`
	Size     int64  `json:"size"`
	Note     string `json:"note"`
}

func defaultBackupDir() (string, error) {
	dir := storage.Path("Backup", "Database")
	if err := os.MkdirAll(dir, 0755); err != nil {
		return "", fmt.Errorf("failed to create backup directory: %w", err)
	}
	return dir, nil
}

func backupDir() (string, error) {
	return backupDirFunc()
}

// CopyFile copies src to dst atomically using a temporary file in dst's
// directory, calling Sync() and checking Close() before os.Rename.
func CopyFile(src, dst string) error {
	srcFile, err := os.Open(src)
	if err != nil {
		return err
	}
	defer srcFile.Close()

	dstDir := filepath.Dir(dst)
	tmpFile, err := os.CreateTemp(dstDir, ".copy-*.tmp")
	if err != nil {
		return err
	}
	tmpPath := tmpFile.Name()
	committed := false
	defer func() {
		if !committed {
			_ = os.Remove(tmpPath)
		}
	}()

	if _, err := io.Copy(tmpFile, srcFile); err != nil {
		_ = tmpFile.Close()
		return err
	}
	if err := tmpFile.Sync(); err != nil {
		_ = tmpFile.Close()
		return err
	}
	if err := tmpFile.Close(); err != nil {
		return err
	}
	if err := os.Rename(tmpPath, dst); err != nil {
		return err
	}
	committed = true
	return nil
}

func sanitizeBackupNote(note string) string {
	note = strings.TrimSpace(note)
	if note == "" {
		return ""
	}
	var b strings.Builder
	count := 0
	for _, r := range note {
		// Strip ASCII control characters (< 0x20) and DEL (0x7F).
		if r < 0x20 || r == 0x7F {
			continue
		}
		switch r {
		case '/', '\\', ':', '*', '?', '"', '<', '>', '|':
			r = '_'
		}
		b.WriteRune(r)
		count++
		if count >= maxBackupNoteLen {
			break
		}
	}
	return strings.TrimRight(strings.TrimSpace(b.String()), ".")
}

// sqliteOnlineBackup creates a standalone, transactionally consistent,
// WAL-replayed SQLite copy of srcPath at dstPath using VACUUM INTO, then
// fsyncs dstPath before returning.
func sqliteOnlineBackup(srcPath, dstPath string) error {
	runVacuumInto := func(query string) error {
		db, err := sql.Open("sqlite3", sqliteURI(srcPath, query))
		if err != nil {
			return err
		}
		_, execErr := db.Exec(`VACUUM INTO ?`, dstPath)
		closeErr := db.Close()
		if execErr != nil {
			return execErr
		}
		return closeErr
	}

	// Prefer read-only so backing up a live Engine DJ DB never takes a write lock.
	// If the source has an uncheckpointed WAL without -shm or a hot rollback
	// journal that requires recovery, fall back once to mode=rw.
	if err := runVacuumInto(readOnlyQuery); err != nil {
		_ = os.Remove(dstPath)
		if rwErr := runVacuumInto(readWriteQuery); rwErr != nil {
			_ = os.Remove(dstPath)
			return fmt.Errorf("online backup failed: %w", rwErr)
		}
	}

	f, err := os.OpenFile(dstPath, os.O_RDWR, 0)
	if err != nil {
		return fmt.Errorf("failed to open backup for sync: %w", err)
	}
	if err := f.Sync(); err != nil {
		_ = f.Close()
		return fmt.Errorf("failed to sync backup file: %w", err)
	}
	if err := f.Close(); err != nil {
		return fmt.Errorf("failed to close backup file: %w", err)
	}
	return nil
}

// BackupDatabase creates an online SQLite backup of the target (or active)
// Engine Library into the backup directory.
func BackupDatabase(note string, target ...string) (string, error) {
	dbPath, err := resolveOperationLibrary(target)
	if err != nil {
		return "", fmt.Errorf("no Engine Library found: %w", err)
	}

	dir, err := backupDir()
	if err != nil {
		return "", err
	}

	safeNote := sanitizeBackupNote(note)

	tmpDir, err := os.MkdirTemp(dir, ".backup-*")
	if err != nil {
		return "", fmt.Errorf("failed to create temporary backup directory: %w", err)
	}
	defer os.RemoveAll(tmpDir)

	tmpPath := filepath.Join(tmpDir, "backup.db")
	if err := sqliteOnlineBackup(dbPath, tmpPath); err != nil {
		return "", fmt.Errorf("backup failed: %w", err)
	}

	backupMu.Lock()
	defer backupMu.Unlock()

	now := time.Now()
	timestamp := now.Format("2006-01-02_15-04-05")
	formatName := func(ts string) string {
		if safeNote != "" {
			return fmt.Sprintf("m_%s_%s.db", ts, safeNote)
		}
		return fmt.Sprintf("m_%s.db", ts)
	}

	backupPath := filepath.Join(dir, formatName(timestamp))
	if _, statErr := os.Lstat(backupPath); statErr == nil || !os.IsNotExist(statErr) {
		found := false
		for seq := 1; seq <= 9999; seq++ {
			candidate := filepath.Join(dir, formatName(fmt.Sprintf("%s.%03d", timestamp, seq)))
			if _, err := os.Lstat(candidate); os.IsNotExist(err) {
				backupPath = candidate
				found = true
				break
			}
		}
		if !found {
			return "", fmt.Errorf("backup failed: could not allocate unique backup filename")
		}
	}

	if err := os.Rename(tmpPath, backupPath); err != nil {
		return "", fmt.Errorf("backup failed: %w", err)
	}

	return backupPath, nil
}

type backupSortEntry struct {
	info      BackupInfo
	parsedTS  time.Time
	hasParsed bool
	seq       int
	modTime   time.Time
}

func parseBackupFilename(name string) (dateStr, note string, parsedTS time.Time, seq int, ok bool) {
	base := name
	if strings.EqualFold(filepath.Ext(base), ".db") {
		base = base[:len(base)-3]
	}
	parts := strings.SplitN(base, "_", 4)
	if len(parts) < 3 {
		return "", "", time.Time{}, 0, false
	}

	timePart := parts[2]
	if dot := strings.IndexByte(timePart, '.'); dot >= 0 {
		if n, err := strconv.Atoi(timePart[dot+1:]); err == nil {
			seq = n
		}
		timePart = timePart[:dot]
	}

	formattedTime := strings.ReplaceAll(timePart, "-", ":")
	dateStr = parts[1] + " " + formattedTime
	if len(parts) == 4 {
		note = parts[3]
	}

	if ts, err := time.Parse("2006-01-02 15:04:05", dateStr); err == nil {
		parsedTS = ts
		ok = true
	}
	return dateStr, note, parsedTS, seq, ok
}

// ListBackups returns all database backups sorted newest first.
func ListBackups() ([]BackupInfo, error) {
	dir, err := backupDir()
	if err != nil {
		return nil, err
	}

	entries, err := os.ReadDir(dir)
	if err != nil {
		return nil, err
	}

	var items []backupSortEntry
	for _, entry := range entries {
		name := entry.Name()
		if entry.IsDir() || strings.HasPrefix(name, ".") || !strings.EqualFold(filepath.Ext(name), ".db") {
			continue
		}

		info, err := entry.Info()
		if err != nil {
			continue
		}

		dateStr, note, parsedTS, seq, hasParsed := parseBackupFilename(name)
		items = append(items, backupSortEntry{
			info: BackupInfo{
				Filename: name,
				Date:     dateStr,
				Size:     info.Size(),
				Note:     note,
			},
			parsedTS:  parsedTS,
			hasParsed: hasParsed,
			seq:       seq,
			modTime:   info.ModTime(),
		})
	}

	sort.Slice(items, func(i, j int) bool {
		a, b := items[i], items[j]
		if a.hasParsed && b.hasParsed {
			if !a.parsedTS.Equal(b.parsedTS) {
				return a.parsedTS.After(b.parsedTS)
			}
			if a.seq != b.seq {
				return a.seq > b.seq
			}
		} else if a.hasParsed != b.hasParsed {
			return a.hasParsed
		}
		if !a.modTime.Equal(b.modTime) {
			return a.modTime.After(b.modTime)
		}
		return a.info.Filename > b.info.Filename
	})

	backups := make([]BackupInfo, 0, len(items))
	for _, item := range items {
		backups = append(backups, item.info)
	}
	return backups, nil
}

func validateBackupFile(backupPath string) error {
	f, err := os.Open(backupPath)
	if err != nil {
		return fmt.Errorf("failed to open backup file: %w", err)
	}
	header := make([]byte, len(sqliteHeaderMagic))
	_, readErr := io.ReadFull(f, header)
	closeErr := f.Close()
	if readErr != nil {
		return fmt.Errorf("invalid backup file (truncated or unreadable header): %w", readErr)
	}
	if closeErr != nil {
		return fmt.Errorf("failed to close backup file: %w", closeErr)
	}
	if !bytes.Equal(header, []byte(sqliteHeaderMagic)) {
		return fmt.Errorf("invalid backup file: not a SQLite database")
	}

	db, err := sql.Open("sqlite3", sqliteURI(backupPath, readOnlyQuery))
	if err != nil {
		return fmt.Errorf("failed to open backup database: %w", err)
	}
	defer db.Close()

	rows, err := db.Query("PRAGMA quick_check")
	if err != nil {
		return fmt.Errorf("backup integrity check failed: %w", err)
	}
	defer rows.Close()

	var results []string
	for rows.Next() {
		var msg string
		if err := rows.Scan(&msg); err != nil {
			return fmt.Errorf("backup integrity check scan failed: %w", err)
		}
		results = append(results, msg)
	}
	if err := rows.Err(); err != nil {
		return fmt.Errorf("backup integrity check iteration failed: %w", err)
	}
	if len(results) != 1 || results[0] != "ok" {
		return fmt.Errorf("backup failed integrity check: %s", strings.Join(results, "; "))
	}
	return nil
}

func validateBackupPath(dir, backupFilename string) (string, error) {
	if backupFilename == "" || backupFilename == "." || backupFilename == ".." {
		return "", fmt.Errorf("invalid backup filename: %q", backupFilename)
	}
	if strings.ContainsAny(backupFilename, `/\:`) || filepath.Base(backupFilename) != backupFilename {
		return "", fmt.Errorf("invalid backup filename (path separators or drive/ADS colon not allowed): %q", backupFilename)
	}
	if !strings.EqualFold(filepath.Ext(backupFilename), ".db") || len(backupFilename) <= 3 {
		return "", fmt.Errorf("invalid backup filename (must end with .db): %q", backupFilename)
	}

	cleanDir := filepath.Clean(dir)
	backupPath := filepath.Join(cleanDir, backupFilename)
	rel, err := filepath.Rel(cleanDir, backupPath)
	if err != nil || rel == "." || rel == ".." || strings.HasPrefix(rel, ".."+string(filepath.Separator)) || filepath.IsAbs(rel) {
		return "", fmt.Errorf("invalid backup path outside backup directory: %q", backupFilename)
	}

	info, err := os.Lstat(backupPath)
	if err != nil {
		return "", fmt.Errorf("backup file not found: %w", err)
	}
	if info.IsDir() || info.Mode()&os.ModeSymlink != 0 || !info.Mode().IsRegular() {
		return "", fmt.Errorf("invalid backup file (must be a regular file): %q", backupFilename)
	}
	reparse, err := isReparsePoint(backupPath)
	if err != nil {
		return "", fmt.Errorf("failed to inspect backup file attributes: %w", err)
	}
	if reparse {
		return "", fmt.Errorf("invalid backup file (symlinks/reparse points are not allowed): %q", backupFilename)
	}

	return backupPath, nil
}

// RestoreDatabase validates a backup file and atomically restores it over the
// target (or active) Engine Library, staging SQLite WAL/SHM/journal companion
// files aside with full rollback if replacement fails.
func RestoreDatabase(backupFilename string, target ...string) error {
	dbPath, err := resolveOperationLibrary(target)
	if err != nil {
		return fmt.Errorf("no Engine Library found: %w", err)
	}

	dir, err := backupDir()
	if err != nil {
		return err
	}

	backupPath, err := validateBackupPath(dir, backupFilename)
	if err != nil {
		return err
	}

	if err := validateBackupFile(backupPath); err != nil {
		return err
	}

	dbDir := filepath.Dir(dbPath)
	tmpFile, err := os.CreateTemp(dbDir, ".restore-*.tmp")
	if err != nil {
		return fmt.Errorf("restore failed to create temp file: %w", err)
	}
	tmpPath := tmpFile.Name()
	tmpClosed := false
	cleanupTmp := func() {
		if !tmpClosed {
			_ = tmpFile.Close()
			tmpClosed = true
		}
		_ = os.Remove(tmpPath)
	}

	srcFile, err := os.Open(backupPath)
	if err != nil {
		cleanupTmp()
		return fmt.Errorf("restore failed to open backup: %w", err)
	}
	_, copyErr := io.Copy(tmpFile, srcFile)
	srcCloseErr := srcFile.Close()
	if copyErr != nil {
		cleanupTmp()
		return fmt.Errorf("restore failed while copying backup: %w", copyErr)
	}
	if srcCloseErr != nil {
		cleanupTmp()
		return fmt.Errorf("restore failed while closing backup: %w", srcCloseErr)
	}
	if err := tmpFile.Sync(); err != nil {
		cleanupTmp()
		return fmt.Errorf("restore failed to sync temp file: %w", err)
	}
	if err := tmpFile.Close(); err != nil {
		tmpClosed = true
		_ = os.Remove(tmpPath)
		return fmt.Errorf("restore failed to close temp file: %w", err)
	}
	tmpClosed = true

	// Create pre-restore rollback copy before touching live database or companion files.
	rollbackPath := dbPath + ".restore-bak"
	if err := CopyFile(dbPath, rollbackPath); err != nil {
		_ = os.Remove(tmpPath)
		return fmt.Errorf("restore failed to create rollback copy: %w", err)
	}

	// Stage existing SQLite companion files aside instead of deleting upfront, so
	// uncheckpointed WAL frames or hot journals are restored intact if the swap fails.
	var stagedCompanions []string
	restoreStagedCompanions := func() []error {
		var errs []error
		for i := len(stagedCompanions) - 1; i >= 0; i-- {
			suffix := stagedCompanions[i]
			if rbErr := os.Rename(rollbackPath+suffix, dbPath+suffix); rbErr != nil {
				errs = append(errs, fmt.Errorf("restore companion %s rollback failed (preserved at %s): %w", suffix, rollbackPath+suffix, rbErr))
			}
		}
		return errs
	}

	for _, suffix := range []string{"-wal", "-shm", "-journal"} {
		srcCompanion := dbPath + suffix
		dstCompanion := rollbackPath + suffix
		if _, statErr := os.Lstat(srcCompanion); os.IsNotExist(statErr) {
			continue
		}
		_ = os.Remove(dstCompanion)
		if err := os.Rename(srcCompanion, dstCompanion); err != nil {
			if os.IsNotExist(err) {
				continue
			}
			_ = os.Remove(tmpPath)
			_ = os.Remove(rollbackPath)
			rbErrs := restoreStagedCompanions()
			baseErr := fmt.Errorf("restore aborted: failed to stage %s (close Engine DJ first): %w", filepath.Base(srcCompanion), err)
			if len(rbErrs) > 0 {
				return errors.Join(append([]error{baseErr}, rbErrs...)...)
			}
			return baseErr
		}
		stagedCompanions = append(stagedCompanions, suffix)
	}

	if err := renameFileFunc(tmpPath, dbPath); err != nil {
		_ = os.Remove(tmpPath)
		var rbErrs []error
		if _, statErr := os.Stat(dbPath); os.IsNotExist(statErr) {
			if rbErr := os.Rename(rollbackPath, dbPath); rbErr != nil {
				rbErrs = append(rbErrs, fmt.Errorf("rollback restore of %s failed (preserved at %s): %w", filepath.Base(dbPath), rollbackPath, rbErr))
			}
		} else {
			_ = os.Remove(rollbackPath)
		}
		rbErrs = append(rbErrs, restoreStagedCompanions()...)
		baseErr := fmt.Errorf("restore failed: %w", err)
		if len(rbErrs) > 0 {
			return errors.Join(append([]error{baseErr}, rbErrs...)...)
		}
		return baseErr
	}

	// Swap succeeded: clean up rollback copy and staged companion files.
	_ = os.Remove(rollbackPath)
	for _, suffix := range stagedCompanions {
		_ = os.Remove(rollbackPath + suffix)
	}
	return nil
}

// OptimizeDatabase runs VACUUM and REINDEX on the target (or active) database.
func OptimizeDatabase(target ...string) error {
	dbPath, err := resolveOperationLibrary(target)
	if err != nil {
		return fmt.Errorf("no Engine Library found: %w", err)
	}

	db, err := openReadWrite(dbPath, "")
	if err != nil {
		return err
	}
	defer db.Close()

	if _, err := db.Exec("VACUUM"); err != nil {
		return fmt.Errorf("failed to optimize database: %w", err)
	}

	if _, err := db.Exec("REINDEX"); err != nil {
		return fmt.Errorf("failed to reindex database: %w", err)
	}

	return nil
}

// CountTracks returns the number of tracks in the target (or active) database.
func CountTracks(target ...string) (int, error) {
	dbPath, err := resolveOperationLibrary(target)
	if err != nil {
		return 0, fmt.Errorf("no Engine Library found: %w", err)
	}

	db, err := openReadOnly(dbPath)
	if err != nil {
		return 0, err
	}
	defer db.Close()

	var count int
	if err := db.QueryRow("SELECT COUNT(*) FROM Track").Scan(&count); err != nil {
		return 0, fmt.Errorf("failed to count tracks: %w", err)
	}
	return count, nil
}

// RepairDatabase runs integrity checks, foreign key checks, and REINDEX on the
// target (or active) database. It never runs ANALYZE so Engine DJ's sqlite_master
// schema is never modified (no sqlite_stat1). If integrity_check fails, mutating
// steps are aborted and an error is returned along with the full diagnostic report.
func RepairDatabase(target ...string) (string, error) {
	dbPath, err := resolveOperationLibrary(target)
	if err != nil {
		return "", fmt.Errorf("no Engine Library found: %w", err)
	}

	db, err := sql.Open("sqlite3", sqliteURI(dbPath, readWriteQuery))
	if err != nil {
		return "", fmt.Errorf("failed to open database: %w", err)
	}
	defer db.Close()

	var report strings.Builder

	// 1. Full Integrity check (read ALL rows)
	intRows, err := db.Query("PRAGMA integrity_check")
	if err != nil {
		return "", fmt.Errorf("integrity check failed: %w", err)
	}
	var integrityMsgs []string
	for intRows.Next() {
		var msg string
		if scanErr := intRows.Scan(&msg); scanErr != nil {
			_ = intRows.Close()
			return "", fmt.Errorf("integrity check scan failed: %w", scanErr)
		}
		integrityMsgs = append(integrityMsgs, msg)
	}
	if err := intRows.Err(); err != nil {
		_ = intRows.Close()
		return "", fmt.Errorf("integrity check iteration failed: %w", err)
	}
	_ = intRows.Close()

	if len(integrityMsgs) == 1 && integrityMsgs[0] == "ok" {
		report.WriteString("✓ Integrity check: OK\n")
	} else {
		report.WriteString(fmt.Sprintf("✗ Integrity check failed (%d issue(s)):\n", len(integrityMsgs)))
		for _, msg := range integrityMsgs {
			report.WriteString("  - " + msg + "\n")
		}
		report.WriteString("✗ Reindex skipped because integrity check failed\n")
		return report.String(), fmt.Errorf("integrity check failed: %s", strings.Join(integrityMsgs, "; "))
	}

	// 2. Schema version check (Engine DJ 2.x–5.x)
	if err := validateSchema(db); err != nil {
		report.WriteString(fmt.Sprintf("✗ Schema check: %v\n", err))
		return report.String(), err
	}

	// 3. Foreign key check (read ALL rows and verify rows.Err)
	fkRows, err := db.Query("PRAGMA foreign_key_check")
	if err != nil {
		return report.String(), fmt.Errorf("foreign key check failed: %w", err)
	}
	fkErrors := 0
	var fkDetails []string
	for fkRows.Next() {
		var tableName, parentTable sql.NullString
		var rowID, fkID sql.NullInt64
		if scanErr := fkRows.Scan(&tableName, &rowID, &parentTable, &fkID); scanErr != nil {
			_ = fkRows.Close()
			return report.String(), fmt.Errorf("foreign key check scan failed: %w", scanErr)
		}
		fkErrors++
		if len(fkDetails) < 20 {
			fkDetails = append(fkDetails, fmt.Sprintf("%s(rowid=%d) -> %s", tableName.String, rowID.Int64, parentTable.String))
		}
	}
	if err := fkRows.Err(); err != nil {
		_ = fkRows.Close()
		return report.String(), fmt.Errorf("foreign key check iteration failed: %w", err)
	}
	_ = fkRows.Close()

	if fkErrors == 0 {
		report.WriteString("✓ Foreign key check: OK\n")
	} else {
		report.WriteString(fmt.Sprintf("✗ Foreign key check: %d error(s)\n", fkErrors))
		for _, detail := range fkDetails {
			report.WriteString("  - " + detail + "\n")
		}
	}

	// 4. Reindex (note: ANALYZE is intentionally omitted to preserve Engine DJ's sqlite_master)
	if _, err := db.Exec("REINDEX"); err != nil {
		report.WriteString(fmt.Sprintf("✗ Reindex: failed (%v)\n", err))
		if fkErrors > 0 {
			return report.String(), errors.Join(
				fmt.Errorf("foreign key check found %d error(s)", fkErrors),
				fmt.Errorf("reindex failed: %w", err),
			)
		}
		return report.String(), fmt.Errorf("reindex failed: %w", err)
	}
	report.WriteString("✓ Reindex: completed\n")

	if fkErrors > 0 {
		return report.String(), fmt.Errorf("foreign key check found %d error(s)", fkErrors)
	}
	return report.String(), nil
}

func resolveOperationLibrary(target []string) (string, error) {
	if len(target) == 0 {
		return ResolveLibrary()
	}
	raw := strings.TrimSpace(target[0])
	if raw == "" {
		return "", fmt.Errorf("invalid target library: %q", target[0])
	}
	cleaned := filepath.Clean(raw)
	if !filepath.IsAbs(cleaned) || !strings.EqualFold(filepath.Base(cleaned), "m.db") {
		return "", fmt.Errorf("invalid target library: %q", target[0])
	}
	info, err := os.Stat(cleaned)
	if err != nil {
		return "", err
	}
	if info.IsDir() {
		return "", fmt.Errorf("invalid target library (is a directory): %q", cleaned)
	}
	return cleaned, nil
}

// sqliteURI constructs a SQLite file: URI for exactly the given path.
// SQLite decodes %HH escapes and splits on ?/# in file URIs, so literal
// percent, hash, and question marks are escaped. Windows UNC paths
// (\\server\share\... or //server/share/...) are encoded as
// file:////server/share/... (empty URI authority + UNC path) so SQLite does
// not reject the host as an invalid URI authority.
func sqliteURI(dbPath, query string) string {
	var slashed string
	if isUNCPath(dbPath) {
		norm := strings.ReplaceAll(dbPath, `\`, `/`)
		rest := strings.TrimLeft(norm, "/")
		cleanedRest := path.Clean("/" + rest)
		slashed = "//" + strings.TrimPrefix(cleanedRest, "/")
	} else {
		slashed = filepath.ToSlash(filepath.Clean(dbPath))
	}
	escaped := strings.NewReplacer("%", "%25", "#", "%23", "?", "%3F").Replace(slashed)
	if strings.HasPrefix(escaped, "//") {
		return "file://" + escaped + "?" + query
	}
	return "file:" + escaped + "?" + query
}
