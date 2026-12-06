package storage

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func useTempBaseDir(t *testing.T) string {
	t.Helper()
	dir := t.TempDir()
	baseDirMu.Lock()
	prev := baseDirOverride
	baseDirOverride = dir
	baseDirMu.Unlock()
	t.Cleanup(func() {
		baseDirMu.Lock()
		baseDirOverride = prev
		baseDirMu.Unlock()
	})
	return dir
}

func TestUpdateAndReadSettings(t *testing.T) {
	useTempBaseDir(t)

	if err := UpdateSettings(func(s *Settings) {
		s.Language = "zh"
		s.Theme = "dark"
		s.MIDI2OriginalStarts = map[string]uint32{
			`SYSTEM\CurrentControlSet\Services\Midi2.MidiSrv`: 2,
		}
	}); err != nil {
		t.Fatalf("UpdateSettings failed: %v", err)
	}

	got, err := ReadSettings()
	if err != nil {
		t.Fatalf("ReadSettings failed: %v", err)
	}
	if got.Language != "zh" || got.Theme != "dark" {
		t.Fatalf("unexpected settings: %+v", got)
	}
	if got.MIDI2OriginalStarts[`SYSTEM\CurrentControlSet\Services\Midi2.MidiSrv`] != 2 {
		t.Fatalf("expected saved MIDI2OriginalStarts=2, got %+v", got.MIDI2OriginalStarts)
	}
}

func TestCopyMissingRejectsSymlinkAndDetectsConflict(t *testing.T) {
	root := t.TempDir()
	src := filepath.Join(root, "src")
	dst := filepath.Join(root, "dst")
	if err := os.MkdirAll(src, 0755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(src, "a.db"), []byte("hello"), 0644); err != nil {
		t.Fatal(err)
	}

	// Normal copy succeeds.
	if err := CopyMissing(src, dst); err != nil {
		t.Fatalf("CopyMissing failed: %v", err)
	}
	got, err := os.ReadFile(filepath.Join(dst, "a.db"))
	if err != nil || string(got) != "hello" {
		t.Fatalf("copied file mismatch: got=%q err=%v", string(got), err)
	}

	// Identical destination succeeds.
	if err := CopyMissing(src, dst); err != nil {
		t.Fatalf("idempotent CopyMissing failed: %v", err)
	}

	// Different destination triggers conflict and preserves destination.
	if err := os.WriteFile(filepath.Join(dst, "a.db"), []byte("different"), 0644); err != nil {
		t.Fatal(err)
	}
	if err := CopyMissing(src, dst); err == nil {
		t.Fatal("expected conflict error when destination differs")
	}
	got, _ = os.ReadFile(filepath.Join(dst, "a.db"))
	if string(got) != "different" {
		t.Fatalf("destination was overwritten on conflict: %q", string(got))
	}

	// Symlink inside source must be rejected.
	target := filepath.Join(root, "outside.txt")
	if err := os.WriteFile(target, []byte("secret"), 0644); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(target, filepath.Join(src, "link.txt")); err != nil {
		t.Skipf("symlink unavailable: %v", err)
	}
	dst2 := filepath.Join(root, "dst2")
	if err := CopyMissing(src, dst2); err == nil {
		t.Fatal("expected symlink in source to be rejected")
	}

	// Symlink as source root must be rejected.
	linkSrc := filepath.Join(root, "link-src")
	if err := os.Symlink(src, linkSrc); err != nil {
		t.Fatal(err)
	}
	if err := CopyMissing(linkSrc, filepath.Join(root, "dst3")); err == nil {
		t.Fatal("expected symlink source root to be rejected")
	}
}

func TestMigrateRejectsNestedPaths(t *testing.T) {
	root := t.TempDir()
	parent := filepath.Join(root, "parent")
	child := filepath.Join(parent, "child")
	if err := os.MkdirAll(child, 0755); err != nil {
		t.Fatal(err)
	}

	if err := Migrate(parent, child); err == nil {
		t.Fatal("expected Migrate(parent, child) to fail")
	}
	if err := Migrate(child, parent); err == nil {
		t.Fatal("expected Migrate(child, parent) to fail")
	}
	if err := Migrate(parent, parent); err == nil {
		t.Fatal("expected Migrate(parent, parent) to fail")
	}
}

