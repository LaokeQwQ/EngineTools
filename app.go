package main

import (
	"context"
	"crypto/sha256"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"time"

	wailsRuntime "github.com/wailsapp/wails/v2/pkg/runtime"
	"golang.org/x/sys/windows"

	"EngineTools/internal/database"
	"EngineTools/internal/experimental"
	"EngineTools/internal/i18n"
	"EngineTools/internal/id3"
	"EngineTools/internal/logs"
	"EngineTools/internal/manifest"
	"EngineTools/internal/midi"
	"EngineTools/internal/msi"
	"EngineTools/internal/process"
	"EngineTools/internal/registry"
	"EngineTools/internal/storage"
	"EngineTools/internal/uifix"
	"EngineTools/internal/unlock"
	"EngineTools/internal/update"
)

// ErrCancelled is returned when a user cancels an in-app confirmation or file picker.
var ErrCancelled = errors.New("cancelled")

type App struct {
	confirmationMu   sync.Mutex
	confirmationNext uint32
	confirmations    map[uint32]chan bool
	closing          bool

	daily  *logs.Daily
	logsMu sync.Mutex

	stateMu     sync.RWMutex
	detectMu    sync.Mutex
	dbOpMu      sync.Mutex
	audioOpMu   sync.Mutex
	installOpMu sync.Mutex
	usbOpMu     sync.Mutex

	cache *uifix.Manager

	ctx                context.Context
	cancel             context.CancelFunc
	lang               i18n.Lang
	Logs               []string
	InstallPath        string
	EngineVersion      string
	WindowsVersion     string
	ACPValue           string
	UTF8Enabled        bool
	ManifestConfigured bool
	IsAdmin            bool
	StemsPath          string
	StemsDetected      bool
	DBPath             string
	DBDetected         bool
	Progress           float64
}

type StatusInfo struct {
	InstallPath        string        `json:"installPath"`
	EngineVersion      string        `json:"engineVersion"`
	WindowsVersion     string        `json:"windowsVersion"`
	UTF8Enabled        bool          `json:"utf8Enabled"`
	ACPValue           string        `json:"acpValue"`
	ManifestConfigured bool          `json:"manifestConfigured"`
	IsAdmin            bool          `json:"isAdmin"`
	StemsDetected      bool          `json:"stemsDetected"`
	DBDetected         bool          `json:"dbDetected"`
	DBPath             string        `json:"dbPath"`
	ProcessRunning     bool          `json:"processRunning"`
	RunningProcesses   []ProcessItem `json:"runningProcesses"`
}

type ProcessItem struct {
	Name string `json:"name"`
	PID  uint32 `json:"pid"`
}

type DriveInfo struct {
	Letter     string `json:"letter"`
	TrackCount int    `json:"trackCount"`
}

func validateLanguage(lang string) (i18n.Lang, error) {
	parsed, ok := i18n.ParseLang(lang)
	if !ok {
		return "", fmt.Errorf("unknown language: %q", lang)
	}
	return parsed, nil
}

func NewApp() *App {
	lang := i18n.DetectLang()
	if settings, err := storage.ReadSettings(); err == nil && settings.Language != "" {
		if parsed, ok := i18n.ParseLang(settings.Language); ok {
			lang = parsed
		}
	}
	return &App{
		daily:   logs.New(storage.Path("Log")),
		cache:   uifix.New(),
		lang:    lang,
		Logs:    []string{},
		IsAdmin: isAdmin(),
	}
}

func (a *App) getContext() context.Context {
	a.stateMu.RLock()
	ctx := a.ctx
	a.stateMu.RUnlock()
	return ctx
}

func (a *App) getLang() i18n.Lang {
	a.stateMu.RLock()
	lang := a.lang
	a.stateMu.RUnlock()
	return lang
}

func (a *App) getMessages() i18n.Messages {
	return i18n.Get(a.getLang())
}

func (a *App) getInstallPath() string {
	a.stateMu.RLock()
	p := a.InstallPath
	a.stateMu.RUnlock()
	return p
}

func (a *App) getDBPath() string {
	a.stateMu.RLock()
	p := a.DBPath
	a.stateMu.RUnlock()
	return p
}

func (a *App) resolveLibraryPath(explicit string) string {
	if trimmed := strings.TrimSpace(explicit); trimmed != "" {
		return trimmed
	}
	if active := a.getDBPath(); active != "" {
		return active
	}
	if resolved, err := database.ResolveLibrary(); err == nil {
		return resolved
	}
	return ""
}

func (a *App) dbTargetArgs(explicit ...string) []string {
	if len(explicit) > 0 {
		if trimmed := strings.TrimSpace(explicit[0]); trimmed != "" {
			return []string{trimmed}
		}
	}
	if active := a.getDBPath(); active != "" {
		return []string{active}
	}
	return nil
}

func canEmitEvents(ctx context.Context) bool {
	return ctx != nil && ctx.Err() == nil && ctx.Value("events") != nil
}

func (a *App) emitEvent(eventName string, optionalData ...interface{}) {
	ctx := a.getContext()
	if canEmitEvents(ctx) {
		wailsRuntime.EventsEmit(ctx, eventName, optionalData...)
	}
}

func (a *App) busyError() error {
	return errors.New(a.getMessages().OperationBusyError)
}

func (a *App) initContext(ctx context.Context) context.Context {
	if ctx == nil {
		ctx = context.Background()
	}
	appCtx, cancel := context.WithCancel(ctx)
	a.stateMu.Lock()
	prevCancel := a.cancel
	a.ctx = appCtx
	a.cancel = cancel
	if a.cache == nil {
		a.cache = uifix.New()
	}
	a.stateMu.Unlock()
	if prevCancel != nil {
		prevCancel()
	}
	return appCtx
}

func (a *App) startup(ctx context.Context) {
	a.initContext(ctx)

	a.log("EngineTools started")
	go a.detectStatus()
	go a.watchDrives()
	go a.watchCacheLogs()
}

// watchDrives polls the set of mounted logical drives and re-runs detection
// whenever it changes (e.g. a USB stick is inserted or removed), so the
// Engine Library on external drives is picked up automatically.
func (a *App) watchDrives() {
	ctx := a.getContext()
	if ctx == nil {
		return
	}
	last := getLogicalDrives()
	ticker := time.NewTicker(2 * time.Second)
	defer ticker.Stop()
	for {
		select {
		case <-ticker.C:
			current := getLogicalDrives()
			if current != last {
				last = current
				a.detectStatus()
			}
		case <-ctx.Done():
			return
		}
	}
}

// getLogicalDrives returns the bitmask of mounted drives from the Win32
// GetLogicalDrives API. Bit 0 = A:, bit 1 = B:, etc.
func getLogicalDrives() uint32 {
	mask, err := windows.GetLogicalDrives()
	if err != nil {
		return 0
	}
	return mask
}

