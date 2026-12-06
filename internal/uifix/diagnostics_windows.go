//go:build windows

package uifix

import (
	"fmt"
	"sync/atomic"
	"unsafe"

	"golang.org/x/sys/windows"
)

func (m *Manager) DrainFallbacks(pid uint32) ([]FallbackRecord, uint64) {
	m.mu.Lock()
	defer m.mu.Unlock()
	name, err := windows.UTF16PtrFromString(fmt.Sprintf("Local\\EngineToolsCache-%d", pid))
	if err != nil {
		return nil, 0
	}
	raw, _, _ := kernel.NewProc("OpenFileMappingW").Call(windows.FILE_MAP_READ, 0, uintptr(unsafe.Pointer(name)))
	if raw == 0 {
		return nil, 0
	}
	handle := windows.Handle(raw)
	defer windows.CloseHandle(handle)
	view, addr, err := mapViewOfFileBytes(handle, windows.FILE_MAP_READ, diagnosticMappingBytes)
	if err != nil {
		return nil, 0
	} // Older DLLs expose statistics only.
	defer windows.UnmapViewOfFile(addr)
	loadU64 := func(offset int) uint64 {
		return atomic.LoadUint64((*uint64)(unsafe.Pointer(&view[offset])))
	}
	readBytes := func(offset int, dst []byte) {
		copy(dst, view[offset:offset+len(dst)])
	}
	return m.drainFallbackView(pid, loadU64, readBytes)
}
