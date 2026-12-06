package uifix

import (
	"bytes"
	"crypto/sha256"
	"debug/pe"
	"encoding/binary"
	"encoding/hex"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"
)

const interfaceLookupSymbol = "?interfaceFromName@QNetworkInterface@@SA?AV1@AEBVQString@@@Z"

var requiredQtExports = map[string][]string{
	"Qt6Core.dll": {"??1QString@@QEAA@XZ", "?deallocate@QArrayData@@SAXPEAU1@_J1@Z", "qVersion"},
	"Qt6Network.dll": {
		interfaceLookupSymbol,
		"??0QNetworkInterface@@QEAA@XZ", "??0QNetworkInterface@@QEAA@AEBV0@@Z", "??1QNetworkInterface@@QEAA@XZ",
		"?name@QNetworkInterface@@QEBA?AVQString@@XZ", "?index@QNetworkInterface@@QEBAHXZ",
		"?allInterfaces@QNetworkInterface@@SA?AV?$QList@VQNetworkInterface@@@@XZ",
	},
}

type imageReader struct {
	file   *pe.File
	data   []byte
	header *pe.OptionalHeader64
}

func readImage(path, expectedHash string) (*imageReader, error) {
	info, err := os.Stat(path)
	if err != nil {
		return nil, err
	}
	if !info.Mode().IsRegular() || info.Size() < 64 || info.Size() > 256<<20 {
		return nil, fmt.Errorf("unsupported PE file size: %s", path)
	}
	data, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}
	digest := sha256.Sum256(data)
	if expectedHash != "" && hex.EncodeToString(digest[:]) != expectedHash {
		return nil, fmt.Errorf("file changed during compatibility scan: %s", path)
	}
	file, err := pe.NewFile(bytes.NewReader(data))
	if err != nil {
		return nil, fmt.Errorf("invalid PE image %s: %w", path, err)
	}
	header, ok := file.OptionalHeader.(*pe.OptionalHeader64)
	if file.Machine != pe.IMAGE_FILE_MACHINE_AMD64 || !ok {
		return nil, fmt.Errorf("automatic cache detection requires Windows x64: %s", path)
	}
	return &imageReader{file: file, data: data, header: header}, nil
}
func (r *imageReader) read(rva uint64, size uint64) ([]byte, error) {
	if rva > 0xffffffff || size > uint64(len(r.data)) || rva+size > 0x100000000 {
		return nil, fmt.Errorf("PE RVA 0x%x+%d is out of range", rva, size)
	}
	for _, section := range r.file.Sections {
		secVA := uint64(section.VirtualAddress)
		secSize := uint64(section.Size)
		if rva >= secVA && rva+size <= secVA+secSize {
			start := uint64(section.Offset) + (rva - secVA)
			if start <= uint64(len(r.data)) && size <= uint64(len(r.data))-start {
				return r.data[start : start+size], nil
			}
		}
	}
	return nil, fmt.Errorf("PE RVA 0x%x is outside file-backed sections", rva)
}
func (r *imageReader) text(rva uint64) (string, error) {
	if rva == 0 || rva > 0xffffffff {
		return "", fmt.Errorf("null or out-of-range PE name RVA")
	}
	var name []byte
	for i := uint64(0); i < 4096 && rva+i <= 0xffffffff; i++ {
		b, err := r.read(rva+i, 1)
		if err != nil {
			return "", err
		}
		if b[0] == 0 {
			return string(name), nil
		}
		name = append(name, b[0])
	}
	return "", fmt.Errorf("unterminated PE name")
}
func (r *imageReader) exports() (map[string]bool, error) {
	dir := r.header.DataDirectory[0]
	if dir.VirtualAddress == 0 || dir.Size < 40 {
		return nil, fmt.Errorf("missing PE exports")
	}
	table, err := r.read(uint64(dir.VirtualAddress), 40)
	if err != nil {
		return nil, err
	}
	count := binary.LittleEndian.Uint32(table[24:28])
	names := binary.LittleEndian.Uint32(table[32:36])
	if count > 65536 {
		return nil, fmt.Errorf("too many PE exports")
	}
	array, err := r.read(uint64(names), uint64(count)*4)
	if err != nil {
		return nil, err
	}
	result := make(map[string]bool, count)
	for i := uint32(0); i < count; i++ {
		name, err := r.text(uint64(binary.LittleEndian.Uint32(array[i*4:])))
		if err != nil {
			return nil, err
		}
		result[name] = true
	}
	return result, nil
}
func (r *imageReader) lookupSlot() (uint32, error) {
	dir := r.header.DataDirectory[1]
	if dir.VirtualAddress == 0 || dir.Size < 20 || dir.Size > 1<<20 {
		return 0, fmt.Errorf("missing/invalid import directory")
	}
	var slot uint32
	terminated := false
	zeroDescriptor := make([]byte, 20)
	for offset := uint64(0); offset+20 <= uint64(dir.Size); offset += 20 {
		descRVA := uint64(dir.VirtualAddress) + offset
		descriptor, err := r.read(descRVA, 20)
		if err != nil {
			return 0, err
		}
		if bytes.Equal(descriptor, zeroDescriptor) {
			terminated = true
			break
		}
		name, err := r.text(uint64(binary.LittleEndian.Uint32(descriptor[12:16])))
		if err != nil {
			return 0, err
		}
		if !strings.EqualFold(name, "Qt6Network.dll") {
			continue
		}
		original := uint64(binary.LittleEndian.Uint32(descriptor[0:4]))
		iat := uint64(binary.LittleEndian.Uint32(descriptor[16:20]))
		if original == 0 || iat == 0 {
			return 0, fmt.Errorf("Qt imports have no on-disk lookup table")
		}
		ended := false
		for index := uint64(0); index < 16384; index++ {
			thunkRVA := original + index*8
			thunk, err := r.read(thunkRVA, 8)
			if err != nil {
				return 0, err
			}
			address := binary.LittleEndian.Uint64(thunk)
			if address == 0 {
				ended = true
				break
			}
			if address>>63 != 0 {
				continue
			}
			if address > 0xfffffffd {
				return 0, fmt.Errorf("invalid import name RVA")
			}
			symbol, err := r.text(address + 2)
			if err != nil {
				return 0, err
			}
			if symbol == interfaceLookupSymbol {
				if slot != 0 {
					return 0, fmt.Errorf("ambiguous Qt interface lookup import")
				}
				slotRVA := iat + index*8
				if slotRVA > 0xffffffff-8 {
					return 0, fmt.Errorf("import IAT slot RVA overflow")
				}
				if _, err := r.read(slotRVA, 8); err != nil {
					return 0, err
				}
				slot = uint32(slotRVA)
			}
		}
		if !ended {
			return 0, fmt.Errorf("unterminated import lookup table")
		}
	}
	if !terminated || slot == 0 {
		return 0, fmt.Errorf("no supported Qt interface lookup import found")
	}
	return slot, nil
}

