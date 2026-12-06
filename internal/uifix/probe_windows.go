//go:build windows

package uifix

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"syscall"
	"time"
	"unsafe"

	"golang.org/x/sys/windows"
)

const (
	maxQtProbeDLLSize       = 256 << 20
	disableMaxPrivilegeFlag = 0x1
	luaTokenFlag            = 0x4
)

var procCreateRestrictedToken = advapi.NewProc("CreateRestrictedToken")

func isCurrentTokenAdmin() bool {
	adminsSID, err := windows.CreateWellKnownSid(windows.WinBuiltinAdministratorsSid)
	if err != nil {
		return false
	}
	member, err := windows.GetCurrentProcessToken().IsMember(adminsSID)
	return err == nil && member
}

func isSafeRegularDirectory(path string) bool {
	if !isLocalWindowsPath(path) {
		return false
	}
	p, err := windows.UTF16PtrFromString(path)
	if err != nil {
		return false
	}
	attrs, err := windows.GetFileAttributes(p)
	if err != nil {
		return false
	}
	return attrs&windows.FILE_ATTRIBUTE_DIRECTORY != 0 && attrs&windows.FILE_ATTRIBUTE_REPARSE_POINT == 0
}

// createSecureProbeDir creates a fresh, uniquely named subdirectory with an
// explicit protected DACL that grants write/delete access only to Administrators
// and SYSTEM (plus Read+Execute for Authenticated Users so the de-elevated probe
// child process can read and load the probe DLL without being able to modify it).
func createSecureProbeDir() (string, *windows.SECURITY_DESCRIPTOR, error) {
	admin := isCurrentTokenAdmin()
	var sddl string
	var candidates []string

	if admin {
		sddl = "D:P(A;OICI;GA;;;BA)(A;OICI;GA;;;SY)(A;OICI;GRGX;;;AU)"
		if winDir, err := windows.GetSystemWindowsDirectory(); err == nil && winDir != "" {
			candidates = append(candidates, filepath.Join(winDir, "Temp"))
		}
		candidates = append(candidates, os.TempDir())
	} else {
		tokenUser, err := windows.GetCurrentProcessToken().GetTokenUser()
		if err != nil {
			return "", nil, fmt.Errorf("query current user SID for probe directory: %w", err)
		}
		sddl = fmt.Sprintf("D:P(A;OICI;GA;;;%s)(A;OICI;GA;;;BA)(A;OICI;GA;;;SY)", tokenUser.User.Sid.String())
		candidates = append(candidates, os.TempDir())
	}

	sd, err := windows.SecurityDescriptorFromString(sddl)
	if err != nil {
		return "", nil, fmt.Errorf("build probe directory security descriptor: %w", err)
	}
	sa := windows.SecurityAttributes{
		Length:             uint32(unsafe.Sizeof(windows.SecurityAttributes{})),
		SecurityDescriptor: sd,
	}

	var lastErr error
	for _, baseDir := range candidates {
		if !isSafeRegularDirectory(baseDir) {
			continue
		}
		var rnd [16]byte
		if _, err := rand.Read(rnd[:]); err != nil {
			return "", nil, err
		}
		dirPath := filepath.Join(baseDir, "enginetools-probe-"+hex.EncodeToString(rnd[:]))
		dirPtr, err := windows.UTF16PtrFromString(dirPath)
		if err != nil {
			lastErr = err
			continue
		}
		if err := windows.CreateDirectory(dirPtr, &sa); err != nil {
			lastErr = err
			continue
		}
		runtime.KeepAlive(sd)
		return dirPath, sd, nil
	}
	if lastErr == nil {
		lastErr = fmt.Errorf("no suitable temporary directory available")
	}
	return "", nil, fmt.Errorf("create secure probe directory: %w", lastErr)
}

