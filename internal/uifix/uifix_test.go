package uifix

import (
	"EngineTools/internal/storage"
	"bytes"
	"crypto/sha256"
	"debug/pe"
	"encoding/binary"
	"encoding/hex"
	"math"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
	"unicode/utf16"
)

func isLowerHexSHA256(s string) bool {
	if len(s) != 64 {
		return false
	}
	for i := 0; i < len(s); i++ {
		c := s[i]
		if !((c >= '0' && c <= '9') || (c >= 'a' && c <= 'f')) {
			return false
		}
	}
	return true
}

func TestSupportedBuildsIntegrity(t *testing.T) {
	if len(supportedBuilds) != 3 {
		t.Fatalf("expected 3 built-in profiles (5.1.0, 5.3.0, 5.4.0), got %d", len(supportedBuilds))
	}

	seenHashes := make(map[string]string, 9)
	for _, profile := range supportedBuilds {
		if profile.Automatic || profile.Cached {
			t.Errorf("built-in profile %q must not be marked Automatic or Cached", profile.Name)
		}
		if len(profile.Hashes) != len(proxyFiles) {
			t.Errorf("profile %q has %d hash keys, want %d", profile.Name, len(profile.Hashes), len(proxyFiles))
		}
		for _, name := range proxyFiles {
			h, ok := profile.Hashes[name]
			if !ok {
				t.Errorf("profile %q missing required key %q", profile.Name, name)
				continue
			}
			if !isLowerHexSHA256(h) {
				t.Errorf("profile %q key %q hash %q is not 64-char lowercase hex", profile.Name, name, h)
			}
			if prev, dup := seenHashes[h]; dup {
				t.Errorf("duplicate hash %s in %q (%s) and %s", h, profile.Name, name, prev)
			}
			seenHashes[h] = profile.Name + "/" + name
		}
		if len(profile.Callers) == 0 || len(profile.Callers) > maxCacheCallers {
			t.Errorf("profile %q has %d callers, want 1..%d", profile.Name, len(profile.Callers), maxCacheCallers)
		}
		for i, caller := range profile.Callers {
			if caller < 6 {
				t.Errorf("profile %q caller[%d]=0x%x < 6", profile.Name, i, caller)
			}
			if i > 0 && caller <= profile.Callers[i-1] {
				t.Errorf("profile %q callers not strictly ascending at %d: 0x%x <= 0x%x", profile.Name, i, caller, profile.Callers[i-1])
			}
		}
	}
	if len(seenHashes) != 9 {
		t.Fatalf("expected 9 unique hashes across built-in profiles, got %d", len(seenHashes))
	}
}

func TestSelectBuild(t *testing.T) {
	for _, want := range supportedBuilds {
		got, err := selectBuild(want.Hashes)
		if err != nil {
			t.Fatalf("selectBuild(%q) unexpected error: %v", want.Name, err)
		}
		if got.Name != want.Name {
			t.Errorf("selectBuild matched %q, want %q", got.Name, want.Name)
		}
	}

	// Single flipped character must fail to match.
	bad := map[string]string{
		"Engine DJ.exe":  supportedBuilds[0].Hashes["Engine DJ.exe"],
		"Qt6Core.dll":    supportedBuilds[0].Hashes["Qt6Core.dll"],
		"Qt6Network.dll": "0" + supportedBuilds[0].Hashes["Qt6Network.dll"][1:],
	}
	if _, err := selectBuild(bad); err == nil {
		t.Error("selectBuild succeeded on mismatched hash")
	}
	if _, err := selectBuild(nil); err == nil {
		t.Error("selectBuild succeeded on nil map")
	}
}

