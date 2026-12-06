//go:build windows

package unlock

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"golang.org/x/sys/windows"
)

func isRemovableDrive(driveLetter string) bool {
	rootPtr, err := windows.UTF16PtrFromString(driveLetter + `\`)
	if err != nil {
		return false
	}
	return windows.GetDriveType(rootPtr) == windows.DRIVE_REMOVABLE
}

// FindBlockingProcesses returns processes holding open handles or loaded
// images on the given removable drive, excluding Engine DJ processes, the
// current process, and critical Windows system processes.
func FindBlockingProcesses(driveLetter string) ([]HandleInfo, error) {
	drive, err := ValidateDriveLetter(driveLetter)
	if err != nil {
		return nil, err
	}
	if !isRemovableDrive(drive) {
		return nil, fmt.Errorf("drive %s is not a removable drive", drive)
	}

	prefix := drive + `\`
	selfPID := uint32(os.Getpid())

	seen := make(map[uint32]bool)
	results := []HandleInfo{}
	addCandidate := func(pid uint32, name string) {
		if pid == 0 || pid == 4 || pid == selfPID || seen[pid] {
			return
		}
		if isProtectedProcessName(name) {
			return
		}
		seen[pid] = true
		results = append(results, HandleInfo{PID: pid, Name: name})
	}

	// 1. Restart Manager detection for real open file handles on the drive.
	for _, rmProc := range findRestartManagerProcesses(prefix) {
		addCandidate(rmProc.PID, rmProc.Name)
	}

	// 2. Process image and memory-mapped module scan using a single DOS map.
	pids, err := enumProcesses()
	if err != nil {
		return nil, err
	}
	dosMap := buildDosDeviceMap()

	for _, pid := range pids {
		if pid == 0 || pid == 4 || pid == selfPID || seen[pid] {
			continue
		}

		name, files := getProcessFiles(pid, dosMap)
		if name == "" || isProtectedProcessName(name) {
			continue
		}

		for _, f := range files {
			if strings.HasPrefix(strings.ToUpper(f), prefix) {
				addCandidate(pid, name)
				break
			}
		}
	}

	return results, nil
}

// KillProcesses terminates the given PIDs while enforcing safety guardrails:
// skips self PID, skips critical Windows system processes and whitelisted
// Engine DJ processes, and refuses to terminate any PID whose process image
// name cannot be verified.
func KillProcesses(pids []uint32) (killed int, errs []string) {
	selfPID := uint32(os.Getpid())
	for _, pid := range pids {
		if pid == 0 || pid == 4 || pid == selfPID {
			continue
		}

		h, err := windows.OpenProcess(
			windows.PROCESS_TERMINATE|windows.PROCESS_QUERY_LIMITED_INFORMATION|windows.SYNCHRONIZE,
			false, pid,
		)
		if err != nil {
			errs = append(errs, fmt.Sprintf("PID %d: open failed: %v", pid, err))
			continue
		}

		exePath, err := queryProcessImageName(h)
		if err != nil || exePath == "" {
			_ = windows.CloseHandle(h)
			errs = append(errs, fmt.Sprintf("PID %d: skipped because executable name could not be verified: %v", pid, err))
			continue
		}

		exeName := strings.ToLower(filepath.Base(exePath))
		if isProtectedProcessName(exeName) {
			_ = windows.CloseHandle(h)
			continue
		}

		err = windows.TerminateProcess(h, 1)
		if err == nil {
			_, _ = windows.WaitForSingleObject(h, 3000)
		}
		_ = windows.CloseHandle(h)
		if err != nil {
			errs = append(errs, fmt.Sprintf("PID %d (%s): terminate failed: %v", pid, exeName, err))
		} else {
			killed++
		}
	}
	return killed, errs
}

// KillProcessesOnDrive validates that driveLetter is a single removable drive
// letter before terminating the specified PIDs.
func KillProcessesOnDrive(driveLetter string, pids []uint32) (int, []string, error) {
	drive, err := ValidateDriveLetter(driveLetter)
	if err != nil {
		return 0, nil, err
	}
	if !isRemovableDrive(drive) {
		return 0, nil, fmt.Errorf("drive %s is not a removable drive", drive)
	}
	killed, errs := KillProcesses(pids)
	return killed, errs, nil
}

// FindRemovableDriveWithLibrary scans for removable drives (USB/SD) that contain
// an Engine Library folder. Returns the first match, or empty string if none found.
func FindRemovableDriveWithLibrary() string {
	for c := 'A'; c <= 'Z'; c++ {
		drive := string(c) + ":"
		driveRoot := drive + `\`

		if !isRemovableDrive(drive) {
			continue
		}

		if DriveHasEngineLibrary(driveRoot) {
			return drive
		}
	}
	return ""
}
