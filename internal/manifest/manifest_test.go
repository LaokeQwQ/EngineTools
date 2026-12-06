package manifest

import (
	"encoding/xml"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestManifestNameSanitizationAndValidXML(t *testing.T) {
	cases := []struct {
		exe  string
		want string
	}{
		{"Engine DJ.exe", "EngineDJ"},
		{"Mix & Match.exe", "Mix_Match"},
		{`A<B>"C'&.exe`, "A_B__C__"},
		{"...---.exe", "EngineToolsApp"},
		{"测试应用.exe", "EngineToolsApp"},
	}

	for _, tc := range cases {
		got := manifestName(tc.exe)
		if got != tc.want {
			t.Errorf("manifestName(%q) = %q, want %q", tc.exe, got, tc.want)
		}

		rendered := renderManifest(tc.exe)
		var doc any
		if err := xml.Unmarshal(rendered, &doc); err != nil {
			t.Errorf("rendered manifest for %q is invalid XML: %v\n%s", tc.exe, err, string(rendered))
		}
		if !strings.Contains(string(rendered), engineToolsMarker) {
			t.Errorf("rendered manifest for %q missing EngineTools marker", tc.exe)
		}
		if !hasUTF8ActiveCodePage(rendered) {
			t.Errorf("rendered manifest for %q failed hasUTF8ActiveCodePage", tc.exe)
		}
	}
}

func TestWriteExistsAndDeletePreservesVendorManifest(t *testing.T) {
	dir := t.TempDir()
	for _, exe := range []string{"Engine DJ.exe", "Mix & Match.exe"} {
		if err := os.WriteFile(filepath.Join(dir, exe), []byte("MZ"), 0644); err != nil {
			t.Fatal(err)
		}
	}

	if ManifestExists(dir) {
		t.Fatal("expected ManifestExists=false before writing manifests")
	}

	// Directory masquerading as manifest must NOT pass ManifestExists.
	fakeDirManifest := filepath.Join(dir, "Engine DJ.exe.manifest")
	if err := os.Mkdir(fakeDirManifest, 0755); err != nil {
		t.Fatal(err)
	}
	if ManifestExists(dir) {
		t.Fatal("directory manifest should not satisfy ManifestExists")
	}
	if err := os.Remove(fakeDirManifest); err != nil {
		t.Fatal(err)
	}

	// Write manifests atomically.
	written, err := WriteManifest(dir)
	if err != nil {
		t.Fatalf("WriteManifest failed: %v", err)
	}
	if written != 2 {
		t.Fatalf("written = %d, want 2", written)
	}
	if !ManifestExists(dir) {
		t.Fatal("expected ManifestExists=true after WriteManifest")
	}

	// Replace one manifest with a third-party vendor manifest (no UTF-8 activeCodePage).
	vendorPath := filepath.Join(dir, "Mix & Match.exe.manifest")
	vendorContent := `<?xml version="1.0" encoding="UTF-8" standalone="yes"?>
<assembly manifestVersion="1.0" xmlns="urn:schemas-microsoft-com:asm.v1">
  <assemblyIdentity type="win32" name="VendorApp" version="1.0.0.0"/>
  <trustInfo xmlns="urn:schemas-microsoft-com:asm.v3"><security/></trustInfo>
</assembly>`
	if err := os.WriteFile(vendorPath, []byte(vendorContent), 0644); err != nil {
		t.Fatal(err)
	}

	if ManifestExists(dir) {
		t.Fatal("expected ManifestExists=false when one manifest lacks UTF-8 activeCodePage")
	}

	// DeleteManifests must remove only the EngineTools manifest and preserve the vendor manifest.
	deleted, err := DeleteManifests(dir)
	if err != nil {
		t.Fatalf("DeleteManifests failed: %v", err)
	}
	if deleted != 1 {
		t.Fatalf("deleted = %d, want 1 (vendor manifest must be preserved)", deleted)
	}

	if _, err := os.Stat(filepath.Join(dir, "Engine DJ.exe.manifest")); !os.IsNotExist(err) {
		t.Fatalf("expected EngineTools manifest to be deleted, stat err = %v", err)
	}
	gotVendor, err := os.ReadFile(vendorPath)
	if err != nil || string(gotVendor) != vendorContent {
		t.Fatalf("vendor manifest was unexpectedly modified/deleted: err=%v", err)
	}
}

func TestLegacyUTF8ManifestRecognizedAndDeleted(t *testing.T) {
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "Engine DJ.exe"), []byte("MZ"), 0644); err != nil {
		t.Fatal(err)
	}

	legacyManifest := `<?xml version="1.0" encoding="UTF-8" standalone="yes"?>
<assembly manifestVersion="1.0" xmlns="urn:schemas-microsoft-com:asm.v1">
  <assemblyIdentity type="win32" name="EngineDJ" version="1.0.0.0"/>
  <application>
    <windowsSettings>
      <activeCodePage xmlns="http://schemas.microsoft.com/SMI/2019/WindowsSettings">UTF-8</activeCodePage>
    </windowsSettings>
  </application>
</assembly>`
	mPath := filepath.Join(dir, "Engine DJ.exe.manifest")
	if err := os.WriteFile(mPath, []byte(legacyManifest), 0644); err != nil {
		t.Fatal(err)
	}

	if !ManifestExists(dir) {
		t.Fatal("expected legacy UTF-8 manifest without comment marker to satisfy ManifestExists")
	}
	deleted, err := DeleteManifests(dir)
	if err != nil || deleted != 1 {
		t.Fatalf("DeleteManifests on legacy UTF-8 manifest: deleted=%d err=%v, want 1, nil", deleted, err)
	}
}
