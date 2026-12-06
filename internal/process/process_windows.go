//go:build windows

package process

import (
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"syscall"
	"time"
	"unsafe"

	"golang.org/x/sys/windows"
)

const defaultKillWaitTimeout = 5 * time.Second

var (
	modUser32              = windows.NewLazySystemDLL("user32.dll")
	procSendMessageTimeout = modUser32.NewProc("SendMessageTimeoutW")
)

func FindRunningExesInDir(dir string) ([]ProcessInfo, error) {
	exes, err := os.ReadDir(dir)
	if err != nil {
		return nil, fmt.Errorf("failed to read directory: %w", err)
	}

	var exeNames []string
	for _, f := range exes {
		if !f.IsDir() && strings.HasSuffix(strings.ToLower(f.Name()), ".exe") {
			exeNames = append(exeNames, f.Name())
		}
	}
	if len(exeNames) == 0 {
		return []ProcessInfo{}, nil
	}

	pids, err := enumProcesses()
	if err != nil {
		return nil, err
	}

	running := []ProcessInfo{}
	for _, pid := range pids {
		if pid == 0 {
			continue
		}
		procInfo, err := getProcessInfo(pid)
		if err != nil || procInfo.ExePath == "" {
			continue
		}

		if matched, ok := matchExeInDir(procInfo.ExePath, dir, exeNames); ok {
			running = append(running, ProcessInfo{
				Name:    matched,
				PID:     pid,
				ExePath: procInfo.ExePath,
			})
		}
	}

	return running, nil
}

// KillProcess terminates pid and waits up to 5 seconds for process exit.
func KillProcess(pid uint32) error {
	return KillProcessAndWait(pid, defaultKillWaitTimeout)
}

// KillProcessAndWait terminates pid using minimal permissions
// (PROCESS_TERMINATE | SYNCHRONIZE) and waits up to timeout for exit.
func KillProcessAndWait(pid uint32, timeout time.Duration) error {
	if pid == 0 || pid == uint32(os.Getpid()) {
		return fmt.Errorf("refusing to terminate invalid or current process %d", pid)
	}

	handle, err := windows.OpenProcess(windows.PROCESS_TERMINATE|windows.SYNCHRONIZE, false, pid)
	if err != nil {
		return fmt.Errorf("failed to open process %d: %w", pid, err)
	}
	defer windows.CloseHandle(handle)

	if err := windows.TerminateProcess(handle, 1); err != nil {
		// If the process already exited concurrently, treat it as terminated.
		if ev, _ := windows.WaitForSingleObject(handle, 0); ev == windows.WAIT_OBJECT_0 {
			return nil
		}
		return fmt.Errorf("failed to terminate process %d: %w", pid, err)
	}

	var waitMs uint32
	if timeout > 0 {
		ms := timeout / time.Millisecond
		if ms == 0 {
			ms = 1
		}
		if ms > time.Duration(windows.INFINITE-1) {
			waitMs = windows.INFINITE - 1
		} else {
			waitMs = uint32(ms)
		}
	}

	ev, err := windows.WaitForSingleObject(handle, waitMs)
	switch ev {
	case windows.WAIT_OBJECT_0:
		return nil
	case uint32(windows.WAIT_TIMEOUT):
		return fmt.Errorf("timed out waiting for process %d to exit", pid)
	default:
		return fmt.Errorf("failed waiting for process %d to exit: %w", pid, err)
	}
}

