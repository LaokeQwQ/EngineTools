//go:build windows

package storage

import (
	"errors"
	"os"
	"strings"

	"golang.org/x/sys/windows"
)

// isReparsePoint reports whether path is an unsafe Windows reparse point
// (NTFS junction, symbolic link, name surrogate, or unknown tag).
// Non-surrogate OneDrive Known Folder Move cloud files (IO_REPARSE_TAG_CLOUD*)
// and NTFS data deduplication (IO_REPARSE_TAG_DEDUP) are explicitly permitted.
// Any error inspecting the reparse tag fails closed (returns true).
func isReparsePoint(path string) (bool, error) {
	p16, err := windows.UTF16PtrFromString(path)
	if err != nil {
		return false, err
	}
	attrs, err := windows.GetFileAttributes(p16)
	if err != nil {
		if errors.Is(err, os.ErrNotExist) ||
			errors.Is(err, windows.ERROR_FILE_NOT_FOUND) ||
			errors.Is(err, windows.ERROR_PATH_NOT_FOUND) {
			return false, nil
		}
		return false, err
	}
	if attrs&windows.FILE_ATTRIBUTE_REPARSE_POINT == 0 {
		return false, nil
	}

	// Inspect the reparse tag via FindFirstFile on the path without trailing slashes.
	trimmed := strings.TrimRight(path, `\/`)
	checkWild := strings.TrimPrefix(trimmed, `\\?\`)
	if trimmed == "" || strings.ContainsAny(checkWild, "*?") {
		return true, nil
	}
	findPtr, err := windows.UTF16PtrFromString(trimmed)
	if err != nil {
		return true, nil
	}
	var fd windows.Win32finddata
	h, err := windows.FindFirstFile(findPtr, &fd)
	if err != nil {
		// Fail closed if we cannot positively verify the reparse tag.
		return true, nil
	}
	_ = windows.FindClose(h)

	if fd.FileAttributes&windows.FILE_ATTRIBUTE_REPARSE_POINT == 0 {
		return false, nil
	}
	if isAllowedNonSurrogateReparseTag(fd.Reserved0) {
		return false, nil
	}
	return true, nil
}
