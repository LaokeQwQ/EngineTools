//go:build windows

package database

import (
	"os"
	"path/filepath"
	"strings"

	"golang.org/x/sys/windows"
)

// listMountedDrives returns mounted local fixed and removable drive letters
// (e.g. "C:", "D:"), filtering out optical drives (DRIVE_CDROM), network
// shares (DRIVE_REMOTE), and unready volumes that can stall directory probes.
func listMountedDrives() []string {
	mask, err := windows.GetLogicalDrives()
	if err != nil {
		var drives []string
		for c := 'A'; c <= 'Z'; c++ {
			drive := string(c) + ":"
			if isFixedOrRemovableDrive(drive) {
				if _, statErr := os.Stat(drive + `\`); statErr == nil {
					drives = append(drives, drive)
				}
			}
		}
		return drives
	}

	var drives []string
	for i := 0; i < 26; i++ {
		if mask&(1<<uint(i)) == 0 {
			continue
		}
		drive := string(rune('A'+i)) + ":"
		if isFixedOrRemovableDrive(drive) {
			drives = append(drives, drive)
		}
	}
	return drives
}

func isFixedOrRemovableDrive(drive string) bool {
	rootPtr, err := windows.UTF16PtrFromString(drive + `\`)
	if err != nil {
		return false
	}
	dt := windows.GetDriveType(rootPtr)
	return dt == windows.DRIVE_FIXED || dt == windows.DRIVE_REMOVABLE
}

// desktopMusicDirs returns the candidate desktop Music folders where Engine DJ
// 2.x–5.x stores its default local library ("Engine Library\Database2\m.db").
func desktopMusicDirs() []string {
	var dirs []string
	seen := make(map[string]struct{})
	addDir := func(d string) {
		d = strings.TrimSpace(d)
		if d == "" {
			return
		}
		cleaned := filepath.Clean(d)
		key := strings.ToLower(cleaned)
		if _, ok := seen[key]; ok {
			return
		}
		seen[key] = struct{}{}
		dirs = append(dirs, cleaned)
	}

	if musicDir, err := windows.KnownFolderPath(windows.FOLDERID_Music, 0); err == nil && musicDir != "" {
		addDir(musicDir)
	}
	if userProfile := os.Getenv("USERPROFILE"); userProfile != "" {
		addDir(filepath.Join(userProfile, "Music"))
	} else if home, err := os.UserHomeDir(); err == nil && home != "" {
		addDir(filepath.Join(home, "Music"))
	}
	return dirs
}

// isReparsePoint reports whether path is a symlink, junction, or other NTFS
// reparse point.
func isReparsePoint(path string) (bool, error) {
	ptr, err := windows.UTF16PtrFromString(path)
	if err != nil {
		return false, err
	}
	attrs, err := windows.GetFileAttributes(ptr)
	if err != nil {
		return false, err
	}
	return attrs&windows.FILE_ATTRIBUTE_REPARSE_POINT != 0, nil
}