// isLocalAbsPath verifies p is non-empty, absolute, and not a UNC/device path.
func isLocalAbsPath(p string) bool {
	trimmed := strings.TrimSpace(p)
	if trimmed == "" {
		return false
	}
	if strings.HasPrefix(trimmed, `\\`) || strings.HasPrefix(trimmed, `//`) ||
		strings.HasPrefix(trimmed, `\/`) || strings.HasPrefix(trimmed, `/\`) {
		return false
	}
	return filepath.IsAbs(trimmed)
}

// enginePrimeCacheDir resolves Engine DJ's QML/pipeline cache directory under
// LOCALAPPDATA, rejecting empty or non-absolute LOCALAPPDATA values.
func enginePrimeCacheDir() (string, error) {
	localAppData := strings.TrimSpace(os.Getenv("LOCALAPPDATA"))
	if !isLocalAbsPath(localAppData) {
		return "", fmt.Errorf("LOCALAPPDATA is unset or not an absolute local path: %q", localAppData)
	}
	return filepath.Join(filepath.Clean(localAppData), "AIR Music Technology", "EnginePrime", "cache"), nil
}

// findStemsProcessorDir locates the EnginePrime bin directory that contains
// stems-processor.exe. Returns the directory and true if found.
func findStemsProcessorDir() (string, bool) {
	localAppData := strings.TrimSpace(os.Getenv("LOCALAPPDATA"))
	if !isLocalAbsPath(localAppData) {
		return "", false
	}
	binDir := filepath.Join(filepath.Clean(localAppData), "AIR Music Technology", "EnginePrime", "bin")
	exePath := filepath.Join(binDir, "stems-processor.exe")
	if _, err := os.Stat(exePath); err != nil {
		return "", false
	}
	return binDir, true
}

func (a *App) log(msg string) {
	a.logAt("app", msg, time.Time{})
}

func (a *App) logAt(source, msg string, at time.Time) {
	a.logsMu.Lock()
	entry, err := a.daily.Write(source, msg, at)
	a.Logs = append(a.Logs, entry)
	if len(a.Logs) > 2000 {
		a.Logs = slices.Clone(a.Logs[len(a.Logs)-2000:])
	}
	a.logsMu.Unlock()

	a.emitEvent("log", entry)
	if err != nil {
		failure := "Log write failed: " + err.Error()
		fmt.Fprintln(os.Stderr, failure)
		a.emitEvent("log", failure)
	}
}

func (a *App) WriteFrontendLog(message string) {
	a.logAt("frontend", message, time.Time{})
}

func (a *App) GetLogEntries() []string {
	a.logsMu.Lock()
	defer a.logsMu.Unlock()
	if a.Logs == nil {
		return []string{}
	}
	return slices.Clone(a.Logs)
}

func (a *App) watchCacheLogs() {
	ctx := a.getContext()
	if ctx == nil {
		return
	}
	ticker := time.NewTicker(2 * time.Second)
	defer ticker.Stop()
	lastState := ""
	for {
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
			directory := a.getInstallPath()
			if directory == "" {
				continue
			}
			state := a.cache.Status(directory)
			signature := fmt.Sprintf("%d/%t/%s/%s/%s", state.PID, state.Active, state.InstallStatus, state.Error, state.InstallError)
			if signature != lastState {
				a.logAt("uifix", fmt.Sprintf("status PID=%d running=%t active=%t installation=%s error=%q installError=%q", state.PID, state.Running, state.Active, state.InstallStatus, state.Error, state.InstallError), time.Time{})
				lastState = signature
			}
			if !state.Running {
				continue
			}
			records, dropped := a.cache.DrainFallbacks(state.PID)
			if dropped > 0 {
				a.logAt("uifix", fmt.Sprintf("fallback diagnostic buffer overwrote %d older records", dropped), time.Time{})
			}
			for _, record := range records {
				kind := "fallback"
				if record.ExcludedFromStats {
					kind = "empty-interface"
				}
				a.logAt("uifix", fmt.Sprintf("%s PID=%d seq=%d reason=%s interface=%q caller=0x%x", kind, state.PID, record.Sequence, record.Reason, record.Interface, record.Caller), record.At)
			}
		}
	}
}

func (a *App) shutdown(ctx context.Context) {
	a.stateMu.Lock()
	cancel := a.cancel
	a.cancel = nil
	a.stateMu.Unlock()
	if cancel != nil {
		cancel()
	}
	a.cancelConfirmations()
	a.log("EngineTools stopped")
}

func (a *App) setProgress(value float64) {
	a.stateMu.Lock()
	a.Progress = value
	ctx := a.ctx
	a.stateMu.Unlock()
	if canEmitEvents(ctx) {
		wailsRuntime.EventsEmit(ctx, "progress", value)
	}
}

func detectManifestConfigured(installPath string, stemsDetected bool, stemsPath string) bool {
	manifestOK, _ := registry.GetPreferExternalManifest()
	if installPath == "" {
		return false
	}
	manifestOK = manifestOK && manifest.ManifestExists(installPath)
	if stemsDetected && stemsPath != "" {
		manifestOK = manifestOK && manifest.ManifestExists(stemsPath)
	}
	return manifestOK
}

// ensureEngineDJStopped checks for running Engine DJ executables inside
// InstallPath, optionally asks the user to confirm termination, terminates
// each process via process.KillProcessAndWait, and fails fast if any process
// cannot be terminated or remains running.
func (a *App) ensureEngineDJStopped(requireConfirm bool) error {
	installPath := a.getInstallPath()
	if installPath == "" {
		return nil
	}

	msgs := a.getMessages()
	running, err := process.FindRunningExesInDir(installPath)
	if err != nil {
		a.log(fmt.Sprintf("Error checking running processes: %v", err))
		return fmt.Errorf("failed to inspect running Engine DJ processes: %w", err)
	}
	if len(running) == 0 {
		return nil
	}

	if requireConfirm {
		names := make([]string, 0, len(running))
		for _, p := range running {
			names = append(names, fmt.Sprintf("%s (PID: %d)", p.Name, p.PID))
		}
		confirmMsg := fmt.Sprintf(msgs.ProcessRunningMessage, strings.Join(names, "\n"))
		if !a.confirm(msgs.ProcessRunningTitle, confirmMsg) {
			a.log("User cancelled process termination")
			return ErrCancelled
		}
	}

	a.log(msgs.KillingProcesses)
	var killErrs []string
	for _, p := range running {
		if err := process.KillProcessAndWait(p.PID, 5*time.Second); err != nil {
			a.log(fmt.Sprintf("Failed to kill %s (PID: %d): %v", p.Name, p.PID, err))
			killErrs = append(killErrs, fmt.Sprintf("%s (PID %d): %v", p.Name, p.PID, err))
		} else {
			a.log(fmt.Sprintf("Killed %s (PID: %d)", p.Name, p.PID))
		}
	}
	if len(killErrs) > 0 {
		return fmt.Errorf("failed to terminate Engine DJ process(es): %s", strings.Join(killErrs, "; "))
	}

	remaining, err := process.FindRunningExesInDir(installPath)
	if err != nil {
		return fmt.Errorf("failed to verify Engine DJ processes exited: %w", err)
	}
	if len(remaining) > 0 {
		names := make([]string, 0, len(remaining))
		for _, p := range remaining {
			names = append(names, fmt.Sprintf("%s (PID: %d)", p.Name, p.PID))
		}
		return fmt.Errorf("Engine DJ process(es) still running: %s", strings.Join(names, ", "))
	}
	return nil
}

func (a *App) detectStatus() {
	a.detectMu.Lock()
	defer a.detectMu.Unlock()

	msgs := a.getMessages()

	a.log(msgs.StatusChecking)
	a.setProgress(0.05)

	winVer := registry.GetWindowsVersion()
	a.log(fmt.Sprintf("%s: %s", msgs.WindowsVersionLabel, winVer))
	a.setProgress(0.15)

	installPath, engineVersion, err := registry.FindEngineDJInstallPathWithVersion()
	if err != nil {
		installPath = ""
		engineVersion = ""
		a.log(msgs.InstallPathNotFound)
	} else {
		if engineVersion == "" {
			engineVersion = registry.FindEngineDJVersionFromPath(installPath)
		}
		if engineVersion != "" {
			a.log(fmt.Sprintf("%s: %s (v%s)", msgs.InstallPathLabel, installPath, engineVersion))
		} else {
			a.log(fmt.Sprintf("%s: %s", msgs.InstallPathLabel, installPath))
		}
	}
	a.setProgress(0.35)

	utf8Enabled, acpValue, utf8Err := registry.IsUTF8Enabled()
	if utf8Err != nil {
		utf8Enabled = false
		acpValue = ""
		a.log(fmt.Sprintf("%s: %s", msgs.UTF8StatusLabel, utf8Err.Error()))
	} else {
		if utf8Enabled {
			a.log(fmt.Sprintf("%s: %s (ACP=%s)", msgs.UTF8StatusLabel, msgs.UTF8Enabled, acpValue))
		} else {
			a.log(fmt.Sprintf("%s: %s (ACP=%s)", msgs.UTF8StatusLabel, msgs.UTF8Disabled, acpValue))
		}
	}
	a.setProgress(0.65)

	stemsPath, stemsDetected := findStemsProcessorDir()
	if stemsDetected {
		a.log(fmt.Sprintf("%s: %s", msgs.StemsStatusLabel, stemsPath))
	} else {
		a.log(fmt.Sprintf("%s: %s", msgs.StemsStatusLabel, msgs.StemsNotFound))
	}

	manifestOK := detectManifestConfigured(installPath, stemsDetected, stemsPath)

	dbPath, dbErr := database.ResolveLibrary()
	dbDetected := false
	if dbErr == nil && dbPath != "" {
		dbDetected = true
		a.log(fmt.Sprintf("%s: %s", msgs.DBLibraryPathLabel, dbPath))
	} else {
		dbPath = ""
		a.log(fmt.Sprintf("%s: %s", msgs.DBLibraryPathLabel, msgs.DBLibraryNotFound))
	}

	a.stateMu.Lock()
	a.WindowsVersion = winVer
	a.InstallPath = installPath
	a.EngineVersion = engineVersion
	a.UTF8Enabled = utf8Enabled
	a.ACPValue = acpValue
	a.StemsPath = stemsPath
	a.StemsDetected = stemsDetected
	a.ManifestConfigured = manifestOK
	a.DBPath = dbPath
	a.DBDetected = dbDetected
	a.stateMu.Unlock()

	statusLabel := msgs.ManifestNotExists
	if manifestOK {
		statusLabel = msgs.ManifestExists
	}
	a.log(fmt.Sprintf("%s: %s", msgs.ManifestStatusLabel, statusLabel))
	a.setProgress(1.0)

	a.emitEvent("statusUpdate", a.GetStatus())
}

func (a *App) GetStatus() StatusInfo {
	a.stateMu.RLock()
	installPath := a.InstallPath
	engineVersion := a.EngineVersion
	windowsVersion := a.WindowsVersion
	utf8Enabled := a.UTF8Enabled
	acpValue := a.ACPValue
	manifestConfigured := a.ManifestConfigured
	isAdminFlag := a.IsAdmin
	stemsDetected := a.StemsDetected
	dbDetected := a.DBDetected
	dbPath := a.DBPath
	a.stateMu.RUnlock()

	procs := []ProcessItem{}
	if installPath != "" {
		running, err := process.FindRunningExesInDir(installPath)
		if err == nil {
			for _, p := range running {
				procs = append(procs, ProcessItem{
					Name: p.Name,
					PID:  p.PID,
				})
			}
		}
	}

	return StatusInfo{
		InstallPath:        installPath,
		EngineVersion:      engineVersion,
		WindowsVersion:     windowsVersion,
		UTF8Enabled:        utf8Enabled,
		ACPValue:           acpValue,
		ManifestConfigured: manifestConfigured,
		IsAdmin:            isAdminFlag,
		StemsDetected:      stemsDetected,
		DBDetected:         dbDetected,
		DBPath:             dbPath,
		ProcessRunning:     len(procs) > 0,
		RunningProcesses:   procs,
	}
}

func (a *App) Refresh() StatusInfo {
	a.detectStatus()
	return a.GetStatus()
}

func (a *App) FixUnicodeIssues() error {
	if !a.installOpMu.TryLock() {
		return a.busyError()
	}
	defer a.installOpMu.Unlock()

	msgs := a.getMessages()
	a.stateMu.RLock()
	installPath := a.InstallPath
	stemsDetected := a.StemsDetected
	stemsPath := a.StemsPath
	a.stateMu.RUnlock()

	if installPath == "" {
		a.log(msgs.InstallPathNotFound)
		return errors.New(msgs.InstallPathNotFound)
	}

	a.setProgress(0)
	a.log(msgs.Checking + "...")

	if err := a.ensureEngineDJStopped(true); err != nil {
		return err
	}
	a.setProgress(0.3)

	exes, err := manifest.ListExes(installPath)
	if err != nil || len(exes) == 0 {
		a.log(msgs.ExeNotFound)
		if err != nil {
			return fmt.Errorf("%s: %w", msgs.ExeNotFound, err)
		}
		return errors.New(msgs.ExeNotFound)
	}

	a.log(msgs.WritingManifest)
	count, err := manifest.WriteManifest(installPath)
	if err != nil {
		a.log(fmt.Sprintf("%s: %v", msgs.ManifestWriteError, err))
		return fmt.Errorf("%s: %w", msgs.ManifestWriteError, err)
	}
	a.log(fmt.Sprintf("%s (%d)", msgs.ManifestWritten, count))

	if stemsDetected && stemsPath != "" {
		stemsCount, err := manifest.WriteManifest(stemsPath)
		if err != nil {
			a.log(fmt.Sprintf("%s (STEM): %v", msgs.ManifestWriteError, err))
			return fmt.Errorf("%s (STEM): %w", msgs.ManifestWriteError, err)
		}
		a.log(fmt.Sprintf("%s: STEM (%d)", msgs.ManifestWritten, stemsCount))
	}
	a.setProgress(0.6)

	a.log(msgs.WritingRegistry)
	if err := registry.SetPreferExternalManifest(); err != nil {
		a.log(fmt.Sprintf("%s: %v", msgs.RegistryWriteError, err))
		return fmt.Errorf("%s: %w", msgs.RegistryWriteError, err)
	}
	a.log(msgs.RegistryWritten)
	a.setProgress(0.8)

	a.log(msgs.RefreshingSystem)
	if err := process.RefreshSystemSettings(); err != nil {
		a.log(fmt.Sprintf("RefreshSystemSettings warning: %v", err))
	}
	a.log(msgs.SystemRefreshed)
	a.setProgress(1.0)

	a.log(msgs.FixCompleteTip)
	manifestOK := detectManifestConfigured(installPath, stemsDetected, stemsPath)
	a.stateMu.Lock()
	a.ManifestConfigured = manifestOK
	a.stateMu.Unlock()

	a.emitEvent("statusUpdate", a.GetStatus())
	return nil
}

// RestoreUnicodeFix reverts the Unicode fix: removes EngineTools-managed .manifest
// files and resets the PreferExternalManifest registry value.
func (a *App) RestoreUnicodeFix() error {
	if !a.installOpMu.TryLock() {
		return a.busyError()
	}
	defer a.installOpMu.Unlock()

	msgs := a.getMessages()

	if !a.confirm(msgs.RestoreConfirmTitle, msgs.RestoreConfirmMessage) {
		a.log("User cancelled restore")
		return ErrCancelled
	}

	a.stateMu.RLock()
	installPath := a.InstallPath
	stemsDetected := a.StemsDetected
	stemsPath := a.StemsPath
	a.stateMu.RUnlock()

	a.setProgress(0)
	a.log(msgs.Checking + "...")

	if err := a.ensureEngineDJStopped(true); err != nil {
		return err
	}
	a.setProgress(0.3)

	var opErrs []error
	a.log(msgs.DeletingManifests)
	if installPath != "" {
		count, err := manifest.DeleteManifests(installPath)
		if err != nil {
			a.log(fmt.Sprintf("%s: %v", msgs.FixFailed, err))
			opErrs = append(opErrs, fmt.Errorf("delete manifests (%s): %w", installPath, err))
		} else {
			a.log(fmt.Sprintf("%s (%d)", msgs.ManifestsDeleted, count))
		}
	}
	if stemsDetected && stemsPath != "" {
		stemsCount, err := manifest.DeleteManifests(stemsPath)
		if err != nil {
			a.log(fmt.Sprintf("%s (STEM): %v", msgs.FixFailed, err))
			opErrs = append(opErrs, fmt.Errorf("delete STEM manifests (%s): %w", stemsPath, err))
		} else {
			a.log(fmt.Sprintf("%s: STEM (%d)", msgs.ManifestsDeleted, stemsCount))
		}
	}
	a.setProgress(0.6)

	a.log(msgs.DeletingRegistry)
	if err := registry.DeletePreferExternalManifest(); err != nil {
		a.log(fmt.Sprintf("%s: %v", msgs.RegistryWriteError, err))
		opErrs = append(opErrs, fmt.Errorf("%s: %w", msgs.RegistryWriteError, err))
	} else {
		a.log(msgs.RegistryDeleted)
	}
	a.setProgress(0.8)

	a.log(msgs.RefreshingSystem)
	if err := process.RefreshSystemSettings(); err != nil {
		a.log(fmt.Sprintf("RefreshSystemSettings warning: %v", err))
	}
	a.log(msgs.SystemRefreshed)
	a.setProgress(1.0)

	manifestOK := detectManifestConfigured(installPath, stemsDetected, stemsPath)
	a.stateMu.Lock()
	a.ManifestConfigured = manifestOK
	a.stateMu.Unlock()

	a.emitEvent("statusUpdate", a.GetStatus())

	if len(opErrs) > 0 {
		return errors.Join(opErrs...)
	}

	a.log(msgs.RestoreCompleteTip)
	return nil
}

// BackupDatabase backs up the active Engine Library m.db into the backup folder,
// with an optional note, and returns the resulting backup file path.
func (a *App) BackupDatabase(note string) (string, error) {
	if !a.dbOpMu.TryLock() {
		return "", a.busyError()
	}
	defer a.dbOpMu.Unlock()

	msgs := a.getMessages()
	a.log(msgs.DBBackingUp)
	path, err := database.BackupDatabase(note, a.dbTargetArgs()...)
	if err != nil {
		a.log(fmt.Sprintf("%s: %v", msgs.DBBackupError, err))
		return "", err
	}
	a.log(fmt.Sprintf("%s: %s", msgs.DBBackupComplete, path))
	return path, nil
}

// ListBackups returns the available database backups, newest first.
func (a *App) ListBackups() ([]database.BackupInfo, error) {
	backups, err := database.ListBackups()
	if err != nil {
		a.log(fmt.Sprintf("ListBackups error: %v", err))
		return nil, err
	}
	if backups == nil {
		return []database.BackupInfo{}, nil
	}
	return backups, nil
}

// RestoreDatabase restores the active Engine Library from the given backup filename.
func (a *App) RestoreDatabase(backupFilename string) error {
	if !a.dbOpMu.TryLock() {
		return a.busyError()
	}
	defer a.dbOpMu.Unlock()

	msgs := a.getMessages()

	if !a.confirm(msgs.DBRestoreConfirmTitle, msgs.DBRestoreConfirmMessage) {
		a.log("User cancelled database restore")
		return ErrCancelled
	}

	if err := a.ensureEngineDJStopped(true); err != nil {
		return err
	}

	a.log(msgs.DBRestoring)
	if err := database.RestoreDatabase(backupFilename, a.dbTargetArgs()...); err != nil {
		a.log(fmt.Sprintf("%s: %v", msgs.FixFailed, err))
		return err
	}
	a.log(msgs.DBRestoreComplete)
	return nil
}

// OptimizeDatabase runs VACUUM and REINDEX on the active Engine Library.
func (a *App) OptimizeDatabase() error {
	if !a.dbOpMu.TryLock() {
		return a.busyError()
	}
	defer a.dbOpMu.Unlock()

	msgs := a.getMessages()

	if err := a.ensureEngineDJStopped(true); err != nil {
		return err
	}

	a.log(msgs.DBOptimizing)
	if err := database.OptimizeDatabase(a.dbTargetArgs()...); err != nil {
		a.log(fmt.Sprintf("%s: %v", msgs.FixFailed, err))
		return err
	}
	a.log(msgs.DBOptimizeComplete)
	return nil
}

func (a *App) ListPlaylists(targetLibrary string) ([]database.PlaylistInfo, error) {
	playlists, err := database.ListPlaylists(a.dbTargetArgs(targetLibrary)...)
	if err != nil {
		a.log(fmt.Sprintf("Playlist error: %v", err))
		return nil, err
	}
	if playlists == nil {
		return []database.PlaylistInfo{}, nil
	}
	return playlists, nil
}

func (a *App) GetPlaylistTracks(playlistID int) ([]database.TrackInfo, error) {
	tracks, err := database.GetPlaylistTracks(playlistID, a.dbTargetArgs()...)
	if err != nil {
		a.log(fmt.Sprintf("Playlist tracks error: %v", err))
		return nil, err
	}
	if tracks == nil {
		return []database.TrackInfo{}, nil
	}
	return tracks, nil
}

// RepairDatabase runs integrity checks and repairs on the active database,
// returning the diagnostic report on success.
func (a *App) RepairDatabase() (string, error) {
	if !a.dbOpMu.TryLock() {
		return "", a.busyError()
	}
	defer a.dbOpMu.Unlock()

	msgs := a.getMessages()

	if err := a.ensureEngineDJStopped(true); err != nil {
		return "", err
	}

	a.log(msgs.DBRepairStart)
	report, err := database.RepairDatabase(a.dbTargetArgs()...)
	if err != nil {
		a.log(fmt.Sprintf("%s: %v", msgs.FixFailed, err))
		if report != "" {
			a.log(report)
		}
		return report, err
	}
	a.log(msgs.DBRepairDone)
	a.log(report)
	return report, nil
}

// AnalyzeLogs analyzes Engine DJ log files and returns statistics.
func (a *App) AnalyzeLogs() (*logs.LogStats, error) {
	a.log("Analyzing Engine DJ log files...")
	stats, err := logs.AnalyzeLogs()
	if err != nil {
		a.log(fmt.Sprintf("Log analysis failed: %v", err))
		return nil, err
	}
	a.log(fmt.Sprintf("Log analysis complete: %d files, %d warnings, %d errors", stats.TotalFiles, stats.WarningCount, stats.ErrorCount))
	return stats, nil
}

// OpenLogsDir opens the Engine DJ logs directory in Explorer.
func (a *App) OpenLogsDir() error {
	logsDir := logs.GetLogsDir()
	if logsDir == "" {
		err := errors.New("logs directory unavailable (LOCALAPPDATA is unset)")
		a.log(err.Error())
		return err
	}
	if _, err := os.Stat(logsDir); err != nil {
		a.log(fmt.Sprintf("Logs directory not found: %v", err))
		return err
	}
	if err := process.OpenDirectory(logsDir); err != nil {
		a.log(fmt.Sprintf("Failed to open logs dir: %v", err))
		return err
	}
	return nil
}

// CleanCache removes Engine DJ's QML and pipeline cache directories.
// This can fix UI glitches and rendering issues after Engine DJ updates.
func (a *App) CleanCache() error {
	if !a.installOpMu.TryLock() {
		return a.busyError()
	}
	defer a.installOpMu.Unlock()

	cacheDir, err := enginePrimeCacheDir()
	if err != nil {
		a.log(fmt.Sprintf("Cache directory invalid: %v", err))
		return err
	}
	fi, err := os.Lstat(cacheDir)
	if os.IsNotExist(err) {
		a.log("Cache directory does not exist; nothing to clean")
		return nil
	}
	if err != nil {
		a.log(fmt.Sprintf("Failed to stat cache directory: %v", err))
		return err
	}
	if fi.Mode()&os.ModeSymlink != 0 || !fi.IsDir() {
		err := fmt.Errorf("cache path is not a regular directory: %s", cacheDir)
		a.log(err.Error())
		return err
	}

	entries, err := os.ReadDir(cacheDir)
	if err != nil {
		a.log(fmt.Sprintf("Failed to read cache directory: %v", err))
		return err
	}
	if len(entries) == 0 {
		a.log("Cache directory is already empty")
		return nil
	}

	if err := a.ensureEngineDJStopped(true); err != nil {
		return err
	}

	entries, err = os.ReadDir(cacheDir)
	if err != nil {
		a.log(fmt.Sprintf("Failed to read cache directory: %v", err))
		return err
	}

	totalRemoved := 0
	var removeErrs []error
	for _, entry := range entries {
		entryPath := filepath.Join(cacheDir, entry.Name())
		if entry.IsDir() {
			if err := os.RemoveAll(entryPath); err != nil {
				a.log(fmt.Sprintf("Failed to remove cache dir %s: %v", entry.Name(), err))
				removeErrs = append(removeErrs, fmt.Errorf("remove %s: %w", entry.Name(), err))
				continue
			}
		} else {
			if err := os.Remove(entryPath); err != nil {
				a.log(fmt.Sprintf("Failed to remove cache file %s: %v", entry.Name(), err))
				removeErrs = append(removeErrs, fmt.Errorf("remove %s: %w", entry.Name(), err))
				continue
			}
		}
		totalRemoved++
	}

	if len(removeErrs) > 0 {
		a.log(fmt.Sprintf("Cleaned %d cache item(s) with %d error(s)", totalRemoved, len(removeErrs)))
		return fmt.Errorf("failed to remove %d cache item(s): %w", len(removeErrs), errors.Join(removeErrs...))
	}

	a.log(fmt.Sprintf("Cleaned %d cache item(s)", totalRemoved))
	return nil
}

// GetCacheSize returns the size of the Engine DJ cache directory in bytes.
func (a *App) GetCacheSize() int64 {
	cacheDir, err := enginePrimeCacheDir()
	if err != nil {
		return 0
	}
	var totalSize int64
	_ = filepath.Walk(cacheDir, func(path string, info os.FileInfo, err error) error {
		if err != nil {
			return nil
		}
		if !info.IsDir() {
			totalSize += info.Size()
		}
		return nil
	})
	return totalSize
}

// ScanMSIOrphans scans the registry for orphaned Engine DJ MSI installer products.
func (a *App) ScanMSIOrphans() ([]msi.OrphanedMSI, error) {
	msgs := a.getMessages()
	a.log(msgs.MSIScanning)
	orphans, err := msi.ScanOrphans()
	if err != nil {
		a.log(fmt.Sprintf("%s: %v", msgs.MSICleanError, err))
		return nil, err
	}
	if len(orphans) == 0 {
		a.log(msgs.MSINoOrphans)
		return []msi.OrphanedMSI{}, nil
	}
	a.log(fmt.Sprintf(msgs.MSIFoundOrphans, len(orphans)))
	return orphans, nil
}

// CleanMSIOrphans removes the given MSI products via msizap and returns the number
// of cleaned products.
func (a *App) CleanMSIOrphans(productCodes []string) (int, error) {
	if !a.installOpMu.TryLock() {
		return 0, a.busyError()
	}
	defer a.installOpMu.Unlock()

	msgs := a.getMessages()

	if len(productCodes) == 0 {
		return 0, errors.New("no MSI product codes selected")
	}

	if !a.confirm(msgs.MSIConfirmTitle, msgs.MSIConfirmMessage) {
		a.log("User cancelled MSI cleanup")
		return 0, ErrCancelled
	}

	a.log(msgs.MSICleaning)
	cleaned := 0
	var cleanErrs []error
	for _, code := range productCodes {
		if err := msi.CleanOrphan(code); err != nil {
			a.log(fmt.Sprintf("%s: %s - %v", msgs.MSICleanError, code, err))
			cleanErrs = append(cleanErrs, fmt.Errorf("%s: %w", code, err))
			continue
		}
		cleaned++
	}
	if len(cleanErrs) > 0 {
		return cleaned, fmt.Errorf("%s: %w", msgs.MSICleanError, errors.Join(cleanErrs...))
	}
	a.log(msgs.MSICleanComplete)
	return cleaned, nil
}

func (a *App) HandleUTF8AlreadyEnabled() string {
	msgs := a.getMessages()
	a.log(msgs.UTF8AlreadyEnabledTip)
	return msgs.UTF8AlreadyEnabled + "\n" + msgs.UTF8AlreadyEnabledTip
}

func (a *App) OpenRegionSettings() error {
	if err := process.OpenControlPanel(); err != nil {
		a.log(fmt.Sprintf("Failed to open region settings: %v", err))
		return err
	}
	a.log("Opened region settings")
	return nil
}

func (a *App) OpenRepository() {
	if ctx := a.getContext(); ctx != nil {
		wailsRuntime.BrowserOpenURL(ctx, "https://github.com/LaokeQwQ/EngineTools")
	}
}

// OpenInstallDir opens the Engine DJ install directory in Explorer.
func (a *App) OpenInstallDir() error {
	installPath := a.getInstallPath()
	if installPath == "" {
		return errors.New(a.getMessages().InstallPathNotFound)
	}
	if err := process.OpenDirectory(installPath); err != nil {
		a.log(fmt.Sprintf("Failed to open install directory: %v", err))
		return err
	}
	return nil
}

// OpenStemsDir opens the STEM processor directory in Explorer.
func (a *App) OpenStemsDir() error {
	a.stateMu.RLock()
	stemsPath := a.StemsPath
	a.stateMu.RUnlock()
	if stemsPath == "" {
		return errors.New(a.getMessages().StemsNotFound)
	}
	if err := process.OpenDirectory(stemsPath); err != nil {
		a.log(fmt.Sprintf("Failed to open STEM directory: %v", err))
		return err
	}
	return nil
}

// OpenDBDir opens the folder containing the Engine Library database in Explorer,
// with the m.db file selected.
func (a *App) OpenDBDir() error {
	dbPath := a.getDBPath()
	if dbPath == "" {
		return errors.New(a.getMessages().DBLibraryNotFound)
	}
	if err := process.OpenDirectory(dbPath); err != nil {
		a.log(fmt.Sprintf("Failed to open database directory: %v", err))
		return err
	}
	return nil
}

// ListDrives returns the mounted drives that contain an Engine Library along
// with each library's track count.
func (a *App) ListDrives() []DriveInfo {
	allDrives := database.ListDrives()
	result := []DriveInfo{}

	for _, drive := range allDrives {
		dbPath, err := database.FindInDrive(drive)
		if err != nil {
			continue
		}

		trackCount, err := database.CountTracks(dbPath)
		if err != nil {
			a.log(fmt.Sprintf("CountTracks error (%s): %v", drive, err))
			trackCount = 0
		}

		result = append(result, DriveInfo{
			Letter:     drive,
			TrackCount: trackCount,
		})
	}

	return result
}

// SelectDrive scans the given drive for an Engine Library and, if found, pins
// it as the active database synchronously and returns fresh StatusInfo.
// Passing an empty drive resets back to automatic library detection.
func (a *App) SelectDrive(drive string) (StatusInfo, error) {
	if !a.dbOpMu.TryLock() {
		return a.GetStatus(), a.busyError()
	}
	defer a.dbOpMu.Unlock()

	msgs := a.getMessages()
	trimmed := strings.TrimSpace(drive)
	if trimmed == "" {
		database.ClearLibraryPath()
		a.detectStatus()
		return a.GetStatus(), nil
	}

	path, err := database.FindInDrive(trimmed)
	if err != nil {
		a.log(fmt.Sprintf("%s: %s (%v)", msgs.DBDriveNotFound, trimmed, err))
		return a.GetStatus(), fmt.Errorf("%s: %w", msgs.DBDriveNotFound, err)
	}
	database.SetLibraryPath(path)
	a.log(fmt.Sprintf("%s: %s", msgs.DBLibraryPathLabel, path))
	a.detectStatus()
	return a.GetStatus(), nil
}

func (a *App) SetLanguage(lang string) error {
	parsed, err := validateLanguage(lang)
	if err != nil {
		return err
	}
	if err := storage.UpdateSettings(func(s *storage.Settings) { s.Language = string(parsed) }); err != nil {
		return err
	}
	a.stateMu.Lock()
	a.lang = parsed
	a.stateMu.Unlock()
	a.detectStatus()
	return nil
}

// ---- Settings & Compatibility ----

func (a *App) GetSettings() (storage.Settings, error) {
	s, err := storage.ReadSettings()
	if s.Language == "" {
		s.Language = string(a.getLang())
	}
	return s, err
}

func (a *App) ClearCompatibilityRecords(key string) error {
	return a.cache.ClearCompatibilityRecords(key)
}

func (a *App) SaveSettings(settings storage.Settings) error {
	if settings.Theme != "orange" && settings.Theme != "dark" && settings.Theme != "light" {
		return fmt.Errorf("unknown UI theme: %s", settings.Theme)
	}
	parsedLang, err := validateLanguage(settings.Language)
	if err != nil {
		return err
	}
	if err := storage.UpdateSettings(func(s *storage.Settings) {
		s.Language = string(parsedLang)
		s.Theme = settings.Theme
		s.SquareCorners = settings.SquareCorners
		s.AlwaysOnTop = settings.AlwaysOnTop
		s.ExperimentalEnabled = settings.ExperimentalEnabled
	}); err != nil {
		return err
	}
	a.stateMu.Lock()
	a.lang = parsedLang
	a.stateMu.Unlock()
	return nil
}

// ---- ID3 Editor ----

// audioFileDialogPattern builds the Wails file dialog filter pattern from
// id3.SupportedExtensions() so picker filters always match supported formats.
func audioFileDialogPattern() string {
	exts := id3.SupportedExtensions()
	patterns := make([]string, len(exts))
	for i, ext := range exts {
		patterns[i] = "*" + ext
	}
	return strings.Join(patterns, ";")
}

// ID3PickFile opens a native file dialog for the user to select a supported audio file.
func (a *App) ID3PickFile() string {
	ctx := a.getContext()
	if ctx == nil {
		return ""
	}
	path, err := wailsRuntime.OpenFileDialog(ctx, wailsRuntime.OpenDialogOptions{
		Title: "Select Audio File",
		Filters: []wailsRuntime.FileFilter{
			{DisplayName: "Audio Files", Pattern: audioFileDialogPattern()},
		},
	})
	if err != nil || path == "" {
		return ""
	}
	return path
}

// ID3PickImage opens a native file dialog for the user to select a cover image.
func (a *App) ID3PickImage() string {
	ctx := a.getContext()
	if ctx == nil {
		return ""
	}
	imgPath, err := wailsRuntime.OpenFileDialog(ctx, wailsRuntime.OpenDialogOptions{
		Title: "Select Cover Image",
		Filters: []wailsRuntime.FileFilter{
			{DisplayName: "Images", Pattern: "*.jpg;*.jpeg;*.png;*.gif;*.bmp;*.webp"},
		},
	})
	if err != nil || imgPath == "" {
		return ""
	}
	return imgPath
}

// ID3ReadTag reads audio tags from the given file.
func (a *App) ID3ReadTag(filePath string) (id3.TagInfo, error) {
	info, err := id3.ReadTag(filePath)
	if err != nil {
		a.log(fmt.Sprintf("ID3 read error: %v", err))
		return id3.TagInfo{}, err
	}
	return info, nil
}

// ID3WriteTag writes the given metadata to the file.
func (a *App) ID3WriteTag(filePath, title, artist, album, year, genre string) error {
	if !a.audioOpMu.TryLock() {
		return a.busyError()
	}
	defer a.audioOpMu.Unlock()

	if err := id3.WriteTag(filePath, title, artist, album, year, genre); err != nil {
		a.log(fmt.Sprintf("ID3 write error: %v", err))
		return err
	}
	a.log(fmt.Sprintf("ID3 tags saved: %s", filepath.Base(filePath)))
	return nil
}

// ID3GetCover returns the cover art as a base64 data URI, or "" if no cover exists.
func (a *App) ID3GetCover(filePath string) (string, error) {
	data, err := id3.GetCoverBase64(filePath)
	if err != nil {
		a.log(fmt.Sprintf("ID3 cover read error: %v", err))
		return "", err
	}
	return data, nil
}

// ID3SetCover embeds imagePath into audioPath. When imagePath is empty, opens
// a native image picker dialog first (returning ErrCancelled if dismissed).
func (a *App) ID3SetCover(audioPath, imagePath string) error {
	if !a.audioOpMu.TryLock() {
		return a.busyError()
	}
	defer a.audioOpMu.Unlock()

	if strings.TrimSpace(audioPath) == "" {
		return errors.New("audio file path is empty")
	}
	imgPath := strings.TrimSpace(imagePath)
	if imgPath == "" {
		imgPath = a.ID3PickImage()
		if imgPath == "" {
			return ErrCancelled
		}
	}

	if err := id3.SetCover(audioPath, imgPath); err != nil {
		a.log(fmt.Sprintf("ID3 set cover error: %v", err))
		return err
	}
	a.log(fmt.Sprintf("Cover set: %s", filepath.Base(audioPath)))
	return nil
}

// ID3ClearCover removes embedded cover art from the file.
func (a *App) ID3ClearCover(filePath string) error {
	if !a.audioOpMu.TryLock() {
		return a.busyError()
	}
	defer a.audioOpMu.Unlock()

	if err := id3.ClearCover(filePath); err != nil {
		a.log(fmt.Sprintf("ID3 clear cover error: %v", err))
		return err
	}
	a.log(fmt.Sprintf("Cover cleared: %s", filepath.Base(filePath)))
	return nil
}

// ID3ClearAll removes all metadata tags and cover art from the file.
func (a *App) ID3ClearAll(filePath string) error {
	if !a.audioOpMu.TryLock() {
		return a.busyError()
	}
	defer a.audioOpMu.Unlock()

	if err := id3.ClearAllTags(filePath); err != nil {
		a.log(fmt.Sprintf("ID3 clear all error: %v", err))
		return err
	}
	a.log(fmt.Sprintf("All tags cleared: %s", filepath.Base(filePath)))
	return nil
}

func (a *App) ID3HasAntiPiracyBackup(dir string) bool {
	return id3.HasAntiPiracyBackup(dir)
}

func (a *App) ID3HasAntiPiracyBackupKey(backupKey string) bool {
	return id3.HasAntiPiracyBackupKey(backupKey)
}

func (a *App) ID3HasAntiPiracyBackupPlaylist(playlistID int, targetLibrary string) bool {
	resolved := a.resolveLibraryPath(targetLibrary)
	if id3.HasAntiPiracyBackupKey(playlistBackupKey(playlistID, resolved)) {
		return true
	}
	if resolved != "" {
		return id3.HasAntiPiracyBackupKey(fmt.Sprintf("playlist_%d", playlistID))
	}
	return false
}

func (a *App) ID3AntiPiracyV1(dir string) (int, error) {
	if !a.audioOpMu.TryLock() {
		return 0, a.busyError()
	}
	defer a.audioOpMu.Unlock()

	count, err := id3.AntiPiracyV1(dir)
	if err != nil {
		a.log(fmt.Sprintf("Anti-piracy v1 error: %v", err))
		return count, err
	}
	a.log(fmt.Sprintf("Anti-piracy v1: cleared %d file(s)", count))
	return count, nil
}

func (a *App) ID3AntiPiracyV2(dir string) (int, error) {
	if !a.audioOpMu.TryLock() {
		return 0, a.busyError()
	}
	defer a.audioOpMu.Unlock()

	count, err := id3.AntiPiracyV2(dir)
	if err != nil {
		a.log(fmt.Sprintf("Anti-piracy v2 error: %v", err))
		return count, err
	}
	a.log(fmt.Sprintf("Anti-piracy v2: shuffled %d file(s)", count))
	return count, nil
}

func (a *App) ID3AntiPiracyRestore(dir string) (int, error) {
	if !a.audioOpMu.TryLock() {
		return 0, a.busyError()
	}
	defer a.audioOpMu.Unlock()

	count, err := id3.AntiPiracyRestore(dir)
	if err != nil {
		a.log(fmt.Sprintf("Anti-piracy restore error: %v", err))
		return count, err
	}
	a.log(fmt.Sprintf("Anti-piracy restore: restored %d file(s)", count))
	return count, nil
}

// ID3AntiPiracyV1Paths clears basic tags for an explicit list of file paths.
func (a *App) ID3AntiPiracyV1Paths(paths []string, backupKey string) (int, error) {
	if !a.audioOpMu.TryLock() {
		return 0, a.busyError()
	}
	defer a.audioOpMu.Unlock()

	count, err := id3.AntiPiracyV1Files(paths, backupKey)
	if err != nil {
		a.log(fmt.Sprintf("Anti-piracy v1 paths error: %v", err))
		return count, err
	}
	a.log(fmt.Sprintf("Anti-piracy v1: cleared %d file(s)", count))
	return count, nil
}

// ID3AntiPiracyV2Paths shuffles basic tags among an explicit list of file paths.
func (a *App) ID3AntiPiracyV2Paths(paths []string, backupKey string) (int, error) {
	if !a.audioOpMu.TryLock() {
		return 0, a.busyError()
	}
	defer a.audioOpMu.Unlock()

	count, err := id3.AntiPiracyV2Files(paths, backupKey)
	if err != nil {
		a.log(fmt.Sprintf("Anti-piracy v2 paths error: %v", err))
		return count, err
	}
	a.log(fmt.Sprintf("Anti-piracy v2: shuffled %d file(s)", count))
	return count, nil
}

// ID3AntiPiracyRestorePaths restores from the backup identified by backupKey.
func (a *App) ID3AntiPiracyRestorePaths(backupKey string) (int, error) {
	if !a.audioOpMu.TryLock() {
		return 0, a.busyError()
	}
	defer a.audioOpMu.Unlock()

	count, err := id3.AntiPiracyRestoreFiles(backupKey)
	if err != nil {
		a.log(fmt.Sprintf("Anti-piracy restore paths error: %v", err))
		return count, err
	}
	a.log(fmt.Sprintf("Anti-piracy restore: restored %d file(s)", count))
	return count, nil
}

// playlistBackupKey scopes a playlist backup to one library so two libraries
// with the same playlist ID cannot overwrite each other's backup.
func playlistBackupKey(playlistID int, targetLibrary string) string {
	if targetLibrary == "" {
		return fmt.Sprintf("playlist_%d", playlistID)
	}
	sum := sha256.Sum256([]byte(strings.ToLower(filepath.Clean(targetLibrary))))
	return fmt.Sprintf("playlist_%x_%d", sum[:6], playlistID)
}

// ID3AntiPiracyV1Playlist clears basic tags for all tracks in the given playlist.
func (a *App) ID3AntiPiracyV1Playlist(playlistID int, targetLibrary string) (int, error) {
	if !a.audioOpMu.TryLock() {
		return 0, a.busyError()
	}
	defer a.audioOpMu.Unlock()

	resolved := a.resolveLibraryPath(targetLibrary)
	tracks, err := database.GetPlaylistTrackPaths(playlistID, a.dbTargetArgs(resolved)...)
	if err != nil {
		a.log(fmt.Sprintf("Anti-piracy playlist fetch error: %v", err))
		return 0, err
	}
	if len(tracks) == 0 {
		err := fmt.Errorf("playlist %d contains no tracks", playlistID)
		a.log(fmt.Sprintf("Anti-piracy playlist error: %v", err))
		return 0, err
	}

	paths := make([]string, len(tracks))
	for i, t := range tracks {
		paths[i] = t.Path
	}
	key := playlistBackupKey(playlistID, resolved)
	count, err := id3.AntiPiracyV1Files(paths, key)
	if err != nil {
		a.log(fmt.Sprintf("Anti-piracy v1 playlist error: %v", err))
		return count, err
	}
	a.log(fmt.Sprintf("Anti-piracy v1 playlist %d: cleared %d file(s)", playlistID, count))
	return count, nil
}

// ID3AntiPiracyV2Playlist shuffles basic tags among all tracks in the given playlist.
func (a *App) ID3AntiPiracyV2Playlist(playlistID int, targetLibrary string) (int, error) {
	if !a.audioOpMu.TryLock() {
		return 0, a.busyError()
	}
	defer a.audioOpMu.Unlock()

	resolved := a.resolveLibraryPath(targetLibrary)
	tracks, err := database.GetPlaylistTrackPaths(playlistID, a.dbTargetArgs(resolved)...)
	if err != nil {
		a.log(fmt.Sprintf("Anti-piracy playlist fetch error: %v", err))
		return 0, err
	}
	if len(tracks) == 0 {
		err := fmt.Errorf("playlist %d contains no tracks", playlistID)
		a.log(fmt.Sprintf("Anti-piracy playlist error: %v", err))
		return 0, err
	}

	paths := make([]string, len(tracks))
	for i, t := range tracks {
		paths[i] = t.Path
	}
	key := playlistBackupKey(playlistID, resolved)
	count, err := id3.AntiPiracyV2Files(paths, key)
	if err != nil {
		a.log(fmt.Sprintf("Anti-piracy v2 playlist error: %v", err))
		return count, err
	}
	a.log(fmt.Sprintf("Anti-piracy v2 playlist %d: shuffled %d file(s)", playlistID, count))
	return count, nil
}

// ID3AntiPiracyRestorePlaylist restores basic tags from the playlist backup.
func (a *App) ID3AntiPiracyRestorePlaylist(playlistID int, targetLibrary string) (int, error) {
	if !a.audioOpMu.TryLock() {
		return 0, a.busyError()
	}
	defer a.audioOpMu.Unlock()

	resolved := a.resolveLibraryPath(targetLibrary)
	key := playlistBackupKey(playlistID, resolved)
	count, err := id3.AntiPiracyRestoreFiles(key)
	if errors.Is(err, id3.ErrNoBackup) && resolved != "" {
		// Fallback only when the scoped backup does not exist (legacy pre-scoped backup).
		legacy := fmt.Sprintf("playlist_%d", playlistID)
		count, err = id3.AntiPiracyRestoreFiles(legacy)
	}
	if err != nil {
		a.log(fmt.Sprintf("Anti-piracy restore playlist error: %v", err))
		return count, err
	}
	a.log(fmt.Sprintf("Anti-piracy restore playlist %d: restored %d file(s)", playlistID, count))
	return count, nil
}

func (a *App) ID3PickDir() string {
	ctx := a.getContext()
	if ctx == nil {
		return ""
	}
	dir, err := wailsRuntime.OpenDirectoryDialog(ctx, wailsRuntime.OpenDialogOptions{
		Title: "Select Music Directory",
	})
	if err != nil || dir == "" {
		return ""
	}
	return dir
}

// ---- USB Unlock ----

// USBUnlockAvailable checks if any removable/external drive with "Engine Library" is present.
// Returns the drive letter (e.g. "E:") if found, otherwise "".
func (a *App) USBUnlockAvailable() string {
	return unlock.FindRemovableDriveWithLibrary()
}

// USBUnlockScan scans for processes blocking the given removable drive
// (excluding Engine DJ apps and critical Windows system processes).
func (a *App) USBUnlockScan(driveLetter string) ([]unlock.HandleInfo, error) {
	drive, err := unlock.ValidateDriveLetter(driveLetter)
	if err != nil {
		a.log(fmt.Sprintf("USB unlock scan error: %v", err))
		return nil, err
	}
	procs, err := unlock.FindBlockingProcesses(drive)
	if err != nil {
		a.log(fmt.Sprintf("USB unlock scan error: %v", err))
		return nil, err
	}
	if len(procs) == 0 {
		a.log("No blocking processes found")
		return []unlock.HandleInfo{}, nil
	}
	a.log(fmt.Sprintf("Found %d blocking process(es) on %s", len(procs), drive))
	return procs, nil
}

// USBUnlockKill terminates blocking processes on the given removable drive
// and returns the number of terminated processes.
func (a *App) USBUnlockKill(driveLetter string) (int, error) {
	if !a.usbOpMu.TryLock() {
		return 0, a.busyError()
	}
	defer a.usbOpMu.Unlock()

	drive, err := unlock.ValidateDriveLetter(driveLetter)
	if err != nil {
		a.log(fmt.Sprintf("USB unlock error: %v", err))
		return 0, err
	}
	procs, err := unlock.FindBlockingProcesses(drive)
	if err != nil {
		a.log(fmt.Sprintf("USB unlock error: %v", err))
		return 0, err
	}
	if len(procs) == 0 {
		a.log("No blocking processes to kill")
		return 0, nil
	}

	pids := make([]uint32, len(procs))
	for i, p := range procs {
		pids[i] = p.PID
	}

	killed, killErrs, err := unlock.KillProcessesOnDrive(drive, pids)
	if err != nil {
		a.log(fmt.Sprintf("USB unlock error: %v", err))
		return killed, err
	}
	a.log(fmt.Sprintf("Killed %d process(es) on %s", killed, drive))
	for _, e := range killErrs {
		a.log("  " + e)
	}
	if len(killErrs) > 0 {
		return killed, fmt.Errorf("terminated %d process(es) with %d error(s): %s", killed, len(killErrs), strings.Join(killErrs, "; "))
	}
	return killed, nil
}

// ---- MIDI 2.0 Toggle ----

// MIDI2Status returns "disabled" if MIDI 2.0 is currently disabled, "enabled" otherwise,
// or "unavailable" if MIDI 2.0 services don't exist on this system.
func (a *App) MIDI2Status() string {
	disabled, err := midi.IsMIDI2Disabled()
	if err != nil {
		return "unavailable"
	}
	if disabled {
		return "disabled"
	}
	return "enabled"
}

// MIDI2Disable sets all MIDI 2.0 service registry entries to disabled (Start=4).
// Does NOT touch the classic MIDI 1.0 service.
func (a *App) MIDI2Disable() error {
	count, err := midi.DisableMIDI2()
	if err != nil {
		a.log(fmt.Sprintf("MIDI 2.0 disable error: %v", err))
		return err
	}
	a.log(fmt.Sprintf("MIDI 2.0 disabled (%d services)", count))
	return nil
}

// MIDI2Enable restores all MIDI 2.0 service registry entries to their saved Start values.
func (a *App) MIDI2Enable() error {
	count, err := midi.EnableMIDI2()
	if err != nil {
		a.log(fmt.Sprintf("MIDI 2.0 enable error: %v", err))
		return err
	}
	a.log(fmt.Sprintf("MIDI 2.0 re-enabled (%d services)", count))
	return nil
}

// CheckForUpdates checks for new releases (Forgejo priority, GitHub fallback).
func (a *App) CheckForUpdates(currentVersion string) map[string]interface{} {
	release, hasUpdate, err := update.CheckUpdate(currentVersion)
	if err != nil {
		a.log(fmt.Sprintf("Update check failed: %v", err))
		return map[string]interface{}{
			"error": err.Error(),
		}
	}
	if release == nil || !update.ValidateReleaseURL(release.HTMLURL) {
		const msg = "untrusted or invalid release URL"
		a.log("Update check rejected: " + msg)
		return map[string]interface{}{
			"error": msg,
		}
	}

	return map[string]interface{}{
		"hasUpdate": hasUpdate,
		"version":   release.TagName,
		"name":      release.Name,
		"notes":     release.Body,
		"url":       release.HTMLURL,
	}
}

func (a *App) GetMessages() i18n.Messages {
	return a.getMessages()
}

func (a *App) GetAvailableLanguages() []map[string]string {
	langs := i18n.AvailableLangs()
	result := make([]map[string]string, len(langs))
	for i, l := range langs {
		result[i] = map[string]string{
			"code":   string(l),
			"native": i18n.LangDisplayName(l),
		}
	}
	return result
}

func (a *App) GetEngineCacheStatus() uifix.State {
	directory := a.getInstallPath()
	if directory == "" {
		directory, _ = registry.FindEngineDJInstallPath()
	}
	return a.cache.Status(directory)
}

func (a *App) InstallEngineCache() error {
	if !a.installOpMu.TryLock() {
		return a.busyError()
	}
	defer a.installOpMu.Unlock()

	directory := a.getInstallPath()
	var err error
	if directory == "" {
		directory, err = registry.FindEngineDJInstallPath()
	}
	if err == nil {
		err = a.cache.Install(directory)
	}
	if err != nil {
		a.log(err.Error())
		return err
	}
	a.log("Engine DJ cache installed: version.dll")
	return nil
}

func (a *App) UninstallEngineCache() error {
	if !a.installOpMu.TryLock() {
		return a.busyError()
	}
	defer a.installOpMu.Unlock()

	directory := a.getInstallPath()
	var err error
	if directory == "" {
		directory, err = registry.FindEngineDJInstallPath()
	}
	if err == nil {
		err = a.cache.Uninstall(directory)
	}
	if err != nil {
		a.log(err.Error())
		return err
	}
	a.log("Engine DJ cache uninstalled")
	return nil
}

// LogExperimentalEnabled records activation in setting.json.
func (a *App) LogExperimentalEnabled() error {
	if err := experimental.LogEnabled(); err != nil {
		a.log(fmt.Sprintf("experimental log error: %v", err))
		return err
	}
	a.log("Experimental features enabled (recorded in setting.json)")
	return nil
}

// ---- Cover Art Compression ----

// CompressCovers compresses embedded cover art in all tracks (playlistID=-1)
// or in a specific playlist. Covers larger than maxKB kilobytes are
// re-encoded as JPEG at progressively lower quality until they fit.
// Returns a JSON-serialisable summary of the operation.
func (a *App) CompressCovers(playlistID int, maxKB int, targetLibrary string) map[string]interface{} {
	if !a.audioOpMu.TryLock() {
		return map[string]interface{}{"error": a.busyError().Error()}
	}
	defer a.audioOpMu.Unlock()

	const defaultMaxKB = 1024
	if maxKB <= 0 {
		maxKB = defaultMaxKB
	}
	maxBytes := int64(maxKB) * 1024

	dbArgs := a.dbTargetArgs(targetLibrary)
	var tracks []database.TrackPath
	var err error
	if playlistID < 0 {
		a.log("Cover compression: loading entire library tracks...")
		tracks, err = database.GetAllTrackPaths(dbArgs...)
	} else {
		a.log(fmt.Sprintf("Cover compression: loading tracks for playlist %d...", playlistID))
		tracks, err = database.GetPlaylistTrackPaths(playlistID, dbArgs...)
	}
	if err != nil {
		a.log(fmt.Sprintf("CompressCovers fetch error: %v", err))
		return map[string]interface{}{"error": err.Error()}
	}

	ctx := a.getContext()
	total := len(tracks)
	compressed := 0
	skipped := 0
	failed := 0
	cancelled := false
	var savedBytes int64
	errList := []string{}

	a.log(fmt.Sprintf("Cover compression: %d track(s), target <= %d KB", total, maxKB))
	a.setProgress(0)

	for i, t := range tracks {
		if ctx != nil && ctx.Err() != nil {
			cancelled = true
			a.log("Cover compression cancelled due to application shutdown")
			break
		}
		if i%20 == 0 && total > 0 {
			a.setProgress(float64(i) / float64(total))
		}

		res, err := id3.CompressCover(t.Path, maxBytes)
		if err != nil {
			failed++
			errList = append(errList, fmt.Sprintf("%s: %v", filepath.Base(t.Path), err))
			continue
		}
		if res.Skipped {
			skipped++
		} else {
			compressed++
			savedBytes += res.OriginalSize - res.FinalSize
		}
	}

	a.setProgress(1.0)
	a.log(fmt.Sprintf("Cover compression complete: compressed=%d skipped=%d failed=%d saved=%s",
		compressed, skipped, failed, formatSavedBytes(savedBytes)))

	res := map[string]interface{}{
		"total":      total,
		"compressed": compressed,
		"skipped":    skipped,
		"failed":     failed,
		"savedBytes": savedBytes,
		"errors":     errList,
	}
	if cancelled {
		res["cancelled"] = true
	}
	return res
}

func formatSavedBytes(b int64) string {
	if b < 1024 {
		return fmt.Sprintf("%d B", b)
	}
	if b < 1024*1024 {
		return fmt.Sprintf("%.1f KB", float64(b)/1024)
	}
	return fmt.Sprintf("%.1f MB", float64(b)/1024/1024)
}

// ---- Library Stats & Play History ----

// GetLibraryStats returns aggregate statistics about the active Engine Library.
func (a *App) GetLibraryStats() (*database.LibraryStats, error) {
	stats, err := database.GetLibraryStats(a.dbTargetArgs()...)
	if err != nil {
		a.log(fmt.Sprintf("GetLibraryStats error: %v", err))
		return nil, err
	}
	return stats, nil
}

// GetPlayStats returns play-history statistics (most played, recently played, never played).
func (a *App) GetPlayStats() (*database.PlayStats, error) {
	stats, err := database.GetPlayStats(a.dbTargetArgs()...)
	if err != nil {
		a.log(fmt.Sprintf("GetPlayStats error: %v", err))
		return nil, err
	}
	return stats, nil
}

// ---- Missing Track Scanner ----

// ScanMissingTracks returns all tracks where the file is no longer available.
func (a *App) ScanMissingTracks(targetLibrary string) ([]database.MissingTrack, error) {
	tracks, err := database.FindMissingTracks(a.dbTargetArgs(targetLibrary)...)
	if err != nil {
		a.log(fmt.Sprintf("ScanMissingTracks error: %v", err))
		return nil, err
	}
	if tracks == nil {
		tracks = []database.MissingTrack{}
	}
	a.log(fmt.Sprintf("Missing track scan complete: found %d track(s)", len(tracks)))
	return tracks, nil
}

// RemoveMissingTracks deletes the given track IDs from the library (only if unavailable)
// and returns the number of removed records.
func (a *App) RemoveMissingTracks(ids []int, targetLibrary string) (int, error) {
	if !a.dbOpMu.TryLock() {
		return 0, a.busyError()
	}
	defer a.dbOpMu.Unlock()

	if err := a.ensureEngineDJStopped(true); err != nil {
		return 0, err
	}

	n, err := database.RemoveMissingTracks(ids, a.dbTargetArgs(targetLibrary)...)
	if err != nil {
		a.log(fmt.Sprintf("RemoveMissingTracks error: %v", err))
		return 0, err
	}
	a.log(fmt.Sprintf("Removed %d missing track record(s) from database", n))
	return n, nil
}

// ---- BPM / Key Sync ----

// GetSyncableTracks returns all analyzed tracks with BPM/Key data ready for write-back.
func (a *App) GetSyncableTracks(targetLibrary string) ([]database.SyncableTrack, error) {
	tracks, err := database.GetSyncableTracks(a.dbTargetArgs(targetLibrary)...)
	if err != nil {
		a.log(fmt.Sprintf("GetSyncableTracks error: %v", err))
		return nil, err
	}
	if tracks == nil {
		tracks = []database.SyncableTrack{}
	}
	return tracks, nil
}

// SyncBPMKeyToTags writes Engine DJ's BPM and musical key analysis back into
// each track file's tags across all supported audio containers.
// Returns a JSON-serialisable summary of successes and failures.
func (a *App) SyncBPMKeyToTags(targetLibrary string) map[string]interface{} {
	if !a.audioOpMu.TryLock() {
		return map[string]interface{}{"error": a.busyError().Error()}
	}
	defer a.audioOpMu.Unlock()

	a.log("Loading analyzed BPM/Key tracks...")
	tracks, err := database.GetSyncableTracks(a.dbTargetArgs(targetLibrary)...)
	if err != nil {
		a.log(fmt.Sprintf("SyncBPMKeyToTags: fetch error: %v", err))
		return map[string]interface{}{"error": err.Error()}
	}

	ctx := a.getContext()
	total := len(tracks)
	success := 0
	failed := 0
	cancelled := false
	errList := []string{}

	a.setProgress(0)
	for i, t := range tracks {
		if ctx != nil && ctx.Err() != nil {
			cancelled = true
			a.log("BPM/Key write-back cancelled due to application shutdown")
			break
		}
		if i%10 == 0 && total > 0 {
			a.setProgress(float64(i) / float64(total))
		}

		bpmStr := ""
		if t.BPM > 0 {
			bpmStr = fmt.Sprintf("%.2f", t.BPM)
		}

		if err := id3.WriteBPMKey(t.Path, bpmStr, t.ID3Key); err != nil {
			failed++
			errList = append(errList, fmt.Sprintf("%s: %v", filepath.Base(t.Path), err))
		} else {
			success++
		}
	}

	a.setProgress(1.0)
	a.log(fmt.Sprintf("BPM/Key write-back complete: success=%d failed=%d total=%d", success, failed, total))

	res := map[string]interface{}{
		"total":   total,
		"success": success,
		"failed":  failed,
		"errors":  errList,
	}
	if cancelled {
		res["cancelled"] = true
	}
	return res
}