func RefreshSystemSettings() error {
	if err := procSendMessageTimeout.Find(); err != nil {
		return fmt.Errorf("SendMessageTimeoutW unavailable: %w", err)
	}

	const (
		hwndBroadcast   = uintptr(0xFFFF)
		wmSettingChange = uintptr(0x001A)
		smtoAbortIfHung = uintptr(0x0002)
	)

	envPtr, err := windows.UTF16PtrFromString("Environment")
	if err != nil {
		return err
	}
	intlPtr, err := windows.UTF16PtrFromString("intl")
	if err != nil {
		return err
	}

	_, _, _ = procSendMessageTimeout.Call(
		hwndBroadcast,
		wmSettingChange,
		0,
		uintptr(unsafe.Pointer(envPtr)),
		smtoAbortIfHung,
		5000,
		0,
	)

	_, _, _ = procSendMessageTimeout.Call(
		hwndBroadcast,
		wmSettingChange,
		0,
		uintptr(unsafe.Pointer(intlPtr)),
		smtoAbortIfHung,
		5000,
		0,
	)

	return nil
}

type processDetail struct {
	Name    string
	ExePath string
}

func getProcessInfo(pid uint32) (processDetail, error) {
	var detail processDetail

	handle, err := windows.OpenProcess(windows.PROCESS_QUERY_LIMITED_INFORMATION, false, pid)
	if err != nil {
		return detail, fmt.Errorf("cannot open process: %w", err)
	}
	defer windows.CloseHandle(handle)

	exePath, err := queryFullProcessImageName(handle)
	if err != nil || exePath == "" {
		return detail, fmt.Errorf("cannot query process image name: %w", err)
	}

	detail.ExePath = exePath
	detail.Name = filepath.Base(exePath)
	return detail, nil
}

func queryFullProcessImageName(handle windows.Handle) (string, error) {
	size := uint32(1024)
	for {
		buf := make([]uint16, size)
		n := size
		err := windows.QueryFullProcessImageName(handle, 0, &buf[0], &n)
		if err == nil {
			return windows.UTF16ToString(buf[:n]), nil
		}
		if errors.Is(err, windows.ERROR_INSUFFICIENT_BUFFER) && size < 32768 {
			size *= 2
			continue
		}
		return "", err
	}
}

func enumProcesses() ([]uint32, error) {
	pids := make([]uint32, 4096)
	for {
		var cbNeeded uint32
		if err := windows.EnumProcesses(pids, &cbNeeded); err != nil {
			return nil, fmt.Errorf("EnumProcesses failed: %w", err)
		}
		count := int(cbNeeded / 4)
		if count < len(pids) || len(pids) >= 1<<20 {
			if count > len(pids) {
				count = len(pids)
			}
			return pids[:count], nil
		}
		pids = make([]uint32, len(pids)*2)
	}
}

func systemExecutable(relParts ...string) string {
	sysRoot := strings.TrimSpace(os.Getenv("SystemRoot"))
	if isSafeSystemRoot(sysRoot) {
		candidate := filepath.Join(append([]string{filepath.Clean(sysRoot)}, relParts...)...)
		if fi, err := os.Stat(candidate); err == nil && !fi.IsDir() {
			return candidate
		}
	}
	return relParts[len(relParts)-1]
}

func OpenControlPanel() error {
	cmd := exec.Command(systemExecutable("System32", "control.exe"), "intl.cpl")
	cmd.SysProcAttr = &syscall.SysProcAttr{HideWindow: true}
	if err := cmd.Start(); err != nil {
		return err
	}
	if cmd.Process != nil {
		_ = cmd.Process.Release()
	}
	return nil
}

// OpenDirectory opens the given directory in Windows Explorer. If path points
// to a file, its containing folder is opened with the file selected.
func OpenDirectory(path string) error {
	if path == "" {
		return fmt.Errorf("empty path")
	}
	info, err := os.Stat(path)
	if err != nil {
		return err
	}
	explorerExe := systemExecutable("explorer.exe")
	var cmd *exec.Cmd
	if info.IsDir() {
		cmd = exec.Command(explorerExe, path)
	} else {
		// File: open its folder and select it.
		cmd = exec.Command(explorerExe, "/select,", path)
	}
	cmd.SysProcAttr = &syscall.SysProcAttr{HideWindow: true}
	if err := cmd.Start(); err != nil {
		return err
	}
	if cmd.Process != nil {
		_ = cmd.Process.Release()
	}
	return nil
}
