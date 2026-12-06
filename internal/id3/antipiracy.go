package id3

import (
	"EngineTools/internal/storage"
	"crypto/sha256"
	"encoding/json"
	"errors"
	"fmt"
	"math/rand/v2"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"time"
)

var (
	// ErrBackupExists is returned when an active anti-piracy backup already exists
	// for the target, preventing silent overwrite of the original metadata backup.
	ErrBackupExists = errors.New("an active anti-piracy backup already exists for this target; restore it first")

	// ErrNoBackup is returned when no anti-piracy backup can be found for a target.
	ErrNoBackup = errors.New("no anti-piracy backup found")
)

// backupDirFunc resolves the root directory for anti-piracy JSON backups.
// Overridable in tests so unit tests never touch the binary's storage directory.
var backupDirFunc = func() string {
	return storage.Path("Backup", "ID3")
}

type TagBackup struct {
	FilePath string `json:"filePath"`
	Title    string `json:"title"`
	Artist   string `json:"artist"`
	Album    string `json:"album"`
	Year     string `json:"year"`
	Genre    string `json:"genre"`
}

type BackupData struct {
	Mode      string      `json:"mode"`
	Timestamp string      `json:"timestamp"`
	Dir       string      `json:"dir"`
	Tags      []TagBackup `json:"tags"`
}

func ensureBackupRoot() (string, error) {
	root := backupDirFunc()
	if err := os.MkdirAll(root, 0755); err != nil {
		return "", err
	}
	return root, nil
}

// canonicalDirIdentity computes a stable identity for a directory path even if
// the directory or drive is currently offline/unmounted.
func canonicalDirIdentity(dir string) (identity string, evaluated string, abs string, err error) {
	abs, err = filepath.Abs(dir)
	if err != nil {
		return "", "", "", err
	}
	cleaned := filepath.Clean(abs)
	if resolved, evalErr := filepath.EvalSymlinks(cleaned); evalErr == nil && resolved != "" {
		evaluated = filepath.Clean(resolved)
	}
	identity = cleaned
	if evaluated != "" {
		identity = evaluated
	}
	if runtime.GOOS == "windows" {
		identity = strings.ToLower(identity)
	}
	return identity, evaluated, cleaned, nil
}

// backupDirKeyPath returns the canonical backup JSON path for a music directory
// without relying on os.Stat (so unmounted drives still resolve deterministically).
func backupDirKeyPath(dir string) (string, error) {
	if strings.TrimSpace(dir) == "" {
		return "", fmt.Errorf("directory path is empty")
	}
	root, err := ensureBackupRoot()
	if err != nil {
		return "", err
	}
	identity, _, _, err := canonicalDirIdentity(dir)
	if err != nil {
		return "", err
	}
	digest := sha256.Sum256([]byte(identity))
	return filepath.Join(root, fmt.Sprintf("directory-%x_backup.json", digest[:12])), nil
}

// findExistingDirBackup checks the canonical backup path first and falls back
// read-only to legacy directory backup locations without failing on migration conflicts.
func findExistingDirBackup(dir string) (string, bool, error) {
	if strings.TrimSpace(dir) == "" {
		return "", false, fmt.Errorf("directory path is empty")
	}
	root := backupDirFunc()
	identity, evaluated, cleaned, err := canonicalDirIdentity(dir)
	if err != nil {
		return "", false, err
	}

	digest := sha256.Sum256([]byte(identity))
	primary := filepath.Join(root, fmt.Sprintf("directory-%x_backup.json", digest[:12]))
	if isRegularFile(primary) {
		return primary, true, nil
	}

	// Read-only fallback for earlier identity spellings (never mutates/bricks on conflict).
	seen := map[string]bool{identity: true}
	for _, legacy := range []string{evaluated, cleaned, strings.ToLower(cleaned)} {
		if legacy == "" || seen[legacy] {
			continue
		}
		seen[legacy] = true
		ld := sha256.Sum256([]byte(legacy))
		candidate := filepath.Join(root, fmt.Sprintf("directory-%x_backup.json", ld[:12]))
		if isRegularFile(candidate) {
			return candidate, true, nil
		}
	}

	// Read-only fallback for very old in-directory ".id3_backup.json".
	inDirLegacy := filepath.Join(cleaned, ".id3_backup.json")
	if isRegularFile(inDirLegacy) {
		return inDirLegacy, true, nil
	}

	return primary, false, nil
}

func canonicalNamedKey(key string) string {
	trimmed := strings.TrimSpace(key)
	if runtime.GOOS == "windows" {
		return strings.ToLower(trimmed)
	}
	return trimmed
}

