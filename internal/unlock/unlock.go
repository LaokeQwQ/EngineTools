package unlock

import (
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"unicode"
	"unicode/utf8"
)

// HandleInfo describes a process holding a handle on the target volume.
type HandleInfo struct {
	PID  uint32 `json:"pid"`
	Name string `json:"name"`
}

var driveLetterPattern = regexp.MustCompile(`^[A-Za-z]:$`)

// whitelistedExes are Engine DJ processes that should NOT be killed.
var whitelistedExes = map[string]bool{
	"engine dj.exe":        true,
	"enginedj.exe":         true,
	"offlineanalyzer.exe":  true,
	"offline analyzer.exe": true,
	"stems-processor.exe":  true,
	"stem-processor.exe":   true,
}

// criticalSystemExes are Windows core/shell processes that must NEVER be terminated.
var criticalSystemExes = map[string]bool{
	"explorer.exe": true,
	"svchost.exe":  true,
	"csrss.exe":    true,
	"lsass.exe":    true,
	"wininit.exe":  true,
	"winlogon.exe": true,
	"smss.exe":     true,
	"services.exe": true,
	"dwm.exe":      true,
	"system":       true,
	"registry":     true,
}

// ValidateDriveLetter enforces a strict single Windows drive letter ("E:") and
// returns the normalized uppercase form.
func ValidateDriveLetter(driveLetter string) (string, error) {
	trimmed := strings.TrimSpace(driveLetter)
	if !driveLetterPattern.MatchString(trimmed) {
		return "", fmt.Errorf("invalid drive letter %q: expected single drive letter like E:", driveLetter)
	}
	return strings.ToUpper(trimmed), nil
}

// isProtectedProcessName reports whether an executable basename is either a
// whitelisted Engine DJ process or a critical Windows system process.
func isProtectedProcessName(exeName string) bool {
	lower := strings.ToLower(strings.TrimSpace(exeName))
	if lower == "" || lower == "." || lower == ".." {
		return true
	}
	return whitelistedExes[lower] || criticalSystemExes[lower]
}

// DriveHasEngineLibrary reports whether the given drive root contains an
// "Engine Library" folder.
func DriveHasEngineLibrary(driveRoot string) bool {
	p := filepath.Join(driveRoot, "Engine Library")
	info, err := os.Stat(p)
	return err == nil && info.IsDir()
}

// resolveDevicePathWithMap converts an NT device path such as
// \Device\HarddiskVolume10\path to a DOS drive letter path using a prebuilt
// drive->device map, requiring an exact path boundary to prevent volume prefix
// collisions (e.g. HarddiskVolume1 vs HarddiskVolume10).
func resolveDevicePathWithMap(devicePath string, dosMap map[string]string) string {
	if devicePath == "" || len(dosMap) == 0 {
		return ""
	}
	bestDrive := ""
	bestMatchLen := 0

	for drive, deviceName := range dosMap {
		dev := strings.TrimRight(deviceName, `\`)
		if dev == "" {
			continue
		}
		matchLen, ok := foldPrefixByteLen(devicePath, dev)
		if !ok {
			continue
		}
		if matchLen != len(devicePath) && devicePath[matchLen] != '\\' {
			continue
		}
		if matchLen > bestMatchLen || (matchLen == bestMatchLen && drive < bestDrive) {
			bestMatchLen = matchLen
			bestDrive = drive
		}
	}

	if bestDrive == "" {
		return ""
	}
	return bestDrive + devicePath[bestMatchLen:]
}

// foldPrefixByteLen checks whether s begins with prefix using rune-by-rune
// case-insensitive comparison and returns the exact byte length consumed in s,
// avoiding panics when case folding changes UTF-8 byte length (e.g. 'ı' <-> 'I').
func foldPrefixByteLen(s, prefix string) (int, bool) {
	si, pi := 0, 0
	for pi < len(prefix) {
		if si >= len(s) {
			return 0, false
		}
		sr, sw := utf8.DecodeRuneInString(s[si:])
		pr, pw := utf8.DecodeRuneInString(prefix[pi:])
		if !runesEqualFold(sr, pr) {
			return 0, false
		}
		si += sw
		pi += pw
	}
	return si, true
}

func runesEqualFold(a, b rune) bool {
	if a == b {
		return true
	}
	return unicode.ToUpper(a) == unicode.ToUpper(b) || unicode.ToLower(a) == unicode.ToLower(b)
}
