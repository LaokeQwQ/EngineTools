//go:build windows

package i18n

import "golang.org/x/sys/windows"

var (
	modKernel32                  = windows.NewLazySystemDLL("kernel32.dll")
	procGetUserDefaultUILanguage = modKernel32.NewProc("GetUserDefaultUILanguage")
)

func detectSystemLang() (Lang, bool) {
	if procGetUserDefaultUILanguage.Find() != nil {
		return "", false
	}
	langID, _, _ := procGetUserDefaultUILanguage.Call()
	return primaryLangToLang(uint16(langID))
}