// backupNamedKeyPath hashes the full backup key with SHA-256 so distinct paths
// sharing the same basename (e.g. dirA/song.mp3_ap vs dirB/song.mp3_ap) never
// collide and OS-illegal filename characters never appear in the filename.
func backupNamedKeyPath(key string) (string, error) {
	if strings.TrimSpace(key) == "" {
		return "", fmt.Errorf("backup key is empty")
	}
	root, err := ensureBackupRoot()
	if err != nil {
		return "", err
	}
	digest := sha256.Sum256([]byte(canonicalNamedKey(key)))
	return filepath.Join(root, fmt.Sprintf("key-%x_backup.json", digest[:12])), nil
}

// findExistingNamedBackup resolves an active backup for a named key, checking the
// hashed path first and falling back read-only to legacy basename backups ONLY when
// the legacy backup's recorded Dir matches key (preventing cross-directory collisions).
func findExistingNamedBackup(key string) (string, bool, error) {
	if strings.TrimSpace(key) == "" {
		return "", false, fmt.Errorf("backup key is empty")
	}
	root := backupDirFunc()
	digest := sha256.Sum256([]byte(canonicalNamedKey(key)))
	primary := filepath.Join(root, fmt.Sprintf("key-%x_backup.json", digest[:12]))
	if isRegularFile(primary) {
		return primary, true, nil
	}

	// Read-only legacy compatibility for backups written before key hashing.
	legacySafe := filepath.Base(key)
	if isSafeLegacyName(legacySafe) {
		candidate := filepath.Join(root, legacySafe+"_backup.json")
		if isRegularFile(candidate) && legacyBackupMatchesKey(candidate, key) {
			return candidate, true, nil
		}
	}

	return primary, false, nil
}

func isSafeLegacyName(name string) bool {
	if name == "" || name == "." || name == ".." {
		return false
	}
	return !strings.ContainsAny(name, `/\:*?"<>|`)
}

func legacyBackupMatchesKey(path, key string) bool {
	data, err := os.ReadFile(path)
	if err != nil {
		return false
	}
	var bd BackupData
	if err := json.Unmarshal(data, &bd); err != nil {
		return false
	}
	if runtime.GOOS == "windows" {
		return strings.EqualFold(bd.Dir, key)
	}
	return bd.Dir == key
}

func isRegularFile(path string) bool {
	info, err := os.Stat(path)
	return err == nil && !info.IsDir()
}

func deduplicatePaths(paths []string) []string {
	seen := make(map[string]bool, len(paths))
	out := make([]string, 0, len(paths))
	for _, p := range paths {
		if p == "" {
			continue
		}
		k := filepath.Clean(p)
		if runtime.GOOS == "windows" {
			k = strings.ToLower(k)
		}
		if seen[k] {
			continue
		}
		seen[k] = true
		out = append(out, p)
	}
	return out
}

func writeBackupAtomic(path string, bd BackupData) error {
	data, err := json.MarshalIndent(bd, "", "  ")
	if err != nil {
		return fmt.Errorf("marshal backup: %w", err)
	}
	if err := atomicWriteBytes(path, append(data, '\n'), 0600); err != nil {
		return fmt.Errorf("save backup: %w", err)
	}
	return nil
}

type backupLocator struct {
	targetPath   func() (string, error)
	findExisting func() (string, bool, error)
}

func dirBackupLocator(dir string) backupLocator {
	return backupLocator{
		targetPath:   func() (string, error) { return backupDirKeyPath(dir) },
		findExisting: func() (string, bool, error) { return findExistingDirBackup(dir) },
	}
}

func namedBackupLocator(key string) backupLocator {
	return backupLocator{
		targetPath:   func() (string, error) { return backupNamedKeyPath(key) },
		findExisting: func() (string, bool, error) { return findExistingNamedBackup(key) },
	}
}

func readBackupsFromPaths(paths []string) ([]TagBackup, []string) {
	unique := deduplicatePaths(paths)
	backups := make([]TagBackup, 0, len(unique))
	var readErrs []string
	for _, f := range unique {
		info, err := ReadTag(f)
		if err != nil {
			readErrs = append(readErrs, fmt.Sprintf("%s: %v", filepath.Base(f), err))
			continue
		}
		backups = append(backups, TagBackup{
			FilePath: f,
			Title:    info.Title,
			Artist:   info.Artist,
			Album:    info.Album,
			Year:     info.Year,
			Genre:    info.Genre,
		})
	}
	return backups, readErrs
}

