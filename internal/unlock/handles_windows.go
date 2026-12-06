//go:build windows

package unlock

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"unsafe"

	"golang.org/x/sys/windows"
)

var (
	modPsapi              = windows.NewLazySystemDLL("psapi.dll")
	procGetMappedFileName = modPsapi.NewProc("GetMappedFileNameW")

	modRstrtmgr             = windows.NewLazySystemDLL("rstrtmgr.dll")
	procRmStartSession      = modRstrtmgr.NewProc("RmStartSession")
	procRmRegisterResources = modRstrtmgr.NewProc("RmRegisterResources")
	procRmGetList           = modRstrtmgr.NewProc("RmGetList")
	procRmEndSession        = modRstrtmgr.NewProc("RmEndSession")
)

const (
	cchRmMaxAppName   = 255
	cchRmMaxSvcName   = 63
	cchRmSessionKey   = 32
	rmErrorMoreData   = 234
	rmAppTypeExplorer = 4    // RmExplorer
	rmAppTypeCritical = 1000 // RmCritical
	maxRMFilesToScan  = 256
)

type rmUniqueProcess struct {
	ProcessID        uint32
	ProcessStartTime windows.Filetime
}

type rmProcessInfo struct {
	Process          rmUniqueProcess
	AppName          [cchRmMaxAppName + 1]uint16
	ServiceShortName [cchRmMaxSvcName + 1]uint16
	ApplicationType  uint32
	AppStatus        uint32
	TSSessionID      uint32
	Restartable      int32
}

// Compile-time ABI layout check matching Win32 RM_PROCESS_INFO (668 bytes).
var _ [668]byte = [unsafe.Sizeof(rmProcessInfo{})]byte{}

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

// buildDosDeviceMap queries QueryDosDevice once per scan for drives A:..Z:.
func buildDosDeviceMap() map[string]string {
	dosMap := make(map[string]string, 26)
	target := make([]uint16, 1024)
	for c := 'A'; c <= 'Z'; c++ {
		drive := string(c) + ":"
		drivePtr, err := windows.UTF16PtrFromString(drive)
		if err != nil {
			continue
		}
		n, err := windows.QueryDosDevice(drivePtr, &target[0], uint32(len(target)))
		if err != nil || n == 0 {
			continue
		}
		deviceName := windows.UTF16ToString(target[:n])
		if deviceName != "" {
			dosMap[drive] = deviceName
		}
	}
	return dosMap
}

func queryProcessImageName(h windows.Handle) (string, error) {
	size := uint32(1024)
	for {
		buf := make([]uint16, size)
		n := size
		err := windows.QueryFullProcessImageName(h, 0, &buf[0], &n)
		if err == nil {
			if n == 0 {
				return "", fmt.Errorf("empty process image name")
			}
			return windows.UTF16ToString(buf[:n]), nil
		}
		if errors.Is(err, windows.ERROR_INSUFFICIENT_BUFFER) && size < 32768 {
			size *= 2
			continue
		}
		return "", err
	}
}

