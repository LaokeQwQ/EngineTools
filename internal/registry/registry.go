package registry

import (
	"strings"
	"sync"
)

var (
	engineDJVersionMu sync.RWMutex
	engineDJVersion   string
)

// GetEngineDJVersion returns the last discovered Engine DJ registry version in
// a thread-safe manner. New callers should prefer FindEngineDJInstallPathWithVersion.
func GetEngineDJVersion() string {
	engineDJVersionMu.RLock()
	defer engineDJVersionMu.RUnlock()
	return engineDJVersion
}

func setEngineDJVersion(version string) {
	engineDJVersionMu.Lock()
	engineDJVersion = version
	engineDJVersionMu.Unlock()
}

// cleanDisplayIconPath extracts the executable/icon filesystem path from a
// Windows Uninstall DisplayIcon value by stripping surrounding quotes and any
// trailing ",index" icon resource suffix (e.g. `"C:\App\Engine DJ.exe",0`).
func cleanDisplayIconPath(raw string) string {
	s := strings.TrimSpace(raw)
	if s == "" {
		return ""
	}

	// If quoted, extract the quoted portion (dropping any trailing ",0" outside quotes).
	if strings.HasPrefix(s, `"`) {
		if end := strings.IndexByte(s[1:], '"'); end >= 0 {
			s = s[1 : end+1]
		} else {
			s = strings.Trim(s, `"`)
		}
	}

	s = strings.TrimSpace(s)

	// Strip trailing ",<signed-int>" icon index that appears after the final path separator.
	if lastComma := strings.LastIndexByte(s, ','); lastComma >= 0 {
		lastSep := strings.LastIndexAny(s, `\/`)
		if lastComma > lastSep && isSignedDigits(strings.TrimSpace(s[lastComma+1:])) {
			s = strings.TrimSpace(s[:lastComma])
		}
	}

	return strings.TrimSpace(strings.Trim(s, `"`))
}

func isSignedDigits(s string) bool {
	if s == "" {
		return false
	}
	if s[0] == '+' || s[0] == '-' {
		s = s[1:]
	}
	if s == "" {
		return false
	}
	for i := 0; i < len(s); i++ {
		if s[i] < '0' || s[i] > '9' {
			return false
		}
	}
	return true
}