// The installed proxy also exports the isolated ABI probe. Extract it into an
// ACL-protected temporary directory and remove both file and directory on exit.
func extractProbeDLL() (string, func(), error) {
	dirPath, sd, err := createSecureProbeDir()
	if err != nil {
		return "", nil, err
	}
	dllPath := filepath.Join(dirPath, "version-probe.dll")
	cleanup := func() {
		_ = os.Remove(dllPath)
		_ = os.Remove(dirPath)
	}
	dllPtr, err := windows.UTF16PtrFromString(dllPath)
	if err != nil {
		cleanup()
		return "", nil, err
	}
	sa := windows.SecurityAttributes{
		Length:             uint32(unsafe.Sizeof(windows.SecurityAttributes{})),
		SecurityDescriptor: sd,
	}
	handle, err := windows.CreateFile(
		dllPtr,
		windows.GENERIC_WRITE,
		0,
		&sa,
		windows.CREATE_NEW,
		windows.FILE_ATTRIBUTE_NORMAL|windows.FILE_FLAG_OPEN_REPARSE_POINT,
		0,
	)
	runtime.KeepAlive(sd)
	if err != nil {
		cleanup()
		return "", nil, fmt.Errorf("create probe DLL: %w", err)
	}
	file := os.NewFile(uintptr(handle), dllPath)
	if _, err = file.Write(proxyBinary); err != nil {
		_ = file.Close()
		cleanup()
		return "", nil, err
	}
	if err = file.Sync(); err != nil {
		_ = file.Close()
		cleanup()
		return "", nil, err
	}
	if err = file.Close(); err != nil {
		cleanup()
		return "", nil, err
	}
	return dllPath, cleanup, nil
}

// openAndVerifyFile opens a regular, non-reparse-point file with FILE_SHARE_READ
// only (blocking write/delete/rename) and verifies its SHA-256 digest while
// keeping the handle open across subsequent LoadLibraryEx calls.
func openAndVerifyFile(path string, expected [32]byte, maxSize int64) (windows.Handle, error) {
	pathPtr, err := windows.UTF16PtrFromString(path)
	if err != nil {
		return 0, err
	}
	handle, err := windows.CreateFile(
		pathPtr,
		windows.GENERIC_READ,
		windows.FILE_SHARE_READ,
		nil,
		windows.OPEN_EXISTING,
		windows.FILE_FLAG_OPEN_REPARSE_POINT,
		0,
	)
	if err != nil {
		return 0, err
	}
	closeOnErr := true
	defer func() {
		if closeOnErr {
			_ = windows.CloseHandle(handle)
		}
	}()

	var info windows.ByHandleFileInformation
	if err := windows.GetFileInformationByHandle(handle, &info); err != nil {
		return 0, err
	}
	if info.FileAttributes&(windows.FILE_ATTRIBUTE_REPARSE_POINT|windows.FILE_ATTRIBUTE_DIRECTORY) != 0 {
		return 0, fmt.Errorf("refusing to load reparse point or directory: %s", filepath.Base(path))
	}
	size := (int64(info.FileSizeHigh) << 32) | int64(info.FileSizeLow)
	if size <= 0 || size > maxSize {
		return 0, fmt.Errorf("unexpected file size for %s", filepath.Base(path))
	}

	hasher := sha256.New()
	buf := make([]byte, 64*1024)
	var total int64
	for {
		var n uint32
		if err := windows.ReadFile(handle, buf, &n, nil); err != nil {
			return 0, err
		}
		if n == 0 {
			break
		}
		total += int64(n)
		if total > maxSize {
			return 0, fmt.Errorf("file exceeded maximum size during verification: %s", filepath.Base(path))
		}
		_, _ = hasher.Write(buf[:n])
	}
	if total != size {
		return 0, fmt.Errorf("file size changed during integrity verification: %s", filepath.Base(path))
	}
	var actual [32]byte
	copy(actual[:], hasher.Sum(nil))
	if actual != expected {
		return 0, fmt.Errorf("SHA-256 integrity check failed: %s", filepath.Base(path))
	}

	closeOnErr = false
	return handle, nil
}

// RunProbeMode is checked before window creation/elevation in the app entry
// point. Reusing the app executable avoids distributing another executable.
func RunProbeMode(args []string) bool {
	if len(args) == 0 || args[0] != probeArgument {
		return false
	}
	result := struct {
		OK    bool   `json:"ok"`
		Error string `json:"error,omitempty"`
	}{}
	directory, dll, coreHash, networkHash, err := parseProbeArgs(args)
	if err == nil {
		err = probeLocal(directory, dll, coreHash, networkHash)
	}
	result.OK = err == nil
	if err != nil {
		result.Error = err.Error()
	}
	_ = json.NewEncoder(os.Stdout).Encode(result)
	if err != nil {
		os.Exit(1)
	}
	return true
}

