package uifix

import (
	"fmt"
	"strings"
	"sync"
)

const probeArgument = "--uifix-abi-probe"

var probeResults = struct {
	sync.Mutex
	passed map[string]bool
}{passed: make(map[string]bool)}

func isValidSHA256Hex(s string) bool {
	if len(s) != 64 {
		return false
	}
	for i := 0; i < len(s); i++ {
		c := s[i]
		if !((c >= '0' && c <= '9') || (c >= 'a' && c <= 'f') || (c >= 'A' && c <= 'F')) {
			return false
		}
	}
	return true
}

// isLocalWindowsPath reports whether path is an absolute local drive path
// (such as C:\Engine DJ) and rejects UNC or Win32 device prefixes (\\, //, \/, /\).
func isLocalWindowsPath(path string) bool {
	if len(path) < 3 {
		return false
	}
	if path[0] == '\\' || path[0] == '/' {
		return false
	}
	drive := path[0]
	if !((drive >= 'A' && drive <= 'Z') || (drive >= 'a' && drive <= 'z')) {
		return false
	}
	return path[1] == ':' && (path[2] == '\\' || path[2] == '/')
}

// parseProbeArgs validates CLI arguments passed to --uifix-abi-probe.
// Supports both the verified 5-argument form (dir, dll, coreSha256, networkSha256)
// and the legacy 3-argument form (dir, dll) for backwards compatibility.
func parseProbeArgs(args []string) (directory, dll, coreHash, networkHash string, err error) {
	if len(args) == 3 {
		return args[1], args[2], "", "", nil
	}
	if len(args) == 5 {
		core := strings.ToLower(args[3])
		network := strings.ToLower(args[4])
		if !isValidSHA256Hex(core) || !isValidSHA256Hex(network) {
			return "", "", "", "", fmt.Errorf("invalid expected Qt DLL SHA-256 hash arguments")
		}
		return args[1], args[2], core, network, nil
	}
	return "", "", "", "", fmt.Errorf("invalid Qt probe arguments")
}
