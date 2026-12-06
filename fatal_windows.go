//go:build windows

package main

import (
	"fmt"
	"os"

	"golang.org/x/sys/windows"
)

func showFatalError(title, message string) {
	textPtr, textErr := windows.UTF16PtrFromString(message)
	titlePtr, titleErr := windows.UTF16PtrFromString(title)
	if textErr != nil || titleErr != nil {
		fmt.Fprintf(os.Stderr, "%s: %s\n", title, message)
		return
	}
	_, _ = windows.MessageBox(0, textPtr, titlePtr, windows.MB_OK|windows.MB_ICONERROR)
}