// antiPiracyV1 implements lossless Anti-Piracy V1: it backs up the 5 basic
// identifying text fields (Title, Artist, Album, Year, Genre) atomically and
// clears ONLY those 5 fields on the backed-up files — preserving cover art,
// BPM, Key, comments, ReplayGain, and DJ frames (Serato GEOB/TXXX) intact.
func antiPiracyV1(paths []string, key string, loc backupLocator) (int, error) {
	if len(paths) == 0 {
		return 0, fmt.Errorf("no files provided")
	}
	if existingPath, exists, err := loc.findExisting(); err != nil {
		return 0, err
	} else if exists {
		return 0, fmt.Errorf("%w (%s)", ErrBackupExists, filepath.Base(existingPath))
	}

	backups, readErrs := readBackupsFromPaths(paths)
	if len(backups) == 0 {
		return 0, fmt.Errorf("no valid audio files could be read (%s)", strings.Join(readErrs, "; "))
	}

	targetPath, err := loc.targetPath()
	if err != nil {
		return 0, err
	}
	bd := BackupData{
		Mode:      "v1",
		Timestamp: time.Now().Format(time.RFC3339),
		Dir:       key,
		Tags:      backups,
	}
	if err := writeBackupAtomic(targetPath, bd); err != nil {
		return 0, err
	}

	// Mutate ONLY files that were successfully read and recorded in backups.
	modified := make([]TagBackup, 0, len(backups))
	var writeErrs []string
	for _, b := range backups {
		if err := ReplaceBasicTags(b.FilePath, "", "", "", "", ""); err != nil {
			writeErrs = append(writeErrs, fmt.Sprintf("%s: %v", filepath.Base(b.FilePath), err))
			continue
		}
		modified = append(modified, b)
	}

	if len(modified) == 0 {
		_ = os.Remove(targetPath)
		return 0, fmt.Errorf("anti-piracy v1 failed for all files: %s", strings.Join(writeErrs, "; "))
	}
	if len(writeErrs) > 0 {
		// Retain backup covering every file that was actually modified.
		bd.Tags = modified
		_ = writeBackupAtomic(targetPath, bd)
		return len(modified), fmt.Errorf("anti-piracy v1 cleared %d/%d files; %d failed: %s",
			len(modified), len(backups), len(writeErrs), strings.Join(writeErrs, "; "))
	}
	return len(modified), nil
}

// sattoloShuffle shuffles s in-place using Sattolo's algorithm (math/rand/v2),
// guaranteeing a single-cycle derangement where no element remains in its
// original index for any len(s) >= 2.
func sattoloShuffle[T any](s []T) {
	for i := len(s) - 1; i > 0; i-- {
		j := rand.IntN(i) // 0 <= j < i
		s[i], s[j] = s[j], s[i]
	}
}

// antiPiracyV2 implements lossless Anti-Piracy V2: it backs up the 5 basic text
// fields atomically and shuffles them using Sattolo's derangement across ONLY
// the successfully backed-up files (requiring at least 2 valid files), clearing
// empty target fields and preserving cover art, BPM, Key, and DJ metadata.
func antiPiracyV2(paths []string, key string, loc backupLocator) (int, error) {
	if len(paths) == 0 {
		return 0, fmt.Errorf("no files provided")
	}
	if existingPath, exists, err := loc.findExisting(); err != nil {
		return 0, err
	} else if exists {
		return 0, fmt.Errorf("%w (%s)", ErrBackupExists, filepath.Base(existingPath))
	}

	backups, readErrs := readBackupsFromPaths(paths)
	if len(backups) < 2 {
		if len(readErrs) > 0 {
			return 0, fmt.Errorf("anti-piracy v2 requires at least 2 valid audio files (got %d; errors: %s)",
				len(backups), strings.Join(readErrs, "; "))
		}
		return 0, fmt.Errorf("anti-piracy v2 requires at least 2 valid audio files (got %d)", len(backups))
	}

	targetPath, err := loc.targetPath()
	if err != nil {
		return 0, err
	}
	bd := BackupData{
		Mode:      "v2",
		Timestamp: time.Now().Format(time.RFC3339),
		Dir:       key,
		Tags:      backups,
	}
	if err := writeBackupAtomic(targetPath, bd); err != nil {
		return 0, err
	}

	shuffled := make([]TagBackup, len(backups))
	copy(shuffled, backups)
	sattoloShuffle(shuffled)

	// Iterate strictly over backups (never raw paths) so indices always align.
	modified := make([]TagBackup, 0, len(backups))
	var writeErrs []string
	for i, b := range backups {
		s := shuffled[i]
		if err := ReplaceBasicTags(b.FilePath, s.Title, s.Artist, s.Album, s.Year, s.Genre); err != nil {
			writeErrs = append(writeErrs, fmt.Sprintf("%s: %v", filepath.Base(b.FilePath), err))
			continue
		}
		modified = append(modified, b)
	}

	if len(modified) == 0 {
		_ = os.Remove(targetPath)
		return 0, fmt.Errorf("anti-piracy v2 failed for all files: %s", strings.Join(writeErrs, "; "))
	}
	if len(writeErrs) > 0 {
		bd.Tags = modified
		_ = writeBackupAtomic(targetPath, bd)
		return len(modified), fmt.Errorf("anti-piracy v2 shuffled %d/%d files; %d failed: %s",
			len(modified), len(backups), len(writeErrs), strings.Join(writeErrs, "; "))
	}
	return len(modified), nil
}