type functionRange struct{ start, end uint32 }

func (r *imageReader) functions() ([]functionRange, error) {
	dir := r.header.DataDirectory[3]
	if dir.VirtualAddress == 0 || dir.Size == 0 || dir.Size%12 != 0 || dir.Size > 24<<20 {
		return nil, fmt.Errorf("missing/invalid x64 exception directory")
	}
	data, err := r.read(uint64(dir.VirtualAddress), uint64(dir.Size))
	if err != nil {
		return nil, err
	}
	result := make([]functionRange, 0, len(data)/12)
	for offset := 0; offset < len(data); offset += 12 {
		start := binary.LittleEndian.Uint32(data[offset:])
		end := binary.LittleEndian.Uint32(data[offset+4:])
		if start >= end || end > r.header.SizeOfImage {
			return nil, fmt.Errorf("invalid x64 function range")
		}
		result = append(result, functionRange{start, end})
	}
	sort.Slice(result, func(i, j int) bool { return result[i].start < result[j].start })
	return result, nil
}
func (r *imageReader) scanCallers(slot uint32) ([]uint32, error) {
	functions, err := r.functions()
	if err != nil {
		return nil, err
	}
	var callers []uint32
	for _, section := range r.file.Sections {
		if section.Characteristics&pe.IMAGE_SCN_MEM_EXECUTE == 0 {
			continue
		}
		size := section.Size
		if section.VirtualSize != 0 && section.VirtualSize < size {
			size = section.VirtualSize
		}
		code, err := r.read(uint64(section.VirtualAddress), uint64(size))
		if err != nil {
			return nil, err
		}
		for offset := 0; offset+6 <= len(code); offset++ {
			if code[offset] != 0xff || code[offset+1] != 0x15 {
				continue
			}
			call := uint64(section.VirtualAddress) + uint64(offset)
			if call+6 > 0xffffffff {
				return nil, fmt.Errorf("query call RVA overflow")
			}
			target := int64(call+6) + int64(int32(binary.LittleEndian.Uint32(code[offset+2:])))
			if target != int64(slot) {
				continue
			}
			index := sort.Search(len(functions), func(i int) bool { return uint64(functions[i].start) > call }) - 1
			if index < 0 || uint64(functions[index].end) < call+6 {
				return nil, fmt.Errorf("query call outside a recognized x64 function")
			}
			callers = append(callers, uint32(call+6))
			if len(callers) > maxCacheCallers {
				return nil, fmt.Errorf("more than %d query call sites; automatic cache detection is not supported", maxCacheCallers)
			}
		}
	}
	if len(callers) == 0 {
		return nil, fmt.Errorf("no supported direct Qt query calls found")
	}
	sort.Slice(callers, func(i, j int) bool { return callers[i] < callers[j] })
	for i := 1; i < len(callers); i++ {
		if callers[i] == callers[i-1] {
			return nil, fmt.Errorf("duplicate query call site RVA 0x%x", callers[i])
		}
	}
	return callers, nil
}

func scanAutomaticBuild(directory string, hashes map[string]string) (*buildProfile, error) {
	for name, required := range requiredQtExports {
		image, err := readImage(filepath.Join(directory, name), hashes[name])
		if err != nil {
			return nil, err
		}
		exports, err := image.exports()
		if err != nil {
			return nil, fmt.Errorf("%s: %w", name, err)
		}
		for _, symbol := range required {
			if !exports[symbol] {
				return nil, fmt.Errorf("%s lacks required Qt interface %s", name, symbol)
			}
		}
	}
	image, err := readImage(filepath.Join(directory, "Engine DJ.exe"), hashes["Engine DJ.exe"])
	if err != nil {
		return nil, err
	}
	slot, err := image.lookupSlot()
	if err != nil {
		return nil, err
	}
	callers, err := image.scanCallers(slot)
	if err != nil {
		return nil, err
	}
	return &buildProfile{Name: "Automatic Qt capability detection", Hashes: hashes, Callers: callers, Automatic: true}, nil
}