func decodeSHA256Hex(s string) ([32]byte, error) {
	var out [32]byte
	raw, err := hex.DecodeString(s)
	if err != nil || len(raw) != 32 {
		return out, fmt.Errorf("invalid SHA-256 hex digest")
	}
	copy(out[:], raw)
	return out, nil
}

func probeLocal(directory, dll, coreHash, networkHash string) error {
	if !isLocalWindowsPath(directory) || !isLocalWindowsPath(dll) {
		return fmt.Errorf("probe paths must be absolute local drive paths")
	}
	// Hold a FILE_SHARE_READ-only handle across verification and LoadLibraryEx
	// so the probe DLL cannot be modified or swapped between hash and load.
	dllHandle, err := openAndVerifyFile(dll, sha256.Sum256(proxyBinary), maxProxyFileSize)
	if err != nil {
		return fmt.Errorf("cache probe DLL integrity check failed: %w", err)
	}
	defer windows.CloseHandle(dllHandle)

	windows.SetErrorMode(0x1 | 0x2)
	// version.bin imports only KERNEL32.dll and bcrypt.dll; restrict dependency
	// resolution strictly to System32 to block DLL hijacking from storage.Path().
	module, err := windows.LoadLibraryEx(dll, 0, windows.LOAD_LIBRARY_SEARCH_SYSTEM32)
	if err != nil {
		return err
	}
	defer windows.FreeLibrary(module)

	dirPtr, err := windows.UTF16PtrFromString(directory)
	if err != nil {
		return err
	}

	var code uintptr
	if coreHash != "" || networkHash != "" {
		coreDigest, err := decodeSHA256Hex(coreHash)
		if err != nil {
			return fmt.Errorf("invalid Qt6Core.dll expected hash: %w", err)
		}
		networkDigest, err := decodeSHA256Hex(networkHash)
		if err != nil {
			return fmt.Errorf("invalid Qt6Network.dll expected hash: %w", err)
		}
		coreHandle, err := openAndVerifyFile(filepath.Join(directory, "Qt6Core.dll"), coreDigest, maxQtProbeDLLSize)
		if err != nil {
			return fmt.Errorf("Qt6Core.dll pre-load verification failed: %w", err)
		}
		defer windows.CloseHandle(coreHandle)
		networkHandle, err := openAndVerifyFile(filepath.Join(directory, "Qt6Network.dll"), networkDigest, maxQtProbeDLLSize)
		if err != nil {
			return fmt.Errorf("Qt6Network.dll pre-load verification failed: %w", err)
		}
		defer windows.CloseHandle(networkHandle)

		if verifiedAddr, procErr := windows.GetProcAddress(module, "ProbeABIVerified"); procErr == nil {
			corePtr, err := windows.UTF16PtrFromString(coreHash)
			if err != nil {
				return err
			}
			networkPtr, err := windows.UTF16PtrFromString(networkHash)
			if err != nil {
				return err
			}
			code, _, _ = syscall.SyscallN(
				verifiedAddr,
				uintptr(unsafe.Pointer(dirPtr)),
				uintptr(unsafe.Pointer(corePtr)),
				uintptr(unsafe.Pointer(networkPtr)),
			)
			runtime.KeepAlive(dirPtr)
			runtime.KeepAlive(corePtr)
			runtime.KeepAlive(networkPtr)
		} else {
			address, err := windows.GetProcAddress(module, "ProbeABI")
			if err != nil {
				return err
			}
			code, _, _ = syscall.SyscallN(address, uintptr(unsafe.Pointer(dirPtr)))
			runtime.KeepAlive(dirPtr)
		}
	} else {
		address, err := windows.GetProcAddress(module, "ProbeABI")
		if err != nil {
			return err
		}
		code, _, _ = syscall.SyscallN(address, uintptr(unsafe.Pointer(dirPtr)))
		runtime.KeepAlive(dirPtr)
	}

	if code != 0 {
		return fmt.Errorf("Qt object layout/capability validation failed (code %d)", code)
	}
	return nil
}

