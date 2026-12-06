package storage

import (
	"crypto/sha256"
	"encoding/json"
	"encoding/xml"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"
)

var (
	settingsMu sync.Mutex

	baseDirMu       sync.RWMutex
	baseDirOverride string

	ErrCorruptSettings = errors.New("corrupt setting.json")
)

func baseDir() string {
	baseDirMu.RLock()
	override := baseDirOverride
	baseDirMu.RUnlock()
	if override != "" {
		return override
	}
	exe, err := os.Executable()
	if err != nil {
		panic(err)
	}
	return filepath.Dir(exe)
}

// Path is anchored to the executable, never the caller's working directory.
func Path(parts ...string) string {
	return filepath.Join(append([]string{baseDir()}, parts...)...)
}

type CompatibilityResult struct {
	Hashes    map[string]string `json:"hashes"`
	Callers   []uint32          `json:"callers"`
	Validator string            `json:"validator"`
	CheckedAt string            `json:"checkedAt"`
}

type Settings struct {
	EngineDJCompatibility   map[string]CompatibilityResult `json:"engineDJCompatibility,omitempty"`
	Language                string                         `json:"language"`
	Theme                   string                         `json:"theme"`
	SquareCorners           bool                           `json:"squareCorners"`
	AlwaysOnTop             bool                           `json:"alwaysOnTop"`
	ExperimentalEnabled     bool                           `json:"experimentalEnabled"`
	ExperimentalActivations []string                       `json:"experimentalActivations,omitempty"`
	TermsAccepted           bool                           `json:"termsAccepted"`
	MIDI2OriginalStarts     map[string]uint32              `json:"midi2OriginalStarts,omitempty"`
}

const (
	ioReparseTagSurrogateBit uint32 = 0x20000000
	ioReparseTagCloudMask    uint32 = 0xFFFF0FFF
	ioReparseTagCloudBase    uint32 = 0x9000001A
	ioReparseTagDedup        uint32 = 0x80000013
)

// isAllowedNonSurrogateReparseTag permits ONLY verified non-surrogate Windows
// cloud-files (OneDrive KFM: IO_REPARSE_TAG_CLOUD*) and NTFS data deduplication
// (IO_REPARSE_TAG_DEDUP). All NTFS junctions (0xA0000003), symlinks
// (0xA000000C), name-surrogate tags (bit 0x20000000), and unknown tags return
// false (fail closed).
func isAllowedNonSurrogateReparseTag(tag uint32) bool {
	if tag&ioReparseTagSurrogateBit != 0 {
		return false
	}
	if (tag & ioReparseTagCloudMask) == ioReparseTagCloudBase {
		return true
	}
	return tag == ioReparseTagDedup
}

func checkNotReparsePoint(path string) error {
	if path == "" {
		return nil
	}
	rp, err := isReparsePoint(path)
	if err != nil {
		return err
	}
	if rp {
		return fmt.Errorf("refusing symlink or reparse point: %s", path)
	}
	return nil
}

func readSettings() (Settings, error) {
	s := Settings{Theme: "orange"}
	settingsPath := Path("setting.json")
	if err := checkNotReparsePoint(settingsPath); err != nil {
		return s, err
	}
	data, err := os.ReadFile(settingsPath)
	if os.IsNotExist(err) {
		return s, nil
	}
	if err != nil {
		return s, err
	}
	if err = json.Unmarshal(data, &s); err != nil {
		return s, fmt.Errorf("%w: %v", ErrCorruptSettings, err)
	}
	return s, nil
}

func ReadSettings() (Settings, error) {
	settingsMu.Lock()
	defer settingsMu.Unlock()
	return readSettings()
}

func writeSettingsUnlocked(s Settings) error {
	data, err := json.MarshalIndent(s, "", "  ")
	if err != nil {
		return err
	}
	f, err := os.CreateTemp(Path(), ".setting-*.tmp")
	if err != nil {
		return err
	}
	tmpName := f.Name()
	defer os.Remove(tmpName)
	if _, err = f.Write(append(data, '\n')); err != nil {
		f.Close()
		return err
	}
	if err = f.Sync(); err != nil {
		f.Close()
		return err
	}
	if err = f.Close(); err != nil {
		return err
	}
	return os.Rename(tmpName, Path("setting.json"))
}

