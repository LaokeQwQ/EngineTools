//go:build windows

package msi

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"syscall"

	"golang.org/x/sys/windows"
	"golang.org/x/sys/windows/registry"
)

// FindMsizap locates msizap.exe strictly inside %SystemRoot%\System32 and
// verifies that SystemRoot, System32, and msizap.exe are non-reparse-point
// local entries. It never searches PATH.
func FindMsizap() (string, error) {
	candidate, err := msizapSystem32Path(os.Getenv("SystemRoot"))
	if err != nil {
		return "", ErrMSIZapNotFound
	}
	system32Dir := filepath.Dir(candidate)
	sysRootDir := filepath.Dir(system32Dir)
	if !isDirectoryNonReparse(sysRootDir) || !isDirectoryNonReparse(system32Dir) {
		return "", ErrMSIZapNotFound
	}
	if !isRegularNonReparseFile(candidate) {
		return "", ErrMSIZapNotFound
	}
	return candidate, nil
}

func isDirectoryNonReparse(path string) bool {
	fi, err := os.Lstat(path)
	if err != nil {
		return false
	}
	if !fi.IsDir() || fi.Mode()&(os.ModeSymlink|os.ModeIrregular) != 0 {
		return false
	}
	p16, err := windows.UTF16PtrFromString(path)
	if err != nil {
		return false
	}
	attrs, err := windows.GetFileAttributes(p16)
	if err != nil {
		return false
	}
	if attrs&windows.FILE_ATTRIBUTE_DIRECTORY == 0 || attrs&windows.FILE_ATTRIBUTE_REPARSE_POINT != 0 {
		return false
	}
	return true
}

func isRegularNonReparseFile(path string) bool {
	fi, err := os.Lstat(path)
	if err != nil {
		return false
	}
	if !fi.Mode().IsRegular() || fi.Mode()&(os.ModeSymlink|os.ModeIrregular) != 0 {
		return false
	}
	p16, err := windows.UTF16PtrFromString(path)
	if err != nil {
		return false
	}
	attrs, err := windows.GetFileAttributes(p16)
	if err != nil {
		return false
	}
	if attrs&(windows.FILE_ATTRIBUTE_REPARSE_POINT|windows.FILE_ATTRIBUTE_DIRECTORY) != 0 {
		return false
	}
	return true
}

// ScanOrphans scans machine-level Windows Installer products for Engine DJ /
// inMusic entries whose LocalPackage is missing or empty, returning canonical
// braced product GUIDs.
func ScanOrphans() ([]OrphanedMSI, error) {
	k, err := registry.OpenKey(registry.LOCAL_MACHINE,
		`SOFTWARE\Microsoft\Windows\CurrentVersion\Installer\UserData\S-1-5-18\Products`,
		registry.READ|registry.WOW64_64KEY,
	)
	if err != nil {
		return nil, fmt.Errorf("failed to open installer products: %w", err)
	}
	defer k.Close()

	subkeys, err := k.ReadSubKeyNames(-1)
	if err != nil {
		return nil, fmt.Errorf("failed to read product subkeys: %w", err)
	}

	orphans := []OrphanedMSI{}
	for _, subkey := range subkeys {
		orphan, ok := inspectProductSubkey(k, subkey)
		if ok {
			orphans = append(orphans, orphan)
		}
	}

	return orphans, nil
}

func inspectProductSubkey(productsKey registry.Key, subkey string) (OrphanedMSI, bool) {
	ip, err := registry.OpenKey(productsKey, subkey+`\InstallProperties`, registry.READ|registry.WOW64_64KEY)
	if err != nil {
		return OrphanedMSI{}, false
	}
	defer ip.Close()

	displayName, _, _ := ip.GetStringValue("DisplayName")
	publisher, _, _ := ip.GetStringValue("Publisher")
	if !isEngineDJProduct(displayName, publisher) {
		return OrphanedMSI{}, false
	}

	localPackage, _, _ := ip.GetStringValue("LocalPackage")
	if !isMissingLocalPackage(localPackage, os.Stat) {
		return OrphanedMSI{}, false
	}

	productCode, err := UnsquishGUID(subkey)
	if err != nil {
		return OrphanedMSI{}, false
	}

	return OrphanedMSI{
		ProductCode: productCode,
		DisplayName: displayName,
	}, true
}

// CleanOrphan removes an orphaned MSI registration after strictly validating
// that productCode is a canonical braced GUID.
func CleanOrphan(productCode string) error {
	validated, err := ValidateProductCode(productCode)
	if err != nil {
		return err
	}

	msizapPath, err := FindMsizap()
	if err != nil {
		return fmt.Errorf("cannot clean %s without msizap.exe: %w", validated, ErrMSIZapNotFound)
	}

	cmd := exec.Command(msizapPath, "T", validated)
	cmd.SysProcAttr = &syscall.SysProcAttr{HideWindow: true}
	output, err := cmd.CombinedOutput()
	if err != nil {
		return fmt.Errorf("msizap cleanup failed: %w\nOutput: %s", err, string(output))
	}

	return nil
}