func TestMakeAndParseProxyRoundTrip(t *testing.T) {
	wantPayloadDigest := sha256.Sum256(proxyBinary)

	for i := range supportedBuilds {
		profile := &supportedBuilds[i]
		blob, err := makeProxy(profile)
		if err != nil {
			t.Fatalf("makeProxy(%q): %v", profile.Name, err)
		}
		if len(blob) != len(proxyBinary)+proxyFooterSize {
			t.Fatalf("blob length = %d, want %d", len(blob), len(proxyBinary)+proxyFooterSize)
		}
		cfg, err := parseProxy(blob)
		if err != nil {
			t.Fatalf("parseProxy(%q): %v", profile.Name, err)
		}
		if cfg.PayloadHash != wantPayloadDigest {
			t.Errorf("PayloadHash mismatch for %q", profile.Name)
		}
		if len(cfg.Callers) != len(profile.Callers) {
			t.Fatalf("caller count = %d, want %d", len(cfg.Callers), len(profile.Callers))
		}
		for j, c := range profile.Callers {
			if cfg.Callers[j] != c {
				t.Errorf("caller[%d] = 0x%x, want 0x%x", j, cfg.Callers[j], c)
			}
		}
		for j, name := range proxyFiles {
			if hex.EncodeToString(cfg.Hashes[j][:]) != profile.Hashes[name] {
				t.Errorf("hash[%s] mismatch", name)
			}
		}
	}

	// Tampering tests.
	validBlob, err := makeProxy(&supportedBuilds[0])
	if err != nil {
		t.Fatalf("makeProxy: %v", err)
	}

	tamperedPayload := append([]byte(nil), validBlob...)
	tamperedPayload[0] ^= 0xff
	if _, err := parseProxy(tamperedPayload); err == nil {
		t.Error("parseProxy accepted tampered payload")
	}

	tamperedHash := append([]byte(nil), validBlob...)
	tamperedHash[len(tamperedHash)-proxyFooterSize+30] ^= 0x01
	if _, err := parseProxy(tamperedHash); err == nil {
		t.Error("parseProxy accepted tampered footer hash")
	}

	tamperedMagic := append([]byte(nil), validBlob...)
	tamperedMagic[len(tamperedMagic)-proxyFooterSize] = 'X'
	if _, err := parseProxy(tamperedMagic); err == nil {
		t.Error("parseProxy accepted tampered magic")
	}

	tamperedCount := append([]byte(nil), validBlob...)
	binary.LittleEndian.PutUint32(tamperedCount[len(tamperedCount)-proxyFooterSize+20:], maxCacheCallers+1)
	if _, err := parseProxy(tamperedCount); err == nil {
		t.Error("parseProxy accepted out-of-range caller count")
	}

	if _, err := parseProxy(make([]byte, proxyFooterSize)); err == nil {
		t.Error("parseProxy accepted footer-only buffer")
	}
	if _, err := parseProxy(make([]byte, maxProxyFileSize+1)); err == nil {
		t.Error("parseProxy accepted oversized buffer")
	}

	// Invalid makeProxy inputs.
	badProfile := supportedBuilds[0]
	badProfile.Callers = nil
	if _, err := makeProxy(&badProfile); err == nil {
		t.Error("makeProxy accepted 0 callers")
	}
	badProfile.Callers = make([]uint32, maxCacheCallers+1)
	if _, err := makeProxy(&badProfile); err == nil {
		t.Error("makeProxy accepted > maxCacheCallers")
	}
	badProfile.Callers = []uint32{5}
	if _, err := makeProxy(&badProfile); err == nil {
		t.Error("makeProxy accepted caller < 6")
	}
}

func makeDiagnosticBuffer(pid uint32, session uint64, count uint64) []byte {
	buf := make([]byte, diagnosticMappingBytes)
	binary.LittleEndian.PutUint64(buf[0:], 0x45435431)
	binary.LittleEndian.PutUint64(buf[8:], cacheProtocol)
	binary.LittleEndian.PutUint64(buf[16:], uint64(pid))
	binary.LittleEndian.PutUint64(buf[256:], count)
	binary.LittleEndian.PutUint64(buf[264:], session)
	return buf
}

func writeDiagnosticEntry(buf []byte, sequence uint64, filetime uint64, reason, caller uint32, iface string) {
	offset := 272 + int((sequence-1)%diagnosticCapacity)*diagnosticEntryBytes
	binary.LittleEndian.PutUint64(buf[offset:], sequence)
	binary.LittleEndian.PutUint64(buf[offset+8:], filetime)
	binary.LittleEndian.PutUint32(buf[offset+16:], reason)
	binary.LittleEndian.PutUint32(buf[offset+20:], caller)
	for i := 0; i < 240; i++ {
		binary.LittleEndian.PutUint16(buf[offset+24+i*2:], 0)
	}
	units := utf16.Encode([]rune(iface))
	if len(units) > 239 {
		units = units[:239]
	}
	for i, u := range units {
		binary.LittleEndian.PutUint16(buf[offset+24+i*2:], u)
	}
}

func unixToFiletime(t time.Time) uint64 {
	const unixEpochDiff = 116444736000000000
	return uint64(t.UnixNano()/100 + unixEpochDiff)
}