func UpdateSettings(update func(*Settings)) error {
	settingsMu.Lock()
	defer settingsMu.Unlock()
	s, err := readSettings()
	if err != nil {
		return err
	}
	update(&s)
	return writeSettingsUnlocked(s)
}

// recoverCorruptSettings checks setting.json and, if it cannot be parsed as
// valid JSON, moves it aside as setting.json.corrupt.<timestamp> and writes a
// clean default file so startup is never bricked by a truncated settings file.
func recoverCorruptSettings() error {
	settingsMu.Lock()
	defer settingsMu.Unlock()

	_, err := readSettings()
	if err == nil {
		return nil
	}
	if !errors.Is(err, ErrCorruptSettings) {
		return err
	}

	settingsPath := Path("setting.json")
	stamp := time.Now().Format("20060102-150405")
	backupPath := Path("setting.json.corrupt." + stamp)
	for i := 1; ; i++ {
		if _, statErr := os.Lstat(backupPath); os.IsNotExist(statErr) {
			break
		}
		backupPath = Path(fmt.Sprintf("setting.json.corrupt.%s.%d", stamp, i))
	}

	if renameErr := os.Rename(settingsPath, backupPath); renameErr != nil {
		return fmt.Errorf("backup corrupt setting.json: %w", renameErr)
	}
	fmt.Fprintf(os.Stderr, "storage: backed up corrupt setting.json to %s (%v)\n", backupPath, err)
	return writeSettingsUnlocked(Settings{Theme: "orange"})
}

func isSubPathOrEqual(parent, child string) bool {
	rel, err := filepath.Rel(filepath.Clean(parent), filepath.Clean(child))
	if err != nil {
		return false
	}
	if rel == "." {
		return true
	}
	return rel != ".." && !strings.HasPrefix(rel, ".."+string(filepath.Separator))
}

func pathsOverlap(a, b string) bool {
	ca := filepath.Clean(a)
	cb := filepath.Clean(b)
	if strings.EqualFold(ca, cb) {
		return true
	}
	return isSubPathOrEqual(ca, cb) || isSubPathOrEqual(cb, ca)
}

func removeAllSafe(root string) error {
	if _, err := os.Lstat(root); os.IsNotExist(err) {
		return nil
	} else if err != nil {
		return err
	}
	if err := checkNotReparsePoint(root); err != nil {
		return err
	}
	err := filepath.WalkDir(root, func(path string, entry os.DirEntry, walkErr error) error {
		if walkErr != nil {
			return walkErr
		}
		if entry.Type()&os.ModeSymlink != 0 {
			return fmt.Errorf("refusing to remove symbolic link: %s", path)
		}
		return checkNotReparsePoint(path)
	})
	if err != nil {
		return err
	}
	return os.RemoveAll(root)
}

// CopyMissing preserves originals and never overwrites an existing destination.
func CopyMissing(source, destination string) error {
	if err := checkNotReparsePoint(source); err != nil {
		return err
	}
	if err := checkNotReparsePoint(destination); err != nil {
		return err
	}
	if _, err := os.Lstat(source); os.IsNotExist(err) {
		return nil
	} else if err != nil {
		return err
	}
	return filepath.WalkDir(source, func(path string, entry os.DirEntry, walkErr error) error {
		if walkErr != nil {
			return walkErr
		}
		if entry.Type()&os.ModeSymlink != 0 {
			return fmt.Errorf("migration refuses symbolic link: %s", path)
		}
		if err := checkNotReparsePoint(path); err != nil {
			return err
		}
		rel, err := filepath.Rel(source, path)
		if err != nil {
			return err
		}
		target := filepath.Join(destination, rel)
		if err := checkNotReparsePoint(target); err != nil {
			return err
		}
		if entry.IsDir() {
			return os.MkdirAll(target, 0755)
		}
		input, err := os.Open(path)
		if err != nil {
			return err
		}
		defer input.Close()
		if _, err := os.Lstat(target); err == nil {
			return sameFile(path, target)
		} else if !os.IsNotExist(err) {
			return err
		}
		// Copy beside the target first so an interrupted run never leaves a
		// partial file that later starts as a migration conflict.
		output, err := os.CreateTemp(filepath.Dir(target), ".migration-*")
		if err != nil {
			return err
		}
		temp := output.Name()
		defer os.Remove(temp)
		if _, err = io.Copy(output, input); err != nil {
			output.Close()
			return err
		}
		if err = output.Sync(); err != nil {
			output.Close()
			return err
		}
		if err = output.Close(); err != nil {
			return err
		}
		if err = os.Rename(temp, target); err != nil {
			if _, statErr := os.Lstat(target); statErr == nil {
				return sameFile(path, target)
			}
			return err
		}
		return sameFile(path, target)
	})
}

