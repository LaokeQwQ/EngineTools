//go:build windows

package uifix

import (
	"errors"
	"path/filepath"
	"strings"
	"unsafe"

	"EngineTools/internal/process"
	"golang.org/x/sys/windows"
)

var (
	kernel = windows.NewLazySystemDLL("kernel32.dll")
	advapi = windows.NewLazySystemDLL("advapi32.dll")
)

// mapViewOfFileBytes maps an OS file-mapping view as a bounded byte slice.
// MapViewOfFile returns an OS-managed address outside the Go heap, so callers
// index the returned slice instead of performing raw uintptr arithmetic.
func mapViewOfFileBytes(handle windows.Handle, access uint32, size int) ([]byte, uintptr, error) {
	addr, err := windows.MapViewOfFile(handle, access, 0, 0, uintptr(size))
	if err != nil {
		return nil, 0, err
	}
	base := (*byte)(unsafe.Add(nil, addr))
	return unsafe.Slice(base, size), addr, nil
}

func findEngine(directory string) (uint32, error) {
	if directory == "" {
		return 0, nil
	}
	items, err := process.FindRunningExesInDir(directory)
	if err != nil {
		return 0, err
	}
	var pid uint32
	expected := filepath.Join(directory, "Engine DJ.exe")
	for _, item := range items {
		if strings.EqualFold(item.Name, "Engine DJ.exe") {
			if !strings.EqualFold(filepath.Clean(item.ExePath), filepath.Clean(expected)) {
				return 0, errors.New("Engine DJ is running from a different installation")
			}
			if pid != 0 {
				return 0, errors.New("Multiple Engine DJ processes are running")
			}
			pid = item.PID
		}
	}
	return pid, nil
}

func (m *Manager) Status(directory string) State {
	m.mu.Lock()
	defer m.mu.Unlock()
	state := State{Phase: "idle"}
	insp := m.evaluateInstallation(directory)
	state.Installed = insp.Installed
	state.InstallStatus = insp.Status
	state.InstallError = insp.Error
	state.ProxyVersion = insp.ProxyVersion
	pid, err := findEngine(directory)
	state.Running, state.PID = pid != 0, pid
	if pid != 0 {
		readStandalone(pid, &state)
	}
	if err != nil {
		state.Error = err.Error()
	}
	return state
}