func TestDrainFallbackBytesNormalAndRingWraparound(t *testing.T) {
	m := New()
	const pid = uint32(4242)
	const session = uint64(9999)
	ts := time.Date(2026, 12, 6, 12, 0, 0, 0, time.UTC)
	ft := unixToFiletime(ts)

	buf := makeDiagnosticBuffer(pid, session, 3)
	writeDiagnosticEntry(buf, 1, ft, 3, 0xd1c766, "ethernet_0")
	writeDiagnosticEntry(buf, 2, ft, 5, 0xd1d403, "<empty>")
	writeDiagnosticEntry(buf, 3, ft, 1, 0xd71ff3, "以太网_1")

	records, dropped := m.drainFallbackBytes(pid, buf)
	if dropped != 0 {
		t.Fatalf("dropped = %d, want 0", dropped)
	}
	if len(records) != 3 {
		t.Fatalf("len(records) = %d, want 3", len(records))
	}
	if records[0].Sequence != 1 || records[0].Interface != "ethernet_0" || records[0].Caller != 0xd1c766 || records[0].ExcludedFromStats {
		t.Errorf("unexpected record[0]: %+v", records[0])
	}
	if !records[0].At.UTC().Equal(ts) {
		t.Errorf("record[0].At = %v, want %v", records[0].At.UTC(), ts)
	}
	if records[1].Sequence != 2 || !records[1].ExcludedFromStats || records[1].Interface != "<empty>" {
		t.Errorf("unexpected record[1]: %+v", records[1])
	}
	if records[2].Sequence != 3 || records[2].Interface != "以太网_1" {
		t.Errorf("unexpected record[2]: %+v", records[2])
	}

	// Polling again with no new events returns nothing.
	if r, d := m.drainFallbackBytes(pid, buf); len(r) != 0 || d != 0 {
		t.Fatalf("expected empty second poll, got len=%d dropped=%d", len(r), d)
	}

	// Simulate ring wraparound: 100 total events, retaining only 37..100.
	binary.LittleEndian.PutUint64(buf[256:], 100)
	for seq := uint64(37); seq <= 100; seq++ {
		writeDiagnosticEntry(buf, seq, ft, 3, 0xe440b5, "eth0")
	}
	records, dropped = m.drainFallbackBytes(pid, buf)
	if dropped != 33 { // 37 - 3 - 1 = 33 overwritten entries (4..36)
		t.Fatalf("dropped = %d, want 33", dropped)
	}
	if len(records) != diagnosticCapacity {
		t.Fatalf("len(records) = %d, want %d", len(records), diagnosticCapacity)
	}
	if records[0].Sequence != 37 || records[len(records)-1].Sequence != 100 {
		t.Errorf("sequence span = %d..%d, want 37..100", records[0].Sequence, records[len(records)-1].Sequence)
	}

	// Session change resets cursor cleanly.
	buf2 := makeDiagnosticBuffer(pid, session+1, 1)
	writeDiagnosticEntry(buf2, 1, ft, 2, 0x108d8f4, "<invalid>")
	records, dropped = m.drainFallbackBytes(pid, buf2)
	if dropped != 0 || len(records) != 1 || records[0].Sequence != 1 {
		t.Fatalf("session reset failed: len=%d dropped=%d", len(records), dropped)
	}

	// Wrong PID or header returns nothing.
	if r, d := m.drainFallbackBytes(pid+1, buf2); r != nil || d != 0 {
		t.Fatalf("expected nil for wrong PID, got len=%d dropped=%d", len(r), d)
	}
	if r, d := m.drainFallbackBytes(pid, buf2[:128]); r != nil || d != 0 {
		t.Fatalf("expected nil for truncated buffer, got len=%d dropped=%d", len(r), d)
	}
}