// getProcessFiles inspects a process executable path and its loaded/mapped
// modules using psapi.dll!GetMappedFileNameW and a prebuilt DOS device map.
func getProcessFiles(pid uint32, dosMap map[string]string) (exeName string, files []string) {
	h, err := windows.OpenProcess(
		windows.PROCESS_QUERY_INFORMATION|windows.PROCESS_VM_READ,
		false, pid,
	)
	if err != nil {
		// Fall back to limited query for image path only.
		h, err = windows.OpenProcess(windows.PROCESS_QUERY_LIMITED_INFORMATION, false, pid)
		if err != nil {
			return "", nil
		}
		defer windows.CloseHandle(h)
		exePath, err := queryProcessImageName(h)
		if err != nil || exePath == "" {
			return "", nil
		}
		return filepath.Base(exePath), []string{exePath}
	}
	defer windows.CloseHandle(h)

	exePath, err := queryProcessImageName(h)
	if err != nil || exePath == "" {
		return "", nil
	}
	exeName = filepath.Base(exePath)
	files = append(files, exePath)

	if err := procGetMappedFileName.Find(); err != nil {
		return exeName, files
	}

	var modules [1024]windows.Handle
	var cbNeeded uint32
	err = windows.EnumProcessModulesEx(
		h,
		&modules[0],
		uint32(len(modules))*uint32(unsafe.Sizeof(modules[0])),
		&cbNeeded,
		windows.LIST_MODULES_ALL,
	)
	if err != nil {
		return exeName, files
	}

	modCount := cbNeeded / uint32(unsafe.Sizeof(modules[0]))
	if modCount > uint32(len(modules)) {
		modCount = uint32(len(modules))
	}

	var modPath [1024]uint16
	for i := uint32(0); i < modCount; i++ {
		r, _, _ := procGetMappedFileName.Call(
			uintptr(h),
			uintptr(modules[i]),
			uintptr(unsafe.Pointer(&modPath[0])),
			uintptr(len(modPath)),
		)
		if r > 0 && r <= uintptr(len(modPath)) {
			p := windows.UTF16ToString(modPath[:r])
			if resolved := resolveDevicePathWithMap(p, dosMap); resolved != "" {
				files = append(files, resolved)
			}
		}
	}

	return exeName, files
}

// collectDriveCandidateFiles gathers key Engine DJ database files plus a
// bounded set of shallow regular files on the removable volume for Restart
// Manager open-handle queries.
func collectDriveCandidateFiles(driveRoot string) []string {
	seen := make(map[string]struct{})
	var candidates []string
	addIfRegular := func(p string) {
		if len(candidates) >= maxRMFilesToScan {
			return
		}
		key := strings.ToLower(p)
		if _, ok := seen[key]; ok {
			return
		}
		fi, err := os.Lstat(p)
		if err != nil || !fi.Mode().IsRegular() || fi.Mode()&(os.ModeSymlink|os.ModeIrregular) != 0 {
			return
		}
		seen[key] = struct{}{}
		candidates = append(candidates, p)
	}

	// Prioritize known Engine DJ database and journal/WAL files.
	knownRel := []string{
		filepath.Join("Engine Library", "Database2", "m.db"),
		filepath.Join("Engine Library", "Database2", "m.db-wal"),
		filepath.Join("Engine Library", "Database2", "m.db-shm"),
		filepath.Join("Engine Library", "Database2", "m.db-journal"),
		filepath.Join("Engine Library", "Database2", "p.db"),
		filepath.Join("Engine Library", "Database2", "p.db-wal"),
		filepath.Join("Engine Library", "Database2", "p.db-shm"),
		filepath.Join("Engine Library", "Database2", "hm.db"),
		filepath.Join("Engine Library", "Database2", "stm.db"),
		filepath.Join("Engine Library", "Database", "m.db"),
		filepath.Join("Engine Library", "m.db"),
	}
	for _, rel := range knownRel {
		addIfRegular(filepath.Join(driveRoot, rel))
	}

	// Shallowly scan Engine Library and drive root (bounded depth & count).
	walkBounded := func(root string, maxDepth int) {
		if len(candidates) >= maxRMFilesToScan {
			return
		}
		cleanRoot := filepath.Clean(root)
		_ = filepath.WalkDir(cleanRoot, func(path string, d fs.DirEntry, err error) error {
			if err != nil {
				return nil
			}
			if len(candidates) >= maxRMFilesToScan {
				return fs.SkipAll
			}
			if d.Type()&(os.ModeSymlink|os.ModeIrregular) != 0 {
				if d.IsDir() {
					return filepath.SkipDir
				}
				return nil
			}
			rel, relErr := filepath.Rel(cleanRoot, path)
			if relErr != nil {
				return nil
			}
			if d.IsDir() {
				if rel == "." {
					return nil
				}
				depth := strings.Count(rel, string(filepath.Separator)) + 1
				if depth > maxDepth {
					return filepath.SkipDir
				}
				return nil
			}
			addIfRegular(path)
			return nil
		})
	}

	walkBounded(filepath.Join(driveRoot, "Engine Library"), 3)
	walkBounded(driveRoot, 1)

	return candidates
}

