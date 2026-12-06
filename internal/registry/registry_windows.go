//go:build windows

package registry

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"unsafe"

	"golang.org/x/sys/windows"
	"golang.org/x/sys/windows/registry"
)

// FindEngineDJInstallPathWithVersion locates the Engine DJ installation
// directory and returns any version reported by the Windows uninstall registry
// without requiring callers to read global state.
func FindEngineDJInstallPathWithVersion() (string, string, error) {
	path, ver, err := findInUninstall("Engine DJ")
	if err == nil && path != "" {
		setEngineDJVersion(ver)
		return path, ver, nil
	}

	path, ver, err = findInSoftware("Engine DJ")
	if err == nil && path != "" {
		setEngineDJVersion(ver)
		return path, ver, nil
	}

	commonPaths := []string{
		`C:\Program Files\Engine DJ`,
		`C:\Program Files (x86)\Engine DJ`,
		`D:\Program Files\Engine DJ`,
		`D:\Program Files (x86)\Engine DJ`,
	}
	for _, p := range commonPaths {
		if _, err := os.Stat(filepath.Join(p, "Engine DJ.exe")); err == nil {
			setEngineDJVersion("")
			return p, "", nil
		}
	}

	setEngineDJVersion("")
	return "", "", fmt.Errorf("Engine DJ install path not found")
}

// FindEngineDJInstallPath locates the Engine DJ installation directory.
func FindEngineDJInstallPath() (string, error) {
	path, _, err := FindEngineDJInstallPathWithVersion()
	return path, err
}

func FindEngineDJVersionFromPath(installPath string) string {
	exePath := filepath.Join(installPath, "Engine DJ.exe")
	if _, err := os.Stat(exePath); err != nil {
		return ""
	}
	ver, err := getFileVersion(exePath)
	if err != nil {
		return ""
	}
	return ver
}

func getFileVersion(path string) (string, error) {
	var zeroHandle windows.Handle
	size, err := windows.GetFileVersionInfoSize(path, &zeroHandle)
	if err != nil || size == 0 {
		return "", fmt.Errorf("no version info: %w", err)
	}

	data := make([]byte, size)
	if err := windows.GetFileVersionInfo(path, 0, size, unsafe.Pointer(&data[0])); err != nil {
		return "", fmt.Errorf("GetFileVersionInfo failed: %w", err)
	}
	defer runtime.KeepAlive(data)

	var translationPtr *uint32
	var bufLen uint32
	if err := windows.VerQueryValue(
		unsafe.Pointer(&data[0]),
		`\VarFileInfo\Translation`,
		unsafe.Pointer(&translationPtr),
		&bufLen,
	); err != nil {
		return "", fmt.Errorf("VerQueryValue Translation failed: %w", err)
	}
	if translationPtr == nil || bufLen < 4 {
		return "", fmt.Errorf("translation data too short")
	}

	translation := *translationPtr
	langID := uint16(translation & 0xFFFF)
	codePage := uint16((translation >> 16) & 0xFFFF)

	var strPtr *uint16
	queryPath := fmt.Sprintf(`\StringFileInfo\%04x%04x\ProductVersion`, langID, codePage)
	if err := windows.VerQueryValue(
		unsafe.Pointer(&data[0]),
		queryPath,
		unsafe.Pointer(&strPtr),
		&bufLen,
	); err != nil {
		queryPath2 := fmt.Sprintf(`\StringFileInfo\%04x%04x\FileVersion`, langID, codePage)
		if err := windows.VerQueryValue(
			unsafe.Pointer(&data[0]),
			queryPath2,
			unsafe.Pointer(&strPtr),
			&bufLen,
		); err != nil {
			return "", fmt.Errorf("VerQueryValue ProductVersion/FileVersion failed: %w", err)
		}
	}
	if strPtr == nil || bufLen == 0 {
		return "", fmt.Errorf("empty version string")
	}

	maxUnits := uint32(len(data) / 2)
	if bufLen > maxUnits {
		bufLen = maxUnits
	}

	versionStr := windows.UTF16ToString(unsafe.Slice(strPtr, bufLen))
	return strings.TrimSpace(versionStr), nil
}

var wow64Views = []uint32{
	registry.READ | registry.WOW64_64KEY,
	registry.READ | registry.WOW64_32KEY,
}

func findInUninstall(name string) (string, string, error) {
	roots := []registry.Key{
		registry.LOCAL_MACHINE,
		registry.CURRENT_USER,
	}

	nameLower := strings.ToLower(name)
	for _, root := range roots {
		for _, access := range wow64Views {
			k, err := registry.OpenKey(
				root,
				`SOFTWARE\Microsoft\Windows\CurrentVersion\Uninstall`,
				access,
			)
			if err != nil {
				continue
			}

			subkeys, err := k.ReadSubKeyNames(-1)
			k.Close()
			if err != nil {
				continue
			}

			for _, subkey := range subkeys {
				if loc, ver, ok := inspectUninstallSubkey(root, subkey, access, nameLower); ok {
					return loc, ver, nil
				}
			}
		}
	}

	return "", "", fmt.Errorf("not found in uninstall keys")
}

