package uifix

import (
	"encoding/binary"
	"fmt"
	"time"
	"unicode/utf16"
)

const diagnosticCapacity = 64
const diagnosticEntryBytes = 512
const diagnosticMappingBytes = 256 + 16 + diagnosticCapacity*diagnosticEntryBytes

type diagnosticCursor struct{ session, sequence uint64 }

type FallbackRecord struct {
	ExcludedFromStats bool
	Sequence          uint64
	At                time.Time
	Reason            string
	Interface         string
	Caller            uint32
}

func fallbackReason(reason uint32) string {
	switch reason {
	case 1:
		return "快照超过3秒未更新"
	case 2:
		return "接口名称参数无效"
	case 3:
		return "接口名称或索引未命中快照"
	case 4:
		return "缓存查询发生异常"
	case 5:
		return "空接口名称，已直接返回无效接口，不计入命中率统计"
	default:
		return fmt.Sprintf("未知原因(%d)", reason)
	}
}

func filetimeToTime(stamp uint64) time.Time {
	// Windows FILETIME counts 100ns intervals since 1601-01-01 UTC.
	const unixEpochDiff = 116444736000000000
	nsec := (int64(stamp) - unixEpochDiff) * 100
	return time.Unix(0, nsec)
}

func utf16ToString(units []uint16) string {
	for i, v := range units {
		if v == 0 {
			units = units[:i]
			break
		}
	}
	return string(utf16.Decode(units))
}

func (m *Manager) drainFallbackBytes(pid uint32, buf []byte) ([]FallbackRecord, uint64) {
	if len(buf) < diagnosticMappingBytes {
		return nil, 0
	}
	loadU64 := func(offset int) uint64 {
		return binary.LittleEndian.Uint64(buf[offset : offset+8])
	}
	readBytes := func(offset int, dst []byte) {
		copy(dst, buf[offset:offset+len(dst)])
	}
	return m.drainFallbackView(pid, loadU64, readBytes)
}

func (m *Manager) drainFallbackView(
	pid uint32,
	loadU64 func(offset int) uint64,
	readBytes func(offset int, dst []byte),
) ([]FallbackRecord, uint64) {
	if loadU64(0) != 0x45435431 || loadU64(8) != cacheProtocol || loadU64(16) != uint64(pid) {
		return nil, 0
	}
	count, session := loadU64(256), loadU64(264)
	// Native diagnostics->count is a non-negative monotonic signed 64-bit integer.
	// Reject zero or high-bit-set values to prevent uint64 wraparound.
	if count == 0 || int64(count) < 0 {
		return nil, 0
	}
	if m.diagnostics == nil {
		m.diagnostics = make(map[uint32]diagnosticCursor)
	}
	cursor := m.diagnostics[pid]
	if cursor.session != session || cursor.sequence > count {
		cursor = diagnosticCursor{session: session}
	}
	first := uint64(1)
	if count >= diagnosticCapacity {
		first = count - diagnosticCapacity + 1
	}
	var dropped uint64
	if cursor.sequence+1 < first {
		dropped = first - cursor.sequence - 1
		cursor.sequence = first - 1
	}
	var records []FallbackRecord
	for drained := 0; drained < diagnosticCapacity && cursor.sequence < count; drained++ {
		sequence := cursor.sequence + 1
		offset := 272 + int((sequence-1)%diagnosticCapacity)*diagnosticEntryBytes
		if loadU64(offset) != sequence {
			break
		}
		stamp := loadU64(offset + 8)
		var entryBuf [488]byte
		readBytes(offset+16, entryBuf[:])
		if loadU64(offset) != sequence {
			break
		}
		reason := binary.LittleEndian.Uint32(entryBuf[0:4])
		caller := binary.LittleEndian.Uint32(entryBuf[4:8])
		var text [240]uint16
		for i := range text {
			text[i] = binary.LittleEndian.Uint16(entryBuf[8+i*2 : 10+i*2])
		}
		records = append(records, FallbackRecord{
			ExcludedFromStats: reason == 5,
			Sequence:          sequence,
			At:                filetimeToTime(stamp),
			Reason:            fallbackReason(reason),
			Interface:         utf16ToString(text[:]),
			Caller:            caller,
		})
		cursor.sequence = sequence
	}
	// Only one selected Engine DJ process is monitored at a time.
	clear(m.diagnostics)
	m.diagnostics[pid] = cursor
	return records, dropped
}
