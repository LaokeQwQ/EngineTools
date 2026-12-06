//go:build windows

package main

import (
	"context"
	"go/ast"
	"go/parser"
	"go/token"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"sync"
	"testing"

	"EngineTools/internal/i18n"
	"EngineTools/internal/id3"
	"EngineTools/internal/logs"
)

func newTestApp(t *testing.T) *App {
	t.Helper()
	return &App{
		daily: logs.New(t.TempDir()),
		lang:  i18n.EN,
		Logs:  []string{},
	}
}

func TestValidateLanguage(t *testing.T) {
	for _, valid := range []string{"zh", "en", "ja", "ko", " EN "} {
		if _, err := validateLanguage(valid); err != nil {
			t.Errorf("validateLanguage(%q) unexpected error: %v", valid, err)
		}
	}
	for _, invalid := range []string{"", "fr", "zh-CN", "invalid"} {
		if _, err := validateLanguage(invalid); err == nil {
			t.Errorf("validateLanguage(%q) expected error, got nil", invalid)
		}
	}
}

func TestAudioFileDialogPatternMatchesSupportedExtensions(t *testing.T) {
	pattern := audioFileDialogPattern()
	for _, ext := range id3.SupportedExtensions() {
		want := "*" + ext
		if !strings.Contains(pattern, want) {
			t.Errorf("audioFileDialogPattern() = %q, missing %q", pattern, want)
		}
	}
}

func TestEnginePrimeCacheDirValidation(t *testing.T) {
	t.Setenv("LOCALAPPDATA", "")
	if _, err := enginePrimeCacheDir(); err == nil {
		t.Error("expected error for empty LOCALAPPDATA")
	}

	t.Setenv("LOCALAPPDATA", `relative\path`)
	if _, err := enginePrimeCacheDir(); err == nil {
		t.Error("expected error for relative LOCALAPPDATA")
	}

	t.Setenv("LOCALAPPDATA", `\\evil\share`)
	if _, err := enginePrimeCacheDir(); err == nil {
		t.Error("expected error for UNC LOCALAPPDATA")
	}

	app := newTestApp(t)
	t.Setenv("LOCALAPPDATA", "")
	if err := app.CleanCache(); err == nil {
		t.Error("CleanCache() expected error when LOCALAPPDATA is empty")
	}
}

func TestGetStatusReturnsTrueACPValueAndNonNilSlice(t *testing.T) {
	app := newTestApp(t)
	app.stateMu.Lock()
	app.UTF8Enabled = false
	app.ACPValue = "1252"
	app.stateMu.Unlock()

	st := app.GetStatus()
	if st.ACPValue != "1252" {
		t.Fatalf("GetStatus().ACPValue = %q, want %q (must not hardcode 936)", st.ACPValue, "1252")
	}
	if st.RunningProcesses == nil {
		t.Fatal("GetStatus().RunningProcesses must be non-nil slice")
	}
}

func TestSetProgressNilContextAndConcurrency(t *testing.T) {
	app := newTestApp(t)
	// Must not panic when ctx is nil.
	app.setProgress(0.5)

	var wg sync.WaitGroup
	for i := 0; i < 8; i++ {
		wg.Add(1)
		go func(v float64) {
			defer wg.Done()
			app.setProgress(v)
			_ = app.GetStatus()
			_ = app.GetMessages()
		}(float64(i) / 8.0)
	}
	wg.Wait()
}

func TestDomainMutexesRejectConcurrentOps(t *testing.T) {
	app := newTestApp(t)

	app.dbOpMu.Lock()
	if _, err := app.BackupDatabase("note"); err == nil {
		t.Error("BackupDatabase should fail with busy error while dbOpMu is locked")
	}
	if err := app.OptimizeDatabase(); err == nil {
		t.Error("OptimizeDatabase should fail with busy error while dbOpMu is locked")
	}
	if _, err := app.SelectDrive("C:"); err == nil {
		t.Error("SelectDrive should fail with busy error while dbOpMu is locked")
	}
	app.dbOpMu.Unlock()

	app.audioOpMu.Lock()
	if err := app.ID3WriteTag("a.mp3", "t", "a", "", "", ""); err == nil {
		t.Error("ID3WriteTag should fail with busy error while audioOpMu is locked")
	}
	if err := app.ID3SetCover("a.mp3", ""); err == nil {
		t.Error("ID3SetCover should fail with busy error before opening picker while audioOpMu is locked")
	}
	if res := app.SyncBPMKeyToTags(""); res["error"] == nil {
		t.Error("SyncBPMKeyToTags should return busy error while audioOpMu is locked")
	}
	if res := app.CompressCovers(-1, 1024, ""); res["error"] == nil {
		t.Error("CompressCovers should return busy error while audioOpMu is locked")
	}
	app.audioOpMu.Unlock()

	app.installOpMu.Lock()
	if err := app.FixUnicodeIssues(); err == nil {
		t.Error("FixUnicodeIssues should fail with busy error while installOpMu is locked")
	}
	if err := app.RestoreUnicodeFix(); err == nil {
		t.Error("RestoreUnicodeFix should fail with busy error while installOpMu is locked")
	}
	if err := app.CleanCache(); err == nil {
		t.Error("CleanCache should fail with busy error while installOpMu is locked")
	}
	app.installOpMu.Unlock()
}