func TestDrainFallbackBytesMED3WraparoundGuards(t *testing.T) {
	m := New()
	const pid = uint32(7777)
	const session = uint64(1234)
	ft := unixToFiletime(time.Date(2026, 12, 6, 12, 0, 0, 0, time.UTC))

	// count == 0 must return early.
	bufZero := makeDiagnosticBuffer(pid, session, 0)
	if r, d := m.drainFallbackBytes(pid, bufZero); len(r) != 0 || d != 0 {
		t.Fatalf("count=0: got len=%d dropped=%d, want 0, 0", len(r), d)
	}

	// MED-3 exploit: count == math.MaxUint64 - 1 followed by math.MaxUint64
	// with zeroed slot 63 must NEVER spin, wrap, or inflate dropped.
	bufMaxMinus1 := makeDiagnosticBuffer(pid, session, math.MaxUint64-1)
	if r, d := m.drainFallbackBytes(pid, bufMaxMinus1); len(r) != 0 || d != 0 {
		t.Fatalf("count=MaxUint64-1: got len=%d dropped=%d, want 0, 0", len(r), d)
	}
	bufMax := makeDiagnosticBuffer(pid, session, math.MaxUint64)
	if r, d := m.drainFallbackBytes(pid, bufMax); len(r) != 0 || d != 0 {
		t.Fatalf("count=MaxUint64: got len=%d dropped=%d, want 0, 0", len(r), d)
	}

	// Negative signed int64 (high bit set) must be rejected.
	bufNeg := makeDiagnosticBuffer(pid, session, uint64(1)<<63)
	if r, d := m.drainFallbackBytes(pid, bufNeg); len(r) != 0 || d != 0 {
		t.Fatalf("count=1<<63: got len=%d dropped=%d, want 0, 0", len(r), d)
	}

	// Largest valid non-negative int64 (math.MaxInt64) must drain cleanly
	// without wrapping on either the first or second poll.
	const maxSigned = uint64(math.MaxInt64)
	bufMaxSigned := makeDiagnosticBuffer(pid, session, maxSigned)
	first := maxSigned - diagnosticCapacity + 1
	for seq := first; seq <= maxSigned; seq++ {
		writeDiagnosticEntry(bufMaxSigned, seq, ft, 3, 0xd1c766, "eth0")
	}
	records, dropped := m.drainFallbackBytes(pid, bufMaxSigned)
	if len(records) != diagnosticCapacity {
		t.Fatalf("count=MaxInt64 len(records) = %d, want %d", len(records), diagnosticCapacity)
	}
	if dropped != first-1 {
		t.Fatalf("count=MaxInt64 dropped = %d, want %d", dropped, first-1)
	}
	if records[0].Sequence != first || records[len(records)-1].Sequence != maxSigned {
		t.Fatalf("unexpected sequence range %d..%d", records[0].Sequence, records[len(records)-1].Sequence)
	}
	// Second poll at MaxInt64 must return 0 records and 0 dropped.
	records, dropped = m.drainFallbackBytes(pid, bufMaxSigned)
	if len(records) != 0 || dropped != 0 {
		t.Fatalf("second poll at MaxInt64: got len=%d dropped=%d, want 0, 0", len(records), dropped)
	}
}

