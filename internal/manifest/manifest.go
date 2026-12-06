package manifest

import (
	"bytes"
	"encoding/xml"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
)

const (
	engineToolsMarker = "<!-- EngineTools UTF-8 Manifest -->"
	maxManifestBytes  = 64 * 1024
)

const manifestTemplate = `<?xml version="1.0" encoding="UTF-8" standalone="yes"?>
<!-- EngineTools UTF-8 Manifest -->
<assembly manifestVersion="1.0" xmlns="urn:schemas-microsoft-com:asm.v1">
  <assemblyIdentity type="win32" name="%s" version="1.0.0.0"/>
  <application>
    <windowsSettings>
      <activeCodePage xmlns="http://schemas.microsoft.com/SMI/2019/WindowsSettings">UTF-8</activeCodePage>
    </windowsSettings>
  </application>
</assembly>
`

// ListExes returns the names of all .exe files directly inside installDir.
func ListExes(installDir string) ([]string, error) {
	entries, err := os.ReadDir(installDir)
	if err != nil {
		return nil, fmt.Errorf("failed to read install directory: %w", err)
	}

	var exes []string
	for _, e := range entries {
		if e.IsDir() {
			continue
		}
		if strings.EqualFold(filepath.Ext(e.Name()), ".exe") {
			exes = append(exes, e.Name())
		}
	}
	return exes, nil
}

// manifestName derives a safe Win32 SxS assemblyIdentity name from an exe file
// name using only [A-Za-z0-9._-] characters and XML attribute escaping.
// "Engine DJ.exe" -> "EngineDJ", "Mix & Match.exe" -> "Mix_Match".
func manifestName(exeName string) string {
	base := strings.TrimSuffix(exeName, filepath.Ext(exeName))

	var b strings.Builder
	b.Grow(len(base))
	hasAlnum := false
	for _, r := range base {
		switch {
		case r == ' ' || r == '\t':
			// Preserve "Engine DJ" -> "EngineDJ" convention.
			continue
		case (r >= 'A' && r <= 'Z') || (r >= 'a' && r <= 'z') || (r >= '0' && r <= '9'):
			b.WriteRune(r)
			hasAlnum = true
		case r == '.' || r == '_' || r == '-':
			b.WriteRune(r)
		default:
			b.WriteByte('_')
		}
	}

	sanitized := strings.Trim(b.String(), ".-")
	if sanitized == "" || !hasAlnum {
		sanitized = "EngineToolsApp"
	}

	var escaped bytes.Buffer
	if err := xml.EscapeText(&escaped, []byte(sanitized)); err != nil {
		return "EngineToolsApp"
	}
	return escaped.String()
}

func renderManifest(exeName string) []byte {
	return []byte(fmt.Sprintf(manifestTemplate, manifestName(exeName)))
}

func writeFileAtomic(path string, data []byte) error {
	f, err := os.CreateTemp(filepath.Dir(path), ".manifest-*.tmp")
	if err != nil {
		return err
	}
	tmpPath := f.Name()
	defer os.Remove(tmpPath)

	if _, err := f.Write(data); err != nil {
		_ = f.Close()
		return err
	}
	if err := f.Sync(); err != nil {
		_ = f.Close()
		return err
	}
	if err := f.Close(); err != nil {
		return err
	}
	_ = os.Chmod(tmpPath, 0644)
	return os.Rename(tmpPath, path)
}

func readRegularManifest(path string) ([]byte, bool, error) {
	fi, err := os.Lstat(path)
	if err != nil {
		if os.IsNotExist(err) {
			return nil, false, nil
		}
		return nil, false, err
	}
	if fi.IsDir() || !fi.Mode().IsRegular() || fi.Mode()&(os.ModeSymlink|os.ModeIrregular) != 0 {
		return nil, false, nil
	}
	if fi.Size() == 0 || fi.Size() > maxManifestBytes {
		return nil, false, nil
	}
	data, err := os.ReadFile(path)
	if err != nil {
		return nil, false, err
	}
	return data, true, nil
}

// hasUTF8ActiveCodePage reports whether data is well-formed XML containing an
// <activeCodePage> element whose value is "UTF-8" (with or without xmlns).
func hasUTF8ActiveCodePage(data []byte) bool {
	dec := xml.NewDecoder(bytes.NewReader(data))
	inActiveCodePage := false
	var text strings.Builder
	found := false

	for {
		tok, err := dec.Token()
		if err == io.EOF {
			return found
		}
		if err != nil {
			return false
		}
		switch t := tok.(type) {
		case xml.StartElement:
			if t.Name.Local == "activeCodePage" {
				inActiveCodePage = true
				text.Reset()
			}
		case xml.CharData:
			if inActiveCodePage {
				text.Write(t)
			}
		case xml.EndElement:
			if t.Name.Local == "activeCodePage" {
				if strings.EqualFold(strings.TrimSpace(text.String()), "UTF-8") {
					found = true
				}
				inActiveCodePage = false
				text.Reset()
			}
		}
	}
}

func isManagedUTF8Manifest(data []byte) bool {
	if bytes.Contains(data, []byte(engineToolsMarker)) {
		return true
	}
	return hasUTF8ActiveCodePage(data)
}

// WriteManifest writes a UTF-8 activeCodePage manifest atomically next to every
// .exe file in installDir. It returns the number of manifests written.
func WriteManifest(installDir string) (int, error) {
	exes, err := ListExes(installDir)
	if err != nil {
		return 0, err
	}
	if len(exes) == 0 {
		return 0, fmt.Errorf("no .exe files found in %s", installDir)
	}

	written := 0
	for _, exe := range exes {
		manifestPath := filepath.Join(installDir, exe+".manifest")
		if err := writeFileAtomic(manifestPath, renderManifest(exe)); err != nil {
			return written, fmt.Errorf("failed to write manifest for %s: %w", exe, err)
		}
		written++
	}

	return written, nil
}

// DeleteManifests removes only EngineTools-managed UTF-8 .manifest files from
// installDir, preserving any third-party/vendor manifests untouched. Returns
// the number of files deleted.
func DeleteManifests(installDir string) (int, error) {
	exes, err := ListExes(installDir)
	if err != nil {
		return 0, err
	}
	if len(exes) == 0 {
		return 0, nil
	}

	deleted := 0
	for _, exe := range exes {
		manifestPath := filepath.Join(installDir, exe+".manifest")
		data, ok, err := readRegularManifest(manifestPath)
		if err != nil {
			return deleted, fmt.Errorf("failed to inspect manifest for %s: %w", exe, err)
		}
		if !ok || !isManagedUTF8Manifest(data) {
			continue
		}
		if err := os.Remove(manifestPath); err != nil {
			if os.IsNotExist(err) {
				continue
			}
			return deleted, fmt.Errorf("failed to delete manifest for %s: %w", exe, err)
		}
		deleted++
	}
	return deleted, nil
}

// ManifestExists reports whether every .exe in installDir has a regular,
// well-formed UTF-8 activeCodePage .manifest file alongside it.
func ManifestExists(installDir string) bool {
	exes, err := ListExes(installDir)
	if err != nil || len(exes) == 0 {
		return false
	}

	for _, exe := range exes {
		manifestPath := filepath.Join(installDir, exe+".manifest")
		data, ok, err := readRegularManifest(manifestPath)
		if err != nil || !ok || !hasUTF8ActiveCodePage(data) {
			return false
		}
	}
	return true
}