// antiPiracyRestore restores all entries from the backup using ReplaceBasicTags
// (clearing originally-empty fields). It removes the backup file ONLY when 100%
// of entries restore with zero errors; on partial failure it atomically rewrites
// the backup with the remaining unrestored entries and returns an error.
func antiPiracyRestore(key string, loc backupLocator) (int, error) {
	backupPath, exists, err := loc.findExisting()
	if err != nil {
		return 0, err
	}
	if !exists {
		return 0, fmt.Errorf("%w for %q", ErrNoBackup, key)
	}

	data, err := os.ReadFile(backupPath)
	if err != nil {
		return 0, fmt.Errorf("failed to read backup: %w", err)
	}
	var bd BackupData
	if err := json.Unmarshal(data, &bd); err != nil {
		return 0, fmt.Errorf("backup corrupted: %w", err)
	}

	count := 0
	var remaining []TagBackup
	var errs []string
	for _, t := range bd.Tags {
		if err := ReplaceBasicTags(t.FilePath, t.Title, t.Artist, t.Album, t.Year, t.Genre); err != nil {
			remaining = append(remaining, t)
			errs = append(errs, fmt.Sprintf("%s: %v", filepath.Base(t.FilePath), err))
			continue
		}
		count++
	}

	if len(remaining) > 0 {
		bd.Tags = remaining
		if rewriteErr := writeBackupAtomic(backupPath, bd); rewriteErr != nil {
			return count, fmt.Errorf("restored %d/%d files (%d failed: %s); additionally failed to update backup file: %w",
				count, count+len(remaining), len(remaining), strings.Join(errs, "; "), rewriteErr)
		}
		return count, fmt.Errorf("restored %d/%d files; %d failed (backup retained for remaining files): %s",
			count, count+len(remaining), len(remaining), strings.Join(errs, "; "))
	}

	if err := os.Remove(backupPath); err != nil && !os.IsNotExist(err) {
		return count, fmt.Errorf("restored %d files but failed to remove backup file: %w", count, err)
	}
	return count, nil
}

// AntiPiracyV1Files backs up and clears the 5 basic identifying tags (Title,
// Artist, Album, Year, Genre) for the given list of audio files, preserving
// cover art, BPM, Key, and custom/DJ frames.
func AntiPiracyV1Files(paths []string, backupKey string) (int, error) {
	return antiPiracyV1(paths, backupKey, namedBackupLocator(backupKey))
}

// AntiPiracyV2Files backs up and derangement-shuffles the 5 basic identifying
// tags among the given list of audio files (requires >= 2 valid audio files).
func AntiPiracyV2Files(paths []string, backupKey string) (int, error) {
	return antiPiracyV2(paths, backupKey, namedBackupLocator(backupKey))
}

// AntiPiracyRestoreFiles restores tags from the backup identified by backupKey,
// retaining any failed entries in the backup for safe retry.
func AntiPiracyRestoreFiles(backupKey string) (int, error) {
	return antiPiracyRestore(backupKey, namedBackupLocator(backupKey))
}

// AntiPiracyV1 backs up and clears the 5 basic identifying tags for all
// supported audio files in dir.
func AntiPiracyV1(dir string) (int, error) {
	files, err := ListAudioFiles(dir)
	if err != nil {
		return 0, fmt.Errorf("failed to list audio files: %w", err)
	}
	if len(files) == 0 {
		return 0, fmt.Errorf("no audio files found in directory")
	}
	return antiPiracyV1(files, dir, dirBackupLocator(dir))
}

// AntiPiracyV2 backs up and derangement-shuffles the 5 basic identifying tags
// for all supported audio files in dir.
func AntiPiracyV2(dir string) (int, error) {
	files, err := ListAudioFiles(dir)
	if err != nil {
		return 0, fmt.Errorf("failed to list audio files: %w", err)
	}
	if len(files) == 0 {
		return 0, fmt.Errorf("no audio files found in directory")
	}
	return antiPiracyV2(files, dir, dirBackupLocator(dir))
}

// AntiPiracyRestore restores tags from the directory backup for dir.
func AntiPiracyRestore(dir string) (int, error) {
	return antiPiracyRestore(dir, dirBackupLocator(dir))
}

// HasAntiPiracyBackup reports whether an active anti-piracy backup exists for dir.
func HasAntiPiracyBackup(dir string) bool {
	_, exists, err := findExistingDirBackup(dir)
	return err == nil && exists
}

// HasAntiPiracyBackupKey reports whether an active anti-piracy backup exists for backupKey.
func HasAntiPiracyBackupKey(backupKey string) bool {
	_, exists, err := findExistingNamedBackup(backupKey)
	return err == nil && exists
}