func inspectUninstallSubkey(root registry.Key, subkey string, access uint32, nameLower string) (string, string, bool) {
	sk, err := registry.OpenKey(
		root,
		`SOFTWARE\Microsoft\Windows\CurrentVersion\Uninstall\`+subkey,
		access,
	)
	if err != nil {
		return "", "", false
	}
	defer sk.Close()

	displayName, _, err := sk.GetStringValue("DisplayName")
	if err != nil || !strings.Contains(strings.ToLower(displayName), nameLower) {
		return "", "", false
	}

	installLocation, _, err := sk.GetStringValue("InstallLocation")
	installLocation = strings.TrimSpace(strings.Trim(strings.TrimSpace(installLocation), `"`))
	if err != nil || installLocation == "" {
		rawIcon, _, iconErr := sk.GetStringValue("DisplayIcon")
		if iconErr == nil {
			if cleaned := cleanDisplayIconPath(rawIcon); cleaned != "" {
				installLocation = filepath.Dir(cleaned)
			}
		}
	}

	if installLocation == "" {
		return "", "", false
	}

	displayVersion, _, _ := sk.GetStringValue("DisplayVersion")
	if _, err := os.Stat(filepath.Join(installLocation, "Engine DJ.exe")); err == nil {
		return installLocation, strings.TrimSpace(displayVersion), true
	}

	return "", "", false
}

func findInSoftware(name string) (string, string, error) {
	nameLower := strings.ToLower(name)
	for _, access := range wow64Views {
		k, err := registry.OpenKey(
			registry.LOCAL_MACHINE,
			`SOFTWARE`,
			access,
		)
		if err != nil {
			continue
		}

		subkeys, err := k.ReadSubKeyNames(-1)
		k.Close()
		if err != nil {
			continue
		}

		for _, subkey := range subkeys {
			if !strings.Contains(strings.ToLower(subkey), nameLower) {
				continue
			}
			if loc, ok := inspectSoftwareSubkey(subkey, access); ok {
				return loc, "", nil
			}
		}
	}

	return "", "", fmt.Errorf("not found in software keys")
}

func inspectSoftwareSubkey(subkey string, access uint32) (string, bool) {
	sk, err := registry.OpenKey(
		registry.LOCAL_MACHINE,
		`SOFTWARE\`+subkey,
		access,
	)
	if err != nil {
		return "", false
	}
	defer sk.Close()

	installDir, _, err := sk.GetStringValue("InstallDir")
	if err != nil {
		installDir, _, err = sk.GetStringValue("Path")
		if err != nil {
			installDir, _, err = sk.GetStringValue("InstallPath")
		}
	}
	installDir = strings.TrimSpace(strings.Trim(strings.TrimSpace(installDir), `"`))
	if err != nil || installDir == "" {
		return "", false
	}

	if _, err := os.Stat(filepath.Join(installDir, "Engine DJ.exe")); err == nil {
		return installDir, true
	}
	return "", false
}

func IsUTF8Enabled() (bool, string, error) {
	k, err := registry.OpenKey(
		registry.LOCAL_MACHINE,
		`SYSTEM\CurrentControlSet\Control\Nls\CodePage`,
		registry.READ,
	)
	if err != nil {
		return false, "", fmt.Errorf("failed to read CodePage registry: %w", err)
	}
	defer k.Close()

	acp, _, err := k.GetStringValue("ACP")
	if err != nil {
		return false, "", fmt.Errorf("failed to read ACP value: %w", err)
	}

	return acp == "65001", acp, nil
}

func SetPreferExternalManifest() error {
	k, _, err := registry.CreateKey(
		registry.LOCAL_MACHINE,
		`SOFTWARE\Microsoft\Windows\CurrentVersion\SideBySide`,
		registry.SET_VALUE,
	)
	if err != nil {
		return fmt.Errorf("failed to open SideBySide registry key: %w", err)
	}
	defer k.Close()

	err = k.SetDWordValue("PreferExternalManifest", 1)
	if err != nil {
		return fmt.Errorf("failed to set PreferExternalManifest: %w", err)
	}

	return nil
}

func DeletePreferExternalManifest() error {
	k, err := registry.OpenKey(
		registry.LOCAL_MACHINE,
		`SOFTWARE\Microsoft\Windows\CurrentVersion\SideBySide`,
		registry.SET_VALUE,
	)
	if err != nil {
		if errors.Is(err, registry.ErrNotExist) {
			return nil
		}
		return fmt.Errorf("failed to open SideBySide registry key: %w", err)
	}
	defer k.Close()

	err = k.SetDWordValue("PreferExternalManifest", 0)
	if err != nil {
		return fmt.Errorf("failed to reset PreferExternalManifest: %w", err)
	}

	return nil
}

func GetPreferExternalManifest() (bool, error) {
	k, err := registry.OpenKey(
		registry.LOCAL_MACHINE,
		`SOFTWARE\Microsoft\Windows\CurrentVersion\SideBySide`,
		registry.READ,
	)
	if err != nil {
		if errors.Is(err, registry.ErrNotExist) {
			return false, nil
		}
		return false, fmt.Errorf("failed to open SideBySide registry key: %w", err)
	}
	defer k.Close()

	val, _, err := k.GetIntegerValue("PreferExternalManifest")
	if err != nil {
		if errors.Is(err, registry.ErrNotExist) {
			return false, nil
		}
		return false, fmt.Errorf("failed to read PreferExternalManifest: %w", err)
	}

	return val == 1, nil
}

func GetWindowsVersion() string {
	k, err := registry.OpenKey(
		registry.LOCAL_MACHINE,
		`SOFTWARE\Microsoft\Windows NT\CurrentVersion`,
		registry.READ,
	)
	if err != nil {
		return "Unknown"
	}
	defer k.Close()

	productName, _, err := k.GetStringValue("ProductName")
	if err != nil {
		return "Unknown"
	}

	displayVersion, _, _ := k.GetStringValue("DisplayVersion")
	currentBuild, _, _ := k.GetStringValue("CurrentBuildNumber")

	result := productName
	if displayVersion != "" {
		result += " " + displayVersion
	}
	if currentBuild != "" {
		result += " (Build " + currentBuild + ")"
	}

	return result
}
