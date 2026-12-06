//go:build !windows

package i18n

func detectSystemLang() (Lang, bool) {
	return "", false
}
