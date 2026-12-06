//go:build windows

package uifix

import (
	"bytes"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"sync/atomic"
	"time"
	"unsafe"

	"golang.org/x/sys/windows"
)

func (m *Manager) Install(directory string) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	if !isLocalWindowsPath(directory) {
		return errors.New("Engine DJ installation path must be an absolute local drive path")
	}
	if pid, err := findEngine(directory); err != nil {
		return err
	} else if pid != 0 {
		return errors.New("Close Engine DJ before installing the cache")
	}
	target := filepath.Join(directory, "version.dll")
	previous, err := readLimitedFile(target, maxProxyFileSize)
	exists := err == nil
	if err != nil && !os.IsNotExist(err) {
		return err
	}
	if exists {
		if _, err = parseProxy(previous); err != nil {
			return err
		}
	}
	profile, err := matchBuild(directory)
	if err != nil {
		return err
	}
	if profile.Automatic && !profile.Cached {
		dll, cleanup, err := extractProbeDLL()
		if err != nil {
			return err
		}
		defer cleanup()
		if err = checkAutomaticABI(directory, dll, profile); err != nil {
			return err
		}
		if err = saveVerifiedCompatibility(directory, profile); err != nil {
			return fmt.Errorf("Save compatibility result: %w", err)
		}
	}
	data, err := makeProxy(profile)
	if err != nil {
		return err
	}
	file, err := os.CreateTemp(directory, ".enginetools-proxy-*.tmp")
	if err != nil {
		return err
	}
	defer os.Remove(file.Name())
	if _, err = file.Write(data); err != nil {
		file.Close()
		return err
	}
	if err = file.Sync(); err != nil {
		file.Close()
		return err
	}
	if err = file.Close(); err != nil {
		return err
	}
	if pid, err := findEngine(directory); err != nil {
		return err
	} else if pid != 0 {
		return errors.New("Engine DJ started during installation; close it and retry")
	}
	if exists {
		if err := removeOwnedProxy(target, previous); err != nil {
			return err
		}
	}
	from, err := windows.UTF16PtrFromString(file.Name())
	if err != nil {
		return err
	}
	to, err := windows.UTF16PtrFromString(target)
	if err != nil {
		return err
	}
	if err = windows.MoveFileEx(from, to, windows.MOVEFILE_WRITE_THROUGH); err != nil {
		if exists {
			return fmt.Errorf("Previous EngineTools DLL removed, but replacement failed; close Engine DJ and retry: %w", err)
		}
		return err
	}
	return nil
}

func (m *Manager) Uninstall(directory string) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	if !isLocalWindowsPath(directory) {
		return errors.New("Engine DJ installation path must be an absolute local drive path")
	}
	if pid, err := findEngine(directory); err != nil {
		return err
	} else if pid != 0 {
		return errors.New("Close Engine DJ before uninstalling the cache")
	}
	target := filepath.Join(directory, "version.dll")
	err := removeOwnedProxy(target, nil)
	if os.IsNotExist(err) {
		return nil
	}
	return err
}

// Validate and mark the same file for deletion using exclusive sharing so any
// concurrent reader (such as antivirus scanning) fails cleanly before setting
// FileDispositionInfo, avoiding a STATUS_DELETE_PENDING replacement window.
func removeOwnedProxy(path string, expected []byte) error {
	name, err := windows.UTF16PtrFromString(path)
	if err != nil {
		return err
	}
	const maxAttempts = 3
	var handle windows.Handle
	for attempt := 0; attempt < maxAttempts; attempt++ {
		handle, err = windows.CreateFile(
			name,
			windows.GENERIC_READ|windows.DELETE,
			0,
			nil,
			windows.OPEN_EXISTING,
			windows.FILE_FLAG_OPEN_REPARSE_POINT,
			0,
		)
		if err == nil {
			break
		}
		if !errors.Is(err, windows.ERROR_SHARING_VIOLATION) || attempt == maxAttempts-1 {
			return err
		}
		time.Sleep(50 * time.Millisecond)
	}
	var info windows.ByHandleFileInformation
	if err := windows.GetFileInformationByHandle(handle, &info); err != nil {
		windows.CloseHandle(handle)
		return err
	}
	if info.FileAttributes&(windows.FILE_ATTRIBUTE_REPARSE_POINT|windows.FILE_ATTRIBUTE_DIRECTORY) != 0 {
		windows.CloseHandle(handle)
		return errors.New("version.dll is a reparse point or directory; refusing to change it")
	}
	file := os.NewFile(uintptr(handle), path)
	defer file.Close()
	data, err := io.ReadAll(io.LimitReader(file, maxProxyFileSize+1))
	if err != nil {
		return err
	}
	if int64(len(data)) > maxProxyFileSize {
		return errors.New("Unrecognized version.dll; refusing to change it")
	}
	if _, err = parseProxy(data); err != nil {
		return err
	}
	if expected != nil && !bytes.Equal(data, expected) {
		return errors.New("version.dll changed during installation; file left unchanged")
	}
	deleteFile := byte(1) // FILE_DISPOSITION_INFO.DeleteFile is a Win32 BOOLEAN.
	return windows.SetFileInformationByHandle(handle, windows.FileDispositionInfo, &deleteFile, 1)
}

func readStandalone(pid uint32, state *State) bool {
	name, err := windows.UTF16PtrFromString(fmt.Sprintf("Local\\EngineToolsCache-%d", pid))
	if err != nil {
		return false
	}
	raw, _, _ := kernel.NewProc("OpenFileMappingW").Call(windows.FILE_MAP_READ, 0, uintptr(unsafe.Pointer(name)))
	if raw == 0 {
		return false
	}
	handle := windows.Handle(raw)
	defer windows.CloseHandle(handle)
	view, addr, err := mapViewOfFileBytes(handle, windows.FILE_MAP_READ, cacheSharedWords*8)
	if err != nil {
		return false
	}
	defer windows.UnmapViewOfFile(addr)
	load := func(i int) uint64 {
		return atomic.LoadUint64((*uint64)(unsafe.Pointer(&view[i*8])))
	}
	return parseStandaloneWords(pid, load, state)
}