func sameFile(source, destination string) error {
	hash := func(path string) ([32]byte, error) {
		if err := checkNotReparsePoint(path); err != nil {
			return [32]byte{}, err
		}
		f, err := os.Open(path)
		if err != nil {
			return [32]byte{}, err
		}
		defer f.Close()
		h := sha256.New()
		_, err = io.Copy(h, f)
		var result [32]byte
		copy(result[:], h.Sum(nil))
		return result, err
	}
	a, err := hash(source)
	if err != nil {
		return err
	}
	b, err := hash(destination)
	if err != nil {
		return err
	}
	if a != b {
		return fmt.Errorf("migration conflict, original retained: %s", source)
	}
	return nil
}

// Migrate verifies every copied file before removing this specific legacy target.
func Migrate(source, destination string) error {
	if !filepath.IsAbs(source) || !filepath.IsAbs(destination) || pathsOverlap(source, destination) {
		return fmt.Errorf("invalid migration paths: %s -> %s", source, destination)
	}
	if err := checkNotReparsePoint(source); err != nil {
		return err
	}
	if err := checkNotReparsePoint(destination); err != nil {
		return err
	}
	if _, err := os.Lstat(source); os.IsNotExist(err) {
		return nil
	} else if err != nil {
		return err
	}
	if err := os.MkdirAll(filepath.Dir(destination), 0755); err != nil {
		return err
	}
	if err := CopyMissing(source, destination); err != nil {
		return err
	}
	return removeAllSafe(source)
}

// Remove only the old executable-specific WebView data, not the new local profile.
func removeLegacyWebView(appData, executableName string) error {
	if !filepath.IsAbs(appData) || executableName == "" || filepath.Base(executableName) != executableName || executableName == "." || executableName == ".." {
		return fmt.Errorf("invalid legacy WebView path")
	}
	if err := checkNotReparsePoint(appData); err != nil {
		return err
	}
	oldRoot := filepath.Join(appData, executableName)
	if err := checkNotReparsePoint(oldRoot); err != nil {
		return err
	}
	ebWebView := filepath.Join(oldRoot, "EBWebView")
	if err := removeAllSafe(ebWebView); err != nil {
		return err
	}
	// Remove the parent only if it is empty and still not a reparse point.
	if err := checkNotReparsePoint(oldRoot); err == nil {
		_ = os.Remove(oldRoot)
	}
	return nil
}