// createRestrictedProbeToken derives a de-elevated primary token from the
// current process token: all privileges except SeChangeNotify are stripped,
// all UAC-filtered administrative groups (LUA_TOKEN + BUILTIN\Administrators)
// are marked deny-only, TokenOwner and TokenDefaultDacl are switched from
// BUILTIN\Administrators to the user's SID so the child can access its own
// kernel objects, and integrity level is lowered to Medium IL.
func createRestrictedProbeToken() (windows.Token, error) {
	if err := procCreateRestrictedToken.Find(); err != nil {
		return 0, fmt.Errorf("locate CreateRestrictedToken: %w", err)
	}
	var current windows.Token
	err := windows.OpenProcessToken(
		windows.CurrentProcess(),
		windows.TOKEN_DUPLICATE|windows.TOKEN_ASSIGN_PRIMARY|windows.TOKEN_QUERY|windows.TOKEN_ADJUST_DEFAULT,
		&current,
	)
	if err != nil {
		return 0, fmt.Errorf("open process token: %w", err)
	}
	defer current.Close()

	adminsSID, err := windows.CreateWellKnownSid(windows.WinBuiltinAdministratorsSid)
	if err != nil {
		return 0, fmt.Errorf("create Administrators SID: %w", err)
	}
	sidsToDisable := []windows.SIDAndAttributes{{Sid: adminsSID}}

	var restricted windows.Token
	r1, _, callErr := procCreateRestrictedToken.Call(
		uintptr(current),
		disableMaxPrivilegeFlag|luaTokenFlag,
		uintptr(len(sidsToDisable)),
		uintptr(unsafe.Pointer(&sidsToDisable[0])),
		0,
		0,
		0,
		0,
		uintptr(unsafe.Pointer(&restricted)),
	)
	runtime.KeepAlive(adminsSID)
	runtime.KeepAlive(sidsToDisable)
	if r1 == 0 || restricted == 0 {
		return 0, fmt.Errorf("CreateRestrictedToken failed: %w", callErr)
	}

	closeRestricted := true
	defer func() {
		if closeRestricted {
			_ = restricted.Close()
		}
	}()

	// Elevated UAC tokens default TokenOwner and TokenDefaultDacl to
	// BUILTIN\Administrators; update both to the user's SID so the restricted
	// child process can access kernel objects it creates once BA is deny-only.
	tokenUser, err := restricted.GetTokenUser()
	if err != nil {
		return 0, fmt.Errorf("query restricted probe token user SID: %w", err)
	}
	tokenOwner := struct{ Owner *windows.SID }{Owner: tokenUser.User.Sid}
	if err := windows.SetTokenInformation(
		restricted,
		windows.TokenOwner,
		(*byte)(unsafe.Pointer(&tokenOwner)),
		uint32(unsafe.Sizeof(tokenOwner)),
	); err != nil {
		return 0, fmt.Errorf("set restricted probe token owner: %w", err)
	}
	daclSD, err := windows.SecurityDescriptorFromString(
		fmt.Sprintf("D:(A;;GA;;;%s)(A;;GA;;;BA)(A;;GA;;;SY)", tokenUser.User.Sid.String()),
	)
	if err != nil {
		return 0, fmt.Errorf("build restricted probe default DACL descriptor: %w", err)
	}
	dacl, _, err := daclSD.DACL()
	if err != nil || dacl == nil {
		return 0, fmt.Errorf("extract restricted probe default DACL: %w", err)
	}
	tokenDefaultDACL := struct{ DefaultDacl *windows.ACL }{DefaultDacl: dacl}
	if err := windows.SetTokenInformation(
		restricted,
		windows.TokenDefaultDacl,
		(*byte)(unsafe.Pointer(&tokenDefaultDACL)),
		uint32(unsafe.Sizeof(tokenDefaultDACL)),
	); err != nil {
		return 0, fmt.Errorf("set restricted probe default DACL: %w", err)
	}
	runtime.KeepAlive(tokenUser)
	runtime.KeepAlive(daclSD)
	runtime.KeepAlive(dacl)

	setIntegrity := func(sidType windows.WELL_KNOWN_SID_TYPE) error {
		labelSID, err := windows.CreateWellKnownSid(sidType)
		if err != nil {
			return err
		}
		var tmlBuf struct {
			tml windows.Tokenmandatorylabel
			pad [68]byte
		}
		tmlBuf.tml.Label.Sid = labelSID
		tmlBuf.tml.Label.Attributes = windows.SE_GROUP_INTEGRITY
		size := tmlBuf.tml.Size()
		if size > uint32(unsafe.Sizeof(tmlBuf)) {
			return fmt.Errorf("integrity label size exceeds buffer")
		}
		err = windows.SetTokenInformation(
			restricted,
			windows.TokenIntegrityLevel,
			(*byte)(unsafe.Pointer(&tmlBuf)),
			size,
		)
		runtime.KeepAlive(labelSID)
		return err
	}

	if err := setIntegrity(windows.WinMediumLabelSid); err != nil {
		// If already running non-elevated at Low IL, lowering to Low IL keeps
		// execution strictly unprivileged; an elevated process must never fail open.
		if isCurrentTokenAdmin() {
			return 0, fmt.Errorf("lower probe token integrity to Medium IL: %w", err)
		}
		if lowErr := setIntegrity(windows.WinLowLabelSid); lowErr != nil {
			return 0, fmt.Errorf("set probe token integrity level: %w", err)
		}
	}

	// Verify BUILTIN\Administrators is no longer enabled on the restricted token.
	var impToken windows.Token
	if err := windows.DuplicateTokenEx(
		restricted,
		windows.TOKEN_QUERY,
		nil,
		windows.SecurityIdentification,
		windows.TokenImpersonation,
		&impToken,
	); err != nil {
		return 0, fmt.Errorf("verify restricted probe token: %w", err)
	}
	member, err := impToken.IsMember(adminsSID)
	_ = impToken.Close()
	if err != nil {
		return 0, fmt.Errorf("check restricted probe token membership: %w", err)
	}
	if member {
		return 0, fmt.Errorf("refusing to run Qt ABI probe: restricted token still has Administrator membership")
	}

	closeRestricted = false
	return restricted, nil
}