// buildMinimalPE64 constructs a valid x64 PE image with .text, .rdata (import
// table + IAT for Qt6Network.dll!interfaceFromName), and .pdata sections.
func buildMinimalPE64(t *testing.T, callOffsets []uint32, includePdata bool) []byte {
	t.Helper()
	const (
		fileAlign   = 0x200
		sectAlign   = 0x1000
		textRVA     = 0x1000
		textFileOff = 0x400
		textSize    = 0x200
		rdataRVA    = 0x2000
		rdataOff    = 0x600
		rdataSize   = 0x400
		pdataRVA    = 0x3000
		pdataOff    = 0xA00
		pdataSize   = 0x200
		imageSize   = 0x4000
		totalFile   = 0xC00
	)
	img := make([]byte, totalFile)

	// DOS header
	img[0], img[1] = 'M', 'Z'
	const peOff = 0x80
	binary.LittleEndian.PutUint32(img[0x3c:], peOff)

	// PE signature
	copy(img[peOff:], []byte{'P', 'E', 0, 0})

	// COFF FileHeader (20 bytes at peOff+4)
	coff := peOff + 4
	binary.LittleEndian.PutUint16(img[coff+0:], pe.IMAGE_FILE_MACHINE_AMD64)
	binary.LittleEndian.PutUint16(img[coff+2:], 3)    // NumberOfSections
	binary.LittleEndian.PutUint16(img[coff+16:], 240) // SizeOfOptionalHeader (PE32+)
	binary.LittleEndian.PutUint16(img[coff+18:], 0x0022)

	// OptionalHeader64 (240 bytes at coff+20 = 0x98)
	opt := coff + 20
	binary.LittleEndian.PutUint16(img[opt+0:], 0x20b) // PE32+ magic
	binary.LittleEndian.PutUint32(img[opt+32:], sectAlign)
	binary.LittleEndian.PutUint32(img[opt+36:], fileAlign)
	binary.LittleEndian.PutUint32(img[opt+56:], imageSize)
	binary.LittleEndian.PutUint32(img[opt+60:], 0x400) // SizeOfHeaders
	binary.LittleEndian.PutUint32(img[opt+108:], 16)   // NumberOfRvaAndSizes

	// DataDirectory[1] = Import Directory at rdataRVA+0 (size 40: 1 descriptor + 1 null)
	dd := opt + 112
	binary.LittleEndian.PutUint32(img[dd+1*8+0:], rdataRVA)
	binary.LittleEndian.PutUint32(img[dd+1*8+4:], 40)

	// DataDirectory[3] = Exception Directory (.pdata) at pdataRVA (12 bytes = 1 function)
	binary.LittleEndian.PutUint32(img[dd+3*8+0:], pdataRVA)
	binary.LittleEndian.PutUint32(img[dd+3*8+4:], 12)

	// Section headers (3 * 40 bytes starting at opt+240)
	writeSection := func(idx int, name string, virtSize, virtAddr, rawSize, rawOff, chars uint32) {
		s := opt + 240 + idx*40
		copy(img[s:s+8], name)
		binary.LittleEndian.PutUint32(img[s+8:], virtSize)
		binary.LittleEndian.PutUint32(img[s+12:], virtAddr)
		binary.LittleEndian.PutUint32(img[s+16:], rawSize)
		binary.LittleEndian.PutUint32(img[s+20:], rawOff)
		binary.LittleEndian.PutUint32(img[s+36:], chars)
	}
	writeSection(0, ".text", textSize, textRVA, textSize, textFileOff, pe.IMAGE_SCN_MEM_EXECUTE|pe.IMAGE_SCN_MEM_READ)
	writeSection(1, ".rdata", rdataSize, rdataRVA, rdataSize, rdataOff, pe.IMAGE_SCN_MEM_READ)
	writeSection(2, ".pdata", pdataSize, pdataRVA, pdataSize, pdataOff, pe.IMAGE_SCN_MEM_READ)

	// Layout inside .rdata:
	// +0x00: Import Descriptor (20B) + zero terminator (20B)
	// +0x40: OriginalFirstThunk (ILT): [hintNameRVA, 0] (16B)
	// +0x60: FirstThunk (IAT):         [hintNameRVA, 0] (16B) -> slotRVA = rdataRVA + 0x60
	// +0x80: DLL name "Qt6Network.dll\0"
	// +0xA0: Hint/Name: uint16(0) + interfaceLookupSymbol + "\0"
	const (
		iltRel      = 0x40
		iatRel      = 0x60
		dllNameRel  = 0x80
		hintNameRel = 0xA0
		slotRVA     = rdataRVA + iatRel
	)
	binary.LittleEndian.PutUint32(img[rdataOff+0:], rdataRVA+iltRel)
	binary.LittleEndian.PutUint32(img[rdataOff+12:], rdataRVA+dllNameRel)
	binary.LittleEndian.PutUint32(img[rdataOff+16:], rdataRVA+iatRel)
	binary.LittleEndian.PutUint64(img[rdataOff+iltRel:], rdataRVA+hintNameRel)
	binary.LittleEndian.PutUint64(img[rdataOff+iatRel:], rdataRVA+hintNameRel)
	copy(img[rdataOff+dllNameRel:], "Qt6Network.dll\x00")
	copy(img[rdataOff+hintNameRel+2:], interfaceLookupSymbol+"\x00")

	// Emit FF 15 <disp32> indirect calls in .text targeting slotRVA.
	for _, off := range callOffsets {
		callRVA := uint32(textRVA) + off
		disp := int32(int64(slotRVA) - int64(callRVA+6))
		img[textFileOff+off] = 0xff
		img[textFileOff+off+1] = 0x15
		binary.LittleEndian.PutUint32(img[textFileOff+off+2:], uint32(disp))
	}

	// Emit .pdata RUNTIME_FUNCTION entry covering [textRVA, textRVA+0x100).
	if includePdata {
		binary.LittleEndian.PutUint32(img[pdataOff+0:], textRVA)
		binary.LittleEndian.PutUint32(img[pdataOff+4:], textRVA+0x100)
	} else {
		// Valid range that does not cover calls at >= 0x40.
		binary.LittleEndian.PutUint32(img[pdataOff+0:], textRVA)
		binary.LittleEndian.PutUint32(img[pdataOff+4:], textRVA+0x10)
	}

	return img
}

func openTestImage(t *testing.T, data []byte) *imageReader {
	t.Helper()
	file, err := pe.NewFile(bytes.NewReader(data))
	if err != nil {
		t.Fatalf("pe.NewFile: %v", err)
	}
	header, ok := file.OptionalHeader.(*pe.OptionalHeader64)
	if !ok {
		t.Fatalf("expected OptionalHeader64")
	}
	return &imageReader{file: file, data: data, header: header}
}

