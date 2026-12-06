package main

import (
	"EngineTools/internal/logs"
	"EngineTools/internal/storage"
	"EngineTools/internal/uifix"
	"embed"
	"errors"
	"fmt"
	"os"
	"time"
	"unsafe"

	"github.com/wailsapp/wails/v2"
	"github.com/wailsapp/wails/v2/pkg/options"
	"github.com/wailsapp/wails/v2/pkg/options/assetserver"
	wailsWindows "github.com/wailsapp/wails/v2/pkg/options/windows"
	"golang.org/x/sys/windows"
)

//go:embed all:frontend/dist
var assets embed.FS

const seErrAccessDenied uintptr = 5

var (
	errElevationCancelled = errors.New("elevation cancelled by user")
	modShell32            = windows.NewLazySystemDLL("shell32.dll")
	procShellExecuteW     = modShell32.NewProc("ShellExecuteW")
)

func isAdmin() bool {
	var sid *windows.SID
	err := windows.AllocateAndInitializeSid(
		&windows.SECURITY_NT_AUTHORITY,
		2,
		windows.SECURITY_BUILTIN_DOMAIN_RID,
		windows.DOMAIN_ALIAS_RID_ADMINS,
		0, 0, 0, 0, 0, 0,
		&sid,
	)
	if err != nil {
		return false
	}
	defer windows.FreeSid(sid)

	token := windows.GetCurrentProcessToken()
	member, err := token.IsMember(sid)
	if err != nil {
		return false
	}
	return member
}

func runAsAdmin(exe string) error {
	if err := procShellExecuteW.Find(); err != nil {
		return fmt.Errorf("ShellExecuteW unavailable: %w", err)
	}

	verb, err := windows.UTF16PtrFromString("runas")
	if err != nil {
		return fmt.Errorf("invalid runas verb: %w", err)
	}
	file, err := windows.UTF16PtrFromString(exe)
	if err != nil {
		return fmt.Errorf("invalid executable path: %w", err)
	}
	params, err := windows.UTF16PtrFromString("")
	if err != nil {
		return err
	}
	cwd, err := windows.UTF16PtrFromString("")
	if err != nil {
		return err
	}

	ret, _, callErr := procShellExecuteW.Call(
		0,
		uintptr(unsafe.Pointer(verb)),
		uintptr(unsafe.Pointer(file)),
		uintptr(unsafe.Pointer(params)),
		uintptr(unsafe.Pointer(cwd)),
		uintptr(windows.SW_SHOWNORMAL),
	)
	if ret <= 32 {
		if ret == seErrAccessDenied || errors.Is(callErr, windows.ERROR_CANCELLED) {
			return fmt.Errorf("%w (ShellExecuteW code %d: SE_ERR_ACCESSDENIED)", errElevationCancelled, ret)
		}
		return fmt.Errorf("ShellExecuteW failed with code %d (last error: %v)", ret, callErr)
	}
	return nil
}

func main() {
	if uifix.RunProbeMode(os.Args[1:]) {
		return
	}
	if shouldElevate() && !isAdmin() {
		exe, err := os.Executable()
		if err != nil {
			msg := fmt.Sprintf("Failed to get executable path: %v", err)
			fmt.Fprintln(os.Stderr, msg)
			showFatalError("Engine Tools", msg)
			os.Exit(1)
		}
		err = runAsAdmin(exe)
		if err != nil {
			if errors.Is(err, errElevationCancelled) {
				fmt.Fprintf(os.Stderr, "Elevation cancelled: %v\n", err)
				return
			}
			msg := fmt.Sprintf("Failed to elevate privileges: %v", err)
			fmt.Fprintln(os.Stderr, msg)
			showFatalError("Engine Tools", msg)
			os.Exit(1)
		}
		return
	}

	// Binding generation also invokes main, but must not migrate user data.
	if shouldElevate() {
		if err := storage.Prepare(); err != nil {
			_, _ = logs.New(storage.Path("Log")).Write("startup/ERROR", err.Error(), time.Time{})
			msg := fmt.Sprintf("Failed to initialize Engine Tools storage:\n\n%v", err)
			fmt.Fprintln(os.Stderr, "EngineTools storage error:", err)
			showFatalError("Engine Tools", msg)
			os.Exit(1)
		}
	}
	app := NewApp()

	err := wails.Run(&options.App{
		Logger:    &logs.Framework{Daily: app.daily},
		Title:     "Engine Tools",
		Frameless: true,
		Width:     1280,
		Height:    720,
		MinWidth:  1280,
		MinHeight: 720,
		AssetServer: &assetserver.Options{
			Assets: assets,
		},
		BackgroundColour: &options.RGBA{R: 0x1a, G: 0x1a, B: 0x2e, A: 255},
		DragAndDrop: &options.DragAndDrop{
			EnableFileDrop:     true,
			DisableWebViewDrop: false,
			CSSDropProperty:    "--wails-drop-target",
			CSSDropValue:       "drop",
		},
		OnStartup:  app.startup,
		OnShutdown: app.shutdown,
		Bind: []interface{}{
			app,
		},
		Windows: &wailsWindows.Options{
			WebviewUserDataPath:  storage.Path("WebView"),
			WebviewIsTransparent: false,
			WindowIsTranslucent:  false,
			DisableWindowIcon:    false,
			WebviewBrowserPath:   "",
		},
	})

	if err != nil {
		app.log("Application error: " + err.Error())
		fmt.Fprintf(os.Stderr, "Error: %v\n", err)
		if shouldElevate() {
			showFatalError("Engine Tools", fmt.Sprintf("Engine Tools failed to start:\n\n%v", err))
		}
		os.Exit(1)
	}
}
