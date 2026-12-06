package uifix

import (
	"bytes"
	"crypto/sha256"
	_ "embed"
	"encoding/binary"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
)

//go:embed assets/version.bin
var proxyBinary []byte

const proxyMagic = "EngineToolsPrx01"
const proxyFooterSize = 256
const maxProxyFileSize = 16 << 20 // 16 MiB upper bound on version.dll reads.

type proxyConfig struct {
	Hashes      [3][32]byte
	Callers     []uint32
	PayloadHash [32]byte
}

type installInspection struct {
	Installed    bool
	Status       string
	Error        string
	ProxyVersion string
	Config       *proxyConfig
}

var proxyFiles = []string{"Engine DJ.exe", "Qt6Core.dll", "Qt6Network.dll"}

func makeProxy(profile *buildProfile) ([]byte, error) {
	if len(profile.Callers) == 0 || len(profile.Callers) > maxCacheCallers {
		return nil, errors.New("Invalid proxy call-site count")
	}
	footer := make([]byte, proxyFooterSize)
	copy(footer, proxyMagic)
	binary.LittleEndian.PutUint32(footer[16:], 1)
	binary.LittleEndian.PutUint32(footer[20:], uint32(len(profile.Callers)))
	for i, name := range proxyFiles {
		hash, err := hex.DecodeString(profile.Hashes[name])
		if err != nil || len(hash) != 32 {
			return nil, fmt.Errorf("Invalid compatibility hash: %s", name)
		}
		copy(footer[24+i*32:], hash)
	}
	for i, caller := range profile.Callers {
		if caller < 6 {
			return nil, fmt.Errorf("Invalid proxy call-site RVA: 0x%x", caller)
		}
		binary.LittleEndian.PutUint32(footer[120+i*4:], caller)
	}
	digest := sha256.Sum256(proxyBinary)
	copy(footer[184:], digest[:])
	binary.LittleEndian.PutUint64(footer[216:], uint64(len(proxyBinary)))
	checksum := sha256.Sum256(footer[:224])
	copy(footer[224:], checksum[:])
	return append(append([]byte(nil), proxyBinary...), footer...), nil
}

// Ownership is established before either update or removal. Unknown version.dll
// files are never renamed, overwritten or deleted.
func parseProxy(data []byte) (*proxyConfig, error) {
	if len(data) <= proxyFooterSize || len(data) > maxProxyFileSize {
		return nil, errors.New("Not an EngineTools proxy")
	}
	f := data[len(data)-proxyFooterSize:]
	count := binary.LittleEndian.Uint32(f[20:])
	if string(f[:16]) != proxyMagic || binary.LittleEndian.Uint32(f[16:]) != 1 || count == 0 || count > maxCacheCallers ||
		binary.LittleEndian.Uint64(f[216:]) != uint64(len(data)-proxyFooterSize) {
		return nil, errors.New("Unrecognized version.dll; refusing to change it")
	}
	payload, checksum := sha256.Sum256(data[:len(data)-proxyFooterSize]), sha256.Sum256(f[:224])
	if !bytes.Equal(payload[:], f[184:216]) || !bytes.Equal(checksum[:], f[224:]) {
		return nil, errors.New("EngineTools proxy integrity check failed; file left unchanged")
	}
	c := &proxyConfig{PayloadHash: payload}
	for i := range c.Hashes {
		copy(c.Hashes[i][:], f[24+i*32:24+(i+1)*32])
	}
	for i := uint32(0); i < count; i++ {
		c.Callers = append(c.Callers, binary.LittleEndian.Uint32(f[120+i*4:]))
	}
	return c, nil
}

func readLimitedFile(path string, maxSize int64) ([]byte, error) {
	file, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	defer file.Close()
	info, err := file.Stat()
	if err != nil {
		return nil, err
	}
	if !info.Mode().IsRegular() {
		return nil, fmt.Errorf("not a regular file: %s", filepath.Base(path))
	}
	if info.Size() > maxSize {
		return nil, fmt.Errorf("file exceeds maximum allowed size (%d bytes): %s", maxSize, filepath.Base(path))
	}
	data, err := io.ReadAll(io.LimitReader(file, maxSize+1))
	if err != nil {
		return nil, err
	}
	if int64(len(data)) > maxSize {
		return nil, fmt.Errorf("file exceeds maximum allowed size (%d bytes): %s", maxSize, filepath.Base(path))
	}
	return data, nil
}

func inspectInstallation(directory string) installInspection {
	if directory == "" {
		return installInspection{Status: "missing"}
	}
	data, err := readLimitedFile(filepath.Join(directory, "version.dll"), maxProxyFileSize)
	if os.IsNotExist(err) {
		return installInspection{Status: "missing"}
	}
	if err != nil {
		return installInspection{Status: "conflict", Error: err.Error()}
	}
	cfg, err := parseProxy(data)
	if err != nil {
		return installInspection{Status: "conflict", Error: err.Error()}
	}
	version := hex.EncodeToString(cfg.PayloadHash[:6])
	if !bytes.Equal(data[:len(data)-proxyFooterSize], proxyBinary) {
		return installInspection{Installed: true, Status: "outdated", ProxyVersion: version, Config: cfg}
	}
	return installInspection{Installed: true, Status: "installed", ProxyVersion: version, Config: cfg}
}

func parseStandaloneWords(pid uint32, load func(int) uint64, state *State) bool {
	if load(0) != 0x45435431 || (load(1) != cacheProtocol && load(1) != 2) || load(2) != uint64(pid) {
		return false
	}
	phase := load(4)
	state.Active, state.Busy = phase == 2, phase == 1 || phase == 5
	state.Phase = map[uint64]string{1: "starting", 2: "active", 3: "idle", 4: "error", 5: "stopping"}[phase]
	state.Error = ""
	if code := load(5); code != 0 {
		state.Error = nativeError(code).Error()
		if code == 501 {
			state.InstallStatus = "outdated"
		}
	}
	state.Stats = Stats{
		Lookups:    load(7),
		Hits:       load(8),
		Misses:     load(9),
		Refreshes:  load(10),
		Errors:     load(11),
		Interfaces: load(12),
		AgeMS:      load(6),
	}
	return true
}