func TestScanImageReaderRVABoundsAndOverflow(t *testing.T) {
	// Well-formed PE64 with 2 call sites inside .pdata function.
	imgBytes := buildMinimalPE64(t, []uint32{0x10, 0x30}, true)
	reader := openTestImage(t, imgBytes)

	slot, err := reader.lookupSlot()
	if err != nil {
		t.Fatalf("lookupSlot: %v", err)
	}
	if slot != 0x2060 {
		t.Fatalf("slot = 0x%x, want 0x2060", slot)
	}
	callers, err := reader.scanCallers(slot)
	if err != nil {
		t.Fatalf("scanCallers: %v", err)
	}
	wantCallers := []uint32{0x1016, 0x1036}
	if len(callers) != len(wantCallers) || callers[0] != wantCallers[0] || callers[1] != wantCallers[1] {
		t.Fatalf("callers = %x, want %x", callers, wantCallers)
	}

	// LOW-2: RVA uint32 and uint64 overflow guards in read().
	if _, err := reader.read(0xffffffff, 2); err == nil {
		t.Error("read(0xffffffff, 2) should fail on 32-bit RVA overflow")
	}
	if _, err := reader.read(0x1000, math.MaxUint64); err == nil {
		t.Error("read(0x1000, MaxUint64) should fail on size overflow")
	}
	if _, err := reader.read(0x100000000, 1); err == nil {
		t.Error("read(0x100000000, 1) should fail on >32-bit RVA")
	}

	// LOW-2: Crafted import directory with VirtualAddress near uint32 max must fail cleanly
	// rather than wrapping around to a low section RVA.
	wrappedDirImg := append([]byte(nil), imgBytes...)
	wrappedReader := openTestImage(t, wrappedDirImg)
	wrappedReader.header.DataDirectory[1].VirtualAddress = 0xfffffff0
	wrappedReader.header.DataDirectory[1].Size = 40
	if _, err := wrappedReader.lookupSlot(); err == nil {
		t.Error("lookupSlot should reject wrapping import directory VirtualAddress")
	}

	// LOW-2: Crafted IAT near uint32 max must fail cleanly rather than wrapping slot RVA.
	wrappedIATImg := append([]byte(nil), imgBytes...)
	// Put a second thunk (index=1) targeting Qt6Network.dll while IAT = 0xfffffff8 so iat+1*8 wraps!
	// Move symbol thunk to index=1 (index=0 is an ordinal import with high bit set).
	binary.LittleEndian.PutUint64(wrappedIATImg[0x600+0x40:], (uint64(1)<<63)|1)
	binary.LittleEndian.PutUint64(wrappedIATImg[0x600+0x48:], 0x2000+0xA0)
	binary.LittleEndian.PutUint64(wrappedIATImg[0x600+0x50:], 0)
	binary.LittleEndian.PutUint32(wrappedIATImg[0x600+16:], 0xfffffff8) // iat
	wrappedIATReader := openTestImage(t, wrappedIATImg)
	if _, err := wrappedIATReader.lookupSlot(); err == nil {
		t.Error("lookupSlot should reject wrapping IAT RVA (0xfffffff8 + 8)")
	}

	// Call site outside .pdata function range must be rejected.
	outsideImg := buildMinimalPE64(t, []uint32{0x40}, false)
	outsideReader := openTestImage(t, outsideImg)
	slot, err = outsideReader.lookupSlot()
	if err != nil {
		t.Fatalf("outside lookupSlot: %v", err)
	}
	if _, err := outsideReader.scanCallers(slot); err == nil {
		t.Error("scanCallers should reject call site outside .pdata function range")
	}

	// More than maxCacheCallers (16) call sites must be rejected.
	tooMany := make([]uint32, maxCacheCallers+1)
	for i := range tooMany {
		tooMany[i] = uint32(i * 8)
	}
	tooManyImg := buildMinimalPE64(t, tooMany, true)
	tooManyReader := openTestImage(t, tooManyImg)
	slot, err = tooManyReader.lookupSlot()
	if err != nil {
		t.Fatalf("tooMany lookupSlot: %v", err)
	}
	if _, err := tooManyReader.scanCallers(slot); err == nil {
		t.Error("scanCallers should reject > maxCacheCallers call sites")
	}
}

func TestCachedCompatibilityValidationAndInvalidation(t *testing.T) {
	hashes := map[string]string{
		"Engine DJ.exe":  strings.Repeat("a", 64),
		"Qt6Core.dll":    strings.Repeat("b", 64),
		"Qt6Network.dll": strings.Repeat("c", 64),
	}
	key := compatibilityKey(hashes)
	validRecord := storage.CompatibilityResult{
		Hashes:    hashes,
		Callers:   []uint32{0x1000, 0x2000},
		Validator: compatibilityValidator(),
		CheckedAt: time.Now().Format(time.RFC3339),
	}

	// Valid cached compatibility entry loads cleanly.
	profile := cachedCompatibility(hashes, map[string]storage.CompatibilityResult{key: validRecord})
	if profile == nil || !profile.Automatic || !profile.Cached {
		t.Fatalf("expected valid cached profile, got %+v", profile)
	}
	if len(profile.Callers) != 2 || profile.Callers[0] != 0x1000 || profile.Callers[1] != 0x2000 {
		t.Errorf("unexpected callers: %x", profile.Callers)
	}

	// Stale validator revision invalidates the cached entry.
	stale := validRecord
	stale.Validator = "1:" + strings.Repeat("0", 64)
	if cachedCompatibility(hashes, map[string]storage.CompatibilityResult{key: stale}) != nil {
		t.Error("stale validator should be rejected")
	}

	// Mismatched hash inside record invalidates cache.
	badHash := validRecord
	badHash.Hashes = map[string]string{
		"Engine DJ.exe":  strings.Repeat("a", 64),
		"Qt6Core.dll":    strings.Repeat("f", 64),
		"Qt6Network.dll": strings.Repeat("c", 64),
	}
	if cachedCompatibility(hashes, map[string]storage.CompatibilityResult{key: badHash}) != nil {
		t.Error("mismatched record hash should be rejected")
	}

	// Caller bounds and ordering checks.
	for _, badCallers := range [][]uint32{
		nil,
		{5},
		{0x2000, 0x2000},
		{0x2000, 0x1000},
		make([]uint32, maxCacheCallers+1),
	} {
		rec := validRecord
		rec.Callers = badCallers
		if cachedCompatibility(hashes, map[string]storage.CompatibilityResult{key: rec}) != nil {
			t.Errorf("invalid callers %x should be rejected", badCallers)
		}
	}
}

