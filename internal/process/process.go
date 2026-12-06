package process

import (
	"path/filepath"
	"strings"
)

type ProcessInfo struct {
	Name    string `json:"name"`
	PID     uint32 `json:"pid"`
	ExePath string `json:"exePath"`
}

// normalizedDirPrefix cleans dir and ensures it terminates with a single path
// separator ("/") for case-insensitive directory boundary checks.
func normalizedDirPrefix(dir string) string {
	cleaned := filepath.Clean(strings.TrimSpace(dir))
	if cleaned == "" || cleaned == "." {
		return ""
	}
	slashed := strings.ReplaceAll(cleaned, `\`, "/")
	slashed = strings.TrimRight(slashed, "/")
	if slashed == "" {
		return "/"
	}
	return strings.ToLower(slashed) + "/"
}

// matchExeInDir checks whether exePath resides strictly within dir and has a
// basename present in exeNames. It never falls back to matching by basename
// alone when exePath is empty or located in a different directory.
func matchExeInDir(exePath, dir string, exeNames []string) (string, bool) {
	if strings.TrimSpace(exePath) == "" || len(exeNames) == 0 {
		return "", false
	}
	prefix := normalizedDirPrefix(dir)
	if prefix == "" {
		return "", false
	}
	normExe := strings.ToLower(strings.ReplaceAll(filepath.Clean(strings.TrimSpace(exePath)), `\`, "/"))
	if !strings.HasPrefix(normExe, prefix) {
		return "", false
	}
	base := pathBase(exePath)
	for _, exe := range exeNames {
		if strings.EqualFold(base, exe) {
			return exe, true
		}
	}
	return "", false
}

func pathBase(p string) string {
	p = strings.TrimRight(p, `\/`)
	if i := strings.LastIndexAny(p, `\/`); i >= 0 {
		return p[i+1:]
	}
	return p
}

// isSafeSystemRoot reports whether root is a non-empty local absolute path,
// rejecting UNC (\\, //, \/, /\) and NT namespace (\??\) prefixes.
func isSafeSystemRoot(root string) bool {
	root = strings.TrimSpace(root)
	if root == "" {
		return false
	}
	if len(root) >= 2 && (root[0] == '\\' || root[0] == '/') && (root[1] == '\\' || root[1] == '/') {
		return false
	}
	if strings.HasPrefix(root, `\??\`) || strings.HasPrefix(root, `/??/`) {
		return false
	}
	return filepath.IsAbs(root)
}