func TestRemoveLegacyWebViewRejectsParentSymlink(t *testing.T) {
	root := t.TempDir()
	appData := filepath.Join(root, "AppData")
	victim := filepath.Join(root, "Victim")
	if err := os.MkdirAll(filepath.Join(victim, "EBWebView"), 0755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(victim, "EBWebView", "keep.txt"), []byte("keep"), 0644); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(appData, 0755); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(victim, filepath.Join(appData, "EngineTools.exe")); err != nil {
		t.Skipf("symlink unavailable: %v", err)
	}

	if err := removeLegacyWebView(appData, "EngineTools.exe"); err == nil {
		t.Fatal("expected removeLegacyWebView to reject symlink parent directory")
	}
	if _, err := os.Stat(filepath.Join(victim, "EBWebView", "keep.txt")); err != nil {
		t.Fatalf("victim file should have remained untouched: %v", err)
	}
}

func TestPrepareRecoversCorruptSettingsAndDegradesGracefully(t *testing.T) {
	base := useTempBaseDir(t)
	localAppData := t.TempDir()
	appData := t.TempDir()
	t.Setenv("LOCALAPPDATA", localAppData)
	t.Setenv("APPDATA", appData)

	// Write corrupt setting.json.
	if err := os.WriteFile(filepath.Join(base, "setting.json"), []byte("{corrupt"), 0644); err != nil {
		t.Fatal(err)
	}

	// Create a conflicting legacy backup so Migrate returns a conflict error.
	legacyBackups := filepath.Join(localAppData, "EngineTools", "Backups")
	if err := os.MkdirAll(legacyBackups, 0755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(legacyBackups, "m.db"), []byte("old"), 0644); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(filepath.Join(base, "Backup", "Database"), 0755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(base, "Backup", "Database", "m.db"), []byte("new"), 0644); err != nil {
		t.Fatal(err)
	}

	// Prepare should succeed despite corrupt settings and legacy migration conflict.
	if err := Prepare(); err != nil {
		t.Fatalf("Prepare should degrade gracefully, got error: %v", err)
	}

	// Verify corrupt backup file was created.
	entries, err := os.ReadDir(base)
	if err != nil {
		t.Fatal(err)
	}
	foundCorruptBackup := false
	for _, e := range entries {
		if strings.HasPrefix(e.Name(), "setting.json.corrupt.") {
			foundCorruptBackup = true
			break
		}
	}
	if !foundCorruptBackup {
		t.Fatal("expected corrupt setting.json backup to be created")
	}

	// Verify setting.json is now readable with default theme.
	s, err := ReadSettings()
	if err != nil {
		t.Fatalf("ReadSettings after Prepare failed: %v", err)
	}
	if s.Theme != "orange" {
		t.Fatalf("expected default theme 'orange', got %q", s.Theme)
	}

	// Verify original legacy conflicting file was retained.
	legacyData, err := os.ReadFile(filepath.Join(legacyBackups, "m.db"))
	if err != nil || string(legacyData) != "old" {
		t.Fatalf("expected conflicting legacy file retained, got %q err=%v", string(legacyData), err)
	}
}

func TestIsAllowedNonSurrogateReparseTag(t *testing.T) {
	allowed := []uint32{
		0x9000001A, // IO_REPARSE_TAG_CLOUD
		0x9000101A, // IO_REPARSE_TAG_CLOUD_1
		0x9000F01A, // IO_REPARSE_TAG_CLOUD_F
		0x80000013, // IO_REPARSE_TAG_DEDUP
	}
	for _, tag := range allowed {
		if !isAllowedNonSurrogateReparseTag(tag) {
			t.Errorf("isAllowedNonSurrogateReparseTag(0x%08X) = false, want true", tag)
		}
	}

	blocked := []uint32{
		0xA0000003, // IO_REPARSE_TAG_MOUNT_POINT (NTFS junction)
		0xA000000C, // IO_REPARSE_TAG_SYMLINK
		0xB000001A, // Hypothetical surrogate bit set on cloud base
		0x8000001B, // IO_REPARSE_TAG_APPEXECLINK
		0x80000017, // IO_REPARSE_TAG_WCI
		0x00000000, // Unknown/zero
	}
	for _, tag := range blocked {
		if isAllowedNonSurrogateReparseTag(tag) {
			t.Errorf("isAllowedNonSurrogateReparseTag(0x%08X) = true, want false", tag)
		}
	}
}