func TestOfflineUpgradeDetectionAndHashCache(t *testing.T) {
	dir := t.TempDir()
	contents := map[string][]byte{
		"Engine DJ.exe":  []byte("fake-engine-dj-v1"),
		"Qt6Core.dll":    []byte("fake-qt6-core-v1"),
		"Qt6Network.dll": []byte("fake-qt6-network-v1"),
	}
	hashes := make(map[string]string, 3)
	for name, data := range contents {
		if err := os.WriteFile(filepath.Join(dir, name), data, 0644); err != nil {
			t.Fatalf("write %s: %v", name, err)
		}
		sum := sha256.Sum256(data)
		hashes[name] = hex.EncodeToString(sum[:])
	}

	m := New()

	// Missing version.dll -> "missing".
	insp := m.evaluateInstallation(dir)
	if insp.Installed || insp.Status != "missing" {
		t.Fatalf("missing status = %+v, want installed=false status=missing", insp)
	}

	// Install valid proxy matching the 3 target files -> "installed".
	profile := &buildProfile{
		Name:    "Test Build",
		Hashes:  hashes,
		Callers: []uint32{0x1000, 0x2000},
	}
	proxyData, err := makeProxy(profile)
	if err != nil {
		t.Fatalf("makeProxy: %v", err)
	}
	versionPath := filepath.Join(dir, "version.dll")
	if err := os.WriteFile(versionPath, proxyData, 0644); err != nil {
		t.Fatalf("write version.dll: %v", err)
	}

	wantDigest := sha256.Sum256(proxyBinary)
	wantVersion := hex.EncodeToString(wantDigest[:6])

	insp = m.evaluateInstallation(dir)
	if !insp.Installed || insp.Status != "installed" || insp.ProxyVersion != wantVersion {
		t.Fatalf("installed status = %+v, want installed=true status=installed version=%s", insp, wantVersion)
	}
	if len(m.fileHashCache) != 3 {
		t.Fatalf("expected 3 cached target file hashes, got %d", len(m.fileHashCache))
	}

	// Second call hits cache without invalidation.
	insp2 := m.evaluateInstallation(dir)
	if !insp2.Installed || insp2.Status != "installed" {
		t.Fatalf("cached status = %+v, want installed", insp2)
	}

	// Simulate offline Engine DJ upgrade by updating Qt6Network.dll.
	netPath := filepath.Join(dir, "Qt6Network.dll")
	if err := os.WriteFile(netPath, []byte("fake-qt6-network-v2-upgraded"), 0644); err != nil {
		t.Fatalf("upgrade Qt6Network.dll: %v", err)
	}
	inspUpgraded := m.evaluateInstallation(dir)
	if !inspUpgraded.Installed || inspUpgraded.Status != "outdated" {
		t.Fatalf("offline upgrade status = %+v, want installed=true status=outdated", inspUpgraded)
	}

	// Third-party version.dll -> "conflict".
	if err := os.WriteFile(versionPath, []byte("third-party-dll"), 0644); err != nil {
		t.Fatalf("write third-party dll: %v", err)
	}
	inspConflict := m.evaluateInstallation(dir)
	if inspConflict.Installed || inspConflict.Status != "conflict" || inspConflict.Error == "" {
		t.Fatalf("conflict status = %+v, want installed=false status=conflict", inspConflict)
	}

	// Oversized version.dll (> maxProxyFileSize) -> "conflict" rejected by read cap.
	f, err := os.Create(versionPath)
	if err != nil {
		t.Fatalf("create oversized dll: %v", err)
	}
	if err := f.Truncate(maxProxyFileSize + 1); err != nil {
		f.Close()
		t.Fatalf("truncate oversized dll: %v", err)
	}
	f.Close()
	inspOversized := m.evaluateInstallation(dir)
	if inspOversized.Installed || inspOversized.Status != "conflict" || !strings.Contains(inspOversized.Error, "maximum allowed size") {
		t.Fatalf("oversized status = %+v, want conflict with size limit error", inspOversized)
	}
}

