package manifest

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestManifestLifecycle(t *testing.T) {
	dir := t.TempDir()
	exeName := "Engine DJ.exe"
	if err := os.WriteFile(filepath.Join(dir, exeName), []byte("stub"), 0o644); err != nil {
		t.Fatalf("write stub exe: %v", err)
	}
	if err := os.WriteFile(filepath.Join(dir, "readme.txt"), []byte("ignore"), 0o644); err != nil {
		t.Fatalf("write readme: %v", err)
	}

	exes, err := ListExes(dir)
	if err != nil {
		t.Fatalf("ListExes failed: %v", err)
	}
	if len(exes) != 1 || exes[0] != exeName {
		t.Fatalf("unexpected exes: %v", exes)
	}
	if ManifestExists(dir) {
		t.Fatalf("expected ManifestExists=false before WriteManifest")
	}

	written, err := WriteManifest(dir)
	if err != nil {
		t.Fatalf("WriteManifest failed: %v", err)
	}
	if written != 1 {
		t.Fatalf("expected written=1, got %d", written)
	}
	if !ManifestExists(dir) {
		t.Fatalf("expected ManifestExists=true after WriteManifest")
	}

	raw, err := os.ReadFile(filepath.Join(dir, exeName+".manifest"))
	if err != nil {
		t.Fatalf("read generated manifest: %v", err)
	}
	content := string(raw)
	if !strings.Contains(content, `name="EngineDJ"`) || !strings.Contains(content, ">UTF-8</activeCodePage>") {
		t.Fatalf("unexpected manifest content:\n%s", content)
	}

	deleted, err := DeleteManifests(dir)
	if err != nil {
		t.Fatalf("DeleteManifests failed: %v", err)
	}
	if deleted != 1 {
		t.Fatalf("expected deleted=1, got %d", deleted)
	}
	if ManifestExists(dir) {
		t.Fatalf("expected ManifestExists=false after DeleteManifests")
	}
}
