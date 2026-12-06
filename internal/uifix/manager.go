package uifix

import (
	"crypto/sha256"
	_ "embed"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"sync"
	"time"
)

//go:embed THIRD_PARTY.txt
var Licenses string

type Stats struct {
	Lookups    uint64 `json:"lookups"`
	Hits       uint64 `json:"hits"`
	Misses     uint64 `json:"misses"`
	Refreshes  uint64 `json:"refreshes"`
	Errors     uint64 `json:"errors"`
	AgeMS      uint64 `json:"ageMs"`
	Interfaces uint64 `json:"interfaces"`
}

type State struct {
	Installed     bool   `json:"installed"`
	InstallStatus string `json:"installStatus"`
	InstallError  string `json:"installError"`
	ProxyVersion  string `json:"proxyVersion"`
	Running       bool   `json:"running"`
	PID           uint32 `json:"pid"`
	Active        bool   `json:"active"`
	Busy          bool   `json:"busy"`
	Phase         string `json:"phase"`
	Error         string `json:"error"`
	Stats         Stats  `json:"stats"`
}

type cachedFileHash struct {
	size    int64
	modTime time.Time
	digest  [32]byte
}

type Manager struct {
	mu            sync.Mutex
	diagnostics   map[uint32]diagnosticCursor
	fileHashCache map[string]cachedFileHash
}

func New() *Manager { return &Manager{} }

// cachedFileSHA256 hashes a target file and caches the digest by (path, size, modTime)
// so 2-second status polling detects offline Engine DJ/Qt upgrades without re-reading
// large binaries on every tick. Caller must hold m.mu.
func (m *Manager) cachedFileSHA256(path string) ([32]byte, error) {
	info, err := os.Stat(path)
	if err != nil {
		delete(m.fileHashCache, path)
		return [32]byte{}, err
	}
	if !info.Mode().IsRegular() {
		delete(m.fileHashCache, path)
		return [32]byte{}, fmt.Errorf("not a regular file: %s", filepath.Base(path))
	}
	if m.fileHashCache != nil {
		if entry, ok := m.fileHashCache[path]; ok && entry.size == info.Size() && entry.modTime.Equal(info.ModTime()) {
			return entry.digest, nil
		}
	}
	file, err := os.Open(path)
	if err != nil {
		delete(m.fileHashCache, path)
		return [32]byte{}, err
	}
	openedInfo, err := file.Stat()
	if err != nil {
		file.Close()
		delete(m.fileHashCache, path)
		return [32]byte{}, err
	}
	if !openedInfo.Mode().IsRegular() {
		file.Close()
		delete(m.fileHashCache, path)
		return [32]byte{}, fmt.Errorf("not a regular file: %s", filepath.Base(path))
	}
	hasher := sha256.New()
	_, err = io.Copy(hasher, file)
	file.Close()
	if err != nil {
		delete(m.fileHashCache, path)
		return [32]byte{}, err
	}
	var digest [32]byte
	copy(digest[:], hasher.Sum(nil))
	if m.fileHashCache == nil {
		m.fileHashCache = make(map[string]cachedFileHash, 6)
	} else if len(m.fileHashCache) >= 32 {
		clear(m.fileHashCache)
	}
	m.fileHashCache[path] = cachedFileHash{
		size:    openedInfo.Size(),
		modTime: openedInfo.ModTime(),
		digest:  digest,
	}
	return digest, nil
}

func (m *Manager) targetHashesMatch(directory string, cfg *proxyConfig) bool {
	if cfg == nil {
		return false
	}
	for i, name := range proxyFiles {
		digest, err := m.cachedFileSHA256(filepath.Join(directory, name))
		if err != nil || digest != cfg.Hashes[i] {
			return false
		}
	}
	return true
}

// evaluateInstallation inspects version.dll in a single bounded read and checks
// whether the installed footer hashes still match the target Engine DJ/Qt binaries.
// Caller must hold m.mu.
func (m *Manager) evaluateInstallation(directory string) installInspection {
	insp := inspectInstallation(directory)
	if insp.Installed && insp.Status == "installed" && insp.Config != nil {
		if !m.targetHashesMatch(directory, insp.Config) {
			insp.Status = "outdated"
		}
	}
	return insp
}

func nativeError(code uint64) error {
	switch code {
	case 500:
		return errors.New("Installed cache configuration is invalid; reinstall the cache")
	case 501:
		return errors.New("Engine DJ or Qt has changed; close Engine DJ and reinstall the cache")
	case 15:
		return errors.New("Engine DJ network query call sites do not match the selected compatibility profile")
	case 302:
		return errors.New("Network snapshot expired; cache disabled and original queries restored")
	case 303:
		return errors.New("Cache refresh thread did not stop; restart Engine DJ before enabling the cache again")
	default:
		if code >= 330 && code < 350 {
			return errors.New("Cache hook removal failed; close and restart Engine DJ")
		}
		return fmt.Errorf("Could not enable the native cache (code %d)", code)
	}
}