func TestParseProbeArgsAndStandaloneWords(t *testing.T) {
	h1 := strings.Repeat("aB", 32)
	h2 := strings.Repeat("09", 32)

	dir, dll, cHash, nHash, err := parseProbeArgs([]string{probeArgument, `C:\Engine DJ`, `C:\Temp\probe.dll`, h1, h2})
	if err != nil {
		t.Fatalf("parseProbeArgs 5-arg: %v", err)
	}
	if dir != `C:\Engine DJ` || dll != `C:\Temp\probe.dll` || cHash != strings.ToLower(h1) || nHash != strings.ToLower(h2) {
		t.Errorf("unexpected parsed values: %q %q %q %q", dir, dll, cHash, nHash)
	}

	// Legacy 3-arg compatibility.
	dir, dll, cHash, nHash, err = parseProbeArgs([]string{probeArgument, `C:\Engine DJ`, `C:\Temp\probe.dll`})
	if err != nil || dir != `C:\Engine DJ` || dll != `C:\Temp\probe.dll` || cHash != "" || nHash != "" {
		t.Fatalf("parseProbeArgs 3-arg failed: err=%v", err)
	}

	// Invalid hash or arg counts rejected.
	if _, _, _, _, err := parseProbeArgs([]string{probeArgument, `C:\Engine DJ`, `C:\Temp\probe.dll`, "short", h2}); err == nil {
		t.Error("parseProbeArgs should reject short hash")
	}
	if _, _, _, _, err := parseProbeArgs([]string{probeArgument, `C:\Engine DJ`, `C:\Temp\probe.dll`, strings.Repeat("z", 64), h2}); err == nil {
		t.Error("parseProbeArgs should reject non-hex hash")
	}
	if _, _, _, _, err := parseProbeArgs([]string{probeArgument}); err == nil {
		t.Error("parseProbeArgs should reject missing args")
	}

	// parseStandaloneWords protocol 3 active + error 501 outdated transition.
	words := [cacheSharedWords]uint64{
		0:  0x45435431,
		1:  cacheProtocol,
		2:  1234,
		4:  2, // active
		5:  0,
		6:  42, // ageMs
		7:  100,
		8:  95,
		9:  5,
		10: 10,
		11: 0,
		12: 4,
	}
	var st State
	if !parseStandaloneWords(1234, func(i int) uint64 { return words[i] }, &st) {
		t.Fatal("parseStandaloneWords returned false for valid telemetry")
	}
	if !st.Active || st.Busy || st.Phase != "active" || st.Stats.Hits != 95 || st.Stats.AgeMS != 42 {
		t.Errorf("unexpected parsed state: %+v", st)
	}

	words[4] = 4   // error
	words[5] = 501 // Engine DJ/Qt changed
	if !parseStandaloneWords(1234, func(i int) uint64 { return words[i] }, &st) {
		t.Fatal("parseStandaloneWords returned false for error 501")
	}
	if st.Active || st.Phase != "error" || st.InstallStatus != "outdated" || st.Error == "" {
		t.Errorf("unexpected error 501 state: %+v", st)
	}

	if parseStandaloneWords(9999, func(i int) uint64 { return words[i] }, &st) {
		t.Error("parseStandaloneWords should reject mismatched PID")
	}
}

func TestIsLocalWindowsPath(t *testing.T) {
	valid := []string{
		`C:\Program Files\Engine DJ`,
		`c:\temp\probe.dll`,
		`D:/Engine DJ`,
	}
	for _, p := range valid {
		if !isLocalWindowsPath(p) {
			t.Errorf("isLocalWindowsPath(%q) = false, want true", p)
		}
	}

	invalid := []string{
		"",
		`C:`,
		`C:relative\path`,
		`relative\path`,
		`\Windows\Temp`,
		`/usr/local`,
		`\\server\share\Engine DJ`,
		`//server/share/Engine DJ`,
		`\/server/share`,
		`/\server\share`,
		`\\?\C:\Engine DJ`,
		`\\.\C:\Engine DJ`,
		`1:\bad-drive`,
	}
	for _, p := range invalid {
		if isLocalWindowsPath(p) {
			t.Errorf("isLocalWindowsPath(%q) = true, want false", p)
		}
	}
}