func checkAutomaticABI(directory, dll string, profile *buildProfile) error {
	coreHash := strings.ToLower(profile.Hashes["Qt6Core.dll"])
	networkHash := strings.ToLower(profile.Hashes["Qt6Network.dll"])
	if !isValidSHA256Hex(coreHash) || !isValidSHA256Hex(networkHash) {
		return fmt.Errorf("missing expected Qt DLL hashes for ABI probe")
	}
	key := compatibilityValidator() + ":" + compatibilityKey(profile.Hashes)
	probeResults.Lock()
	cached := probeResults.passed[key]
	probeResults.Unlock()
	if cached {
		return nil
	}
	executable, err := os.Executable()
	if err != nil {
		return err
	}
	restrictedToken, err := createRestrictedProbeToken()
	if err != nil {
		return fmt.Errorf("Qt compatibility probe refused to run with elevated privileges: %w", err)
	}
	defer restrictedToken.Close()

	ctx, stop := context.WithTimeout(context.Background(), 15*time.Second)
	defer stop()
	command := exec.CommandContext(ctx, executable, probeArgument, directory, dll, coreHash, networkHash)
	if sysDir, sysErr := windows.GetSystemDirectory(); sysErr == nil && sysDir != "" {
		command.Dir = sysDir
	}
	command.SysProcAttr = &syscall.SysProcAttr{
		HideWindow:    true,
		CreationFlags: windows.CREATE_NO_WINDOW,
		Token:         syscall.Token(restrictedToken),
	}
	output, err := command.Output()
	if ctx.Err() != nil {
		return fmt.Errorf("Qt compatibility probe cancelled or timed out")
	}
	if err != nil {
		return fmt.Errorf("Qt compatibility probe failed; Engine DJ was not modified: %v %s", err, string(output))
	}
	var result struct {
		OK    bool   `json:"ok"`
		Error string `json:"error"`
	}
	if json.Unmarshal(output, &result) != nil || !result.OK {
		return fmt.Errorf("Qt compatibility probe did not confirm the object layout: %s", result.Error)
	}
	probeResults.Lock()
	probeResults.passed[key] = true
	probeResults.Unlock()
	return nil
}