// findRestartManagerProcesses queries the Windows Restart Manager API to find
// processes holding open file handles on key files of the removable drive.
func findRestartManagerProcesses(driveRoot string) []HandleInfo {
	if procRmStartSession.Find() != nil ||
		procRmRegisterResources.Find() != nil ||
		procRmGetList.Find() != nil ||
		procRmEndSession.Find() != nil {
		return nil
	}

	files := collectDriveCandidateFiles(driveRoot)
	if len(files) == 0 {
		return nil
	}

	var sessionHandle uint32
	var sessionKey [cchRmSessionKey + 1]uint16
	r, _, _ := procRmStartSession.Call(
		uintptr(unsafe.Pointer(&sessionHandle)),
		0,
		uintptr(unsafe.Pointer(&sessionKey[0])),
	)
	if r != 0 {
		return nil
	}
	defer procRmEndSession.Call(uintptr(sessionHandle))

	filePtrs := make([]*uint16, 0, len(files))
	for _, f := range files {
		p, err := windows.UTF16PtrFromString(f)
		if err != nil {
			continue
		}
		filePtrs = append(filePtrs, p)
	}
	if len(filePtrs) == 0 {
		return nil
	}

	r, _, _ = procRmRegisterResources.Call(
		uintptr(sessionHandle),
		uintptr(len(filePtrs)),
		uintptr(unsafe.Pointer(&filePtrs[0])),
		0,
		0,
		0,
		0,
	)
	runtime.KeepAlive(filePtrs)
	if r != 0 {
		return nil
	}

	var procInfoNeeded uint32
	var procInfoCount uint32 = 16
	var rebootReasons uint32
	infos := make([]rmProcessInfo, procInfoCount)

	for attempt := 0; attempt < 4; attempt++ {
		count := uint32(len(infos))
		r, _, _ = procRmGetList.Call(
			uintptr(sessionHandle),
			uintptr(unsafe.Pointer(&procInfoNeeded)),
			uintptr(unsafe.Pointer(&count)),
			uintptr(unsafe.Pointer(&infos[0])),
			uintptr(unsafe.Pointer(&rebootReasons)),
		)
		if r == 0 {
			procInfoCount = count
			break
		}
		if r == rmErrorMoreData && procInfoNeeded > 0 {
			if procInfoNeeded > 4096 {
				procInfoNeeded = 4096
			}
			infos = make([]rmProcessInfo, procInfoNeeded)
			continue
		}
		return nil
	}
	if r != 0 || procInfoCount == 0 {
		return nil
	}

	results := make([]HandleInfo, 0, procInfoCount)
	for i := uint32(0); i < procInfoCount && int(i) < len(infos); i++ {
		if infos[i].ApplicationType == rmAppTypeExplorer || infos[i].ApplicationType == rmAppTypeCritical {
			continue
		}
		pid := infos[i].Process.ProcessID
		if pid == 0 || pid == 4 {
			continue
		}
		h, err := windows.OpenProcess(windows.PROCESS_QUERY_LIMITED_INFORMATION, false, pid)
		if err != nil {
			continue
		}
		exePath, qErr := queryProcessImageName(h)
		_ = windows.CloseHandle(h)
		if qErr != nil || exePath == "" {
			continue
		}
		name := filepath.Base(exePath)
		if name == "" || isProtectedProcessName(name) {
			continue
		}
		results = append(results, HandleInfo{PID: pid, Name: name})
	}
	return results
}
