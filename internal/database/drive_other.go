//go:build !windows

package database

import (
	"os"
	"path/filepath"
	"strings"
)

// listMountedDrives returns nil on non-Windows platforms where Windows drive
// letters do not exist.
func listMountedDrives() []string {
	return nil
}

// desktopMusicDirs returns the candidate desktop Music folders where Engine DJ
// stores its default local library ("Engine Library/Database2/m.db").
func desktopMusicDirs() []string {
	var dirs []string
	seen := make(map[string]struct{})
	addDir := func(d string) {
		d = strings.TrimSpace(d)
		if d == "" {
			return
		}
		cleaned := filepath.Clean(d)
		if _, ok := seen[cleaned]; ok {
			return
		}
		seen[cleaned] = struct{}{}
		dirs = append(dirs, cleaned)
	}

	if userProfile := os.Getenv("USERPROFILE"); userProfile != "" {
		addDir(filepath.Join(userProfile, "Music"))
	}
	if home, err := os.UserHomeDir(); err == nil && home != "" {
		addDir(filepath.Join(home, "Music"))
	}
	return dirs
}

// isReparsePoint reports whether path is a symbolic link on non-Windows systems.
func isReparsePoint(path string) (bool, error) {
	info, err := os.Lstat(path)
	if err != nil {
		return false, err
	}
	return info.Mode()&os.ModeSymlink != 0, nil
}
