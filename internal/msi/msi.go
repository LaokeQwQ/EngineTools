package msi

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"strings"
)

var (
	ErrMSIZapNotFound     = errors.New("msizap.exe not found")
	ErrInvalidProductCode = errors.New("invalid MSI product code")
)

var canonicalGUIDPattern = regexp.MustCompile(`^\{[0-9A-Fa-f]{8}-([0-9A-Fa-f]{4}-){3}[0-9A-Fa-f]{12}\}$`)

type OrphanedMSI struct {
	ProductCode string `json:"productCode"`
	DisplayName string `json:"displayName"`
}

// ValidateProductCode verifies that productCode is a canonical braced Windows
// Installer GUID ({XXXXXXXX-XXXX-XXXX-XXXX-XXXXXXXXXXXX}) and rejects flags,
// keywords like ALLPRODUCTS, and squished GUIDs.
func ValidateProductCode(productCode string) (string, error) {
	trimmed := strings.TrimSpace(productCode)
	if !canonicalGUIDPattern.MatchString(trimmed) {
		return "", fmt.Errorf("%w: %q", ErrInvalidProductCode, productCode)
	}
	return trimmed, nil
}

// UnsquishGUID converts a 32-hex-character Windows Installer compressed
// (squished) ProductCode registry subkey name into a canonical uppercase braced
// GUID ({XXXXXXXX-XXXX-XXXX-XXXX-XXXXXXXXXXXX}).
func UnsquishGUID(squished string) (string, error) {
	s := strings.TrimSpace(squished)
	if len(s) != 32 {
		return "", fmt.Errorf("invalid squished GUID length %d: %q", len(s), squished)
	}
	for i := 0; i < len(s); i++ {
		if !isHexDigit(s[i]) {
			return "", fmt.Errorf("invalid hex character %q in squished GUID %q", s[i], squished)
		}
	}
	s = strings.ToUpper(s)

	var b strings.Builder
	b.Grow(38)
	b.WriteByte('{')
	writeReversed(&b, s[0:8])
	b.WriteByte('-')
	writeReversed(&b, s[8:12])
	b.WriteByte('-')
	writeReversed(&b, s[12:16])
	b.WriteByte('-')
	writeSwappedPairs(&b, s[16:20])
	b.WriteByte('-')
	writeSwappedPairs(&b, s[20:32])
	b.WriteByte('}')
	return b.String(), nil
}

func isHexDigit(c byte) bool {
	return (c >= '0' && c <= '9') || (c >= 'a' && c <= 'f') || (c >= 'A' && c <= 'F')
}

func writeReversed(b *strings.Builder, s string) {
	for i := len(s) - 1; i >= 0; i-- {
		b.WriteByte(s[i])
	}
}

func writeSwappedPairs(b *strings.Builder, s string) {
	for i := 0; i < len(s); i += 2 {
		b.WriteByte(s[i+1])
		b.WriteByte(s[i])
	}
}

// isEngineDJProduct reports whether an MSI InstallProperties entry belongs to
// Engine DJ or its vendor family (inMusic / Denon DJ / AIR Music).
func isEngineDJProduct(displayName, publisher string) bool {
	combined := strings.ToLower(displayName + "\n" + publisher)
	for _, needle := range []string{"engine dj", "inmusic", "denon dj", "air music"} {
		if strings.Contains(combined, needle) {
			return true
		}
	}
	return false
}

// isMissingLocalPackage reports whether LocalPackage is empty or absent on disk.
func isMissingLocalPackage(localPackage string, statFn func(string) (os.FileInfo, error)) bool {
	p := strings.TrimSpace(localPackage)
	if p == "" {
		return true
	}
	_, err := statFn(p)
	return errors.Is(err, os.ErrNotExist)
}

// isUNCOrDevicePath reports whether p begins with a UNC prefix (\\, //, \/, /\)
// or NT object namespace prefix (\??\).
func isUNCOrDevicePath(p string) bool {
	if len(p) >= 2 && (p[0] == '\\' || p[0] == '/') && (p[1] == '\\' || p[1] == '/') {
		return true
	}
	if strings.HasPrefix(p, `\??\`) || strings.HasPrefix(p, `/??/`) {
		return true
	}
	return false
}

// msizapSystem32Path returns the sole permitted absolute path for msizap.exe
// inside %SystemRoot%\System32, rejecting empty, relative, UNC, and NT device
// SystemRoot values.
func msizapSystem32Path(systemRoot string) (string, error) {
	root := strings.TrimSpace(systemRoot)
	if root == "" || isUNCOrDevicePath(root) || !filepath.IsAbs(root) {
		return "", ErrMSIZapNotFound
	}
	return filepath.Join(filepath.Clean(root), "System32", "msizap.exe"), nil
}