func TestPlaylistBackupKeyScoping(t *testing.T) {
	k1 := playlistBackupKey(5, `C:\Users\A\Music\Engine Library\Database2\m.db`)
	k2 := playlistBackupKey(5, `E:\Engine Library\Database2\m.db`)
	if k1 == k2 {
		t.Fatalf("playlistBackupKey collided across libraries: %q", k1)
	}
	if got := playlistBackupKey(5, ""); got != "playlist_5" {
		t.Fatalf("playlistBackupKey(5, \"\") = %q, want playlist_5", got)
	}
}

func TestShutdownCancelsDerivedContext(t *testing.T) {
	type ctxKey struct{}
	app := newTestApp(t)
	parent := context.WithValue(context.Background(), ctxKey{}, "wails-val")
	derived := app.initContext(parent)
	if app.getContext() != derived {
		t.Fatal("getContext() did not return derived context")
	}
	if derived.Value(ctxKey{}) != "wails-val" {
		t.Fatal("derived context lost parent context value")
	}
	if derived.Err() != nil {
		t.Fatalf("expected active context before shutdown, got %v", derived.Err())
	}

	app.shutdown(parent)
	if app.getContext().Err() != context.Canceled {
		t.Fatalf("expected context.Canceled after shutdown, got %v", app.getContext().Err())
	}
	// Second shutdown call must be safe and idempotent.
	app.shutdown(parent)
}

func TestWailsBindingsMatchExportedAppMethods(t *testing.T) {
	fset := token.NewFileSet()
	goMethods := make(map[string]int)

	for _, name := range []string{"app.go", "notifications.go"} {
		file, err := parser.ParseFile(fset, name, nil, 0)
		if err != nil {
			t.Fatalf("parse %s: %v", name, err)
		}
		for _, decl := range file.Decls {
			fn, ok := decl.(*ast.FuncDecl)
			if !ok || fn.Recv == nil || !fn.Name.IsExported() {
				continue
			}
			// Check receiver is *App.
			if len(fn.Recv.List) != 1 {
				continue
			}
			star, ok := fn.Recv.List[0].Type.(*ast.StarExpr)
			if !ok {
				continue
			}
			ident, ok := star.X.(*ast.Ident)
			if !ok || ident.Name != "App" {
				continue
			}
			argc := 0
			if fn.Type.Params != nil {
				for _, field := range fn.Type.Params.List {
					if len(field.Names) == 0 {
						argc++
					} else {
						argc += len(field.Names)
					}
				}
			}
			goMethods[fn.Name.Name] = argc
		}
	}

	appJS, err := os.ReadFile(filepath.Join("frontend", "wailsjs", "go", "main", "App.js"))
	if err != nil {
		t.Fatalf("read App.js: %v", err)
	}
	reJS := regexp.MustCompile(`export function ([A-Z][A-Za-z0-9_]*)\(([^)]*)\)`)
	jsMethods := make(map[string]int)
	for _, m := range reJS.FindAllStringSubmatch(string(appJS), -1) {
		params := strings.TrimSpace(m[2])
		argc := 0
		if params != "" {
			argc = len(strings.Split(params, ","))
		}
		jsMethods[m[1]] = argc
	}

	appDTS, err := os.ReadFile(filepath.Join("frontend", "wailsjs", "go", "main", "App.d.ts"))
	if err != nil {
		t.Fatalf("read App.d.ts: %v", err)
	}
	reDTS := regexp.MustCompile(`export function ([A-Z][A-Za-z0-9_]*)\(([^)]*)\):Promise<`)
	dtsMethods := make(map[string]int)
	for _, m := range reDTS.FindAllStringSubmatch(string(appDTS), -1) {
		params := strings.TrimSpace(m[2])
		argc := 0
		if params != "" {
			argc = len(strings.Split(params, ","))
		}
		dtsMethods[m[1]] = argc
	}

	for name, argc := range goMethods {
		if got, ok := jsMethods[name]; !ok {
			t.Errorf("App.js missing exported *App method %s", name)
		} else if got != argc {
			t.Errorf("App.js method %s has %d args, Go has %d", name, got, argc)
		}
		if got, ok := dtsMethods[name]; !ok {
			t.Errorf("App.d.ts missing exported *App method %s", name)
		} else if got != argc {
			t.Errorf("App.d.ts method %s has %d args, Go has %d", name, got, argc)
		}
	}
	for name := range jsMethods {
		if _, ok := goMethods[name]; !ok {
			t.Errorf("App.js has stale method %s not present on *App", name)
		}
	}
	for name := range dtsMethods {
		if _, ok := goMethods[name]; !ok {
			t.Errorf("App.d.ts has stale method %s not present on *App", name)
		}
	}
}