func Prepare() error {
	if err := checkNotReparsePoint(Path()); err != nil {
		return err
	}
	for _, part := range []string{"Backup", filepath.Join("Backup", "Database"), filepath.Join("Backup", "ID3"), "WebView", "Log"} {
		dirPath := Path(part)
		if err := checkNotReparsePoint(dirPath); err != nil {
			return err
		}
		if err := os.MkdirAll(dirPath, 0755); err != nil {
			return err
		}
	}

	if err := recoverCorruptSettings(); err != nil {
		return err
	}

	var legacyTermsAccepted bool
	var legacyActivations []string

	local := strings.TrimSpace(os.Getenv("LOCALAPPDATA"))
	legacy := ""
	legacySafe := false
	if local != "" && filepath.IsAbs(local) {
		candidate := filepath.Join(local, "EngineTools")
		if err := checkNotReparsePoint(local); err != nil {
			fmt.Fprintf(os.Stderr, "storage: skipping legacy migration due to LOCALAPPDATA check: %v\n", err)
		} else if err := checkNotReparsePoint(candidate); err != nil {
			fmt.Fprintf(os.Stderr, "storage: skipping legacy migration due to reparse point: %v\n", err)
		} else {
			legacy = candidate
			legacySafe = true
		}
	} else if local != "" {
		fmt.Fprintf(os.Stderr, "storage: skipping legacy migration because LOCALAPPDATA is not absolute: %q\n", local)
	}

	if legacySafe {
		for source, destination := range map[string]string{"Backups": "Database", "ap_backups": "ID3"} {
			if err := Migrate(filepath.Join(legacy, source), Path("Backup", destination)); err != nil {
				fmt.Fprintf(os.Stderr, "storage: legacy migration warning (%s): %v\n", source, err)
			}
		}

		var audit struct {
			Activations []struct {
				Timestamp string `xml:"timestamp,attr"`
			} `xml:"activation"`
		}
		auditPath := filepath.Join(legacy, "experimental_allow.xml")
		if err := checkNotReparsePoint(auditPath); err != nil {
			fmt.Fprintf(os.Stderr, "storage: skipping legacy experimental_allow.xml: %v\n", err)
		} else if data, err := os.ReadFile(auditPath); err == nil {
			if xmlErr := xml.Unmarshal(data, &audit); xmlErr != nil {
				fmt.Fprintf(os.Stderr, "storage: ignoring corrupt legacy experimental_allow.xml: %v\n", xmlErr)
			} else {
				for _, activation := range audit.Activations {
					if activation.Timestamp != "" {
						legacyActivations = append(legacyActivations, activation.Timestamp)
					}
				}
			}
		} else if !os.IsNotExist(err) {
			fmt.Fprintf(os.Stderr, "storage: unable to read legacy experimental_allow.xml: %v\n", err)
		}

		termsPath := filepath.Join(legacy, ".terms_accepted")
		if err := checkNotReparsePoint(termsPath); err == nil {
			if _, err := os.Stat(termsPath); err == nil {
				legacyTermsAccepted = true
			}
		}
	}

	if err := UpdateSettings(func(s *Settings) {
		if legacyTermsAccepted {
			s.TermsAccepted = true
		}
		for _, ts := range legacyActivations {
			found := false
			for _, existing := range s.ExperimentalActivations {
				if existing == ts {
					found = true
					break
				}
			}
			if !found {
				s.ExperimentalActivations = append(s.ExperimentalActivations, ts)
			}
		}
	}); err != nil {
		return err
	}

	if legacySafe {
		for _, name := range []string{".terms_accepted", "experimental_allow.xml"} {
			path := filepath.Join(legacy, name)
			if err := checkNotReparsePoint(path); err != nil {
				fmt.Fprintf(os.Stderr, "storage: skipping legacy cleanup for %s: %v\n", path, err)
				continue
			}
			if _, err := os.Lstat(path); os.IsNotExist(err) {
				continue
			} else if err != nil {
				fmt.Fprintf(os.Stderr, "storage: legacy cleanup stat warning (%s): %v\n", path, err)
				continue
			}
			_ = os.Chmod(path, 0600)
			if err := os.Remove(path); err != nil {
				fmt.Fprintf(os.Stderr, "storage: legacy cleanup remove warning (%s): %v\n", path, err)
			}
		}

		// The retired temporary injection mode has no data worth migrating.
		if err := removeAllSafe(filepath.Join(legacy, "engine-cache")); err != nil {
			fmt.Fprintf(os.Stderr, "storage: legacy engine-cache cleanup warning: %v\n", err)
		}
		if err := checkNotReparsePoint(legacy); err == nil {
			_ = os.Remove(legacy)
		}
	}

	if exe, err := os.Executable(); err == nil {
		appData := strings.TrimSpace(os.Getenv("APPDATA"))
		if appData != "" {
			if err := removeLegacyWebView(appData, filepath.Base(exe)); err != nil {
				fmt.Fprintf(os.Stderr, "storage: legacy WebView cleanup warning: %v\n", err)
			}
		}
	}

	return nil
}
