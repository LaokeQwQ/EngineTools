package id3

import (
	"bytes"
	"encoding/binary"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
)

// AudioFormat identifies a supported audio container detected from file magic bytes.
type AudioFormat string

const (
	FormatUnknown AudioFormat = ""
	FormatMP3     AudioFormat = "mp3"
	FormatFLAC    AudioFormat = "flac"
	FormatWAV     AudioFormat = "wav"
	FormatAIFF    AudioFormat = "aiff"
	FormatMP4     AudioFormat = "mp4"
	FormatOGG     AudioFormat = "ogg"
)

// ErrUnsupportedFormat is returned when a file is not a recognized, valid audio container.
var ErrUnsupportedFormat = errors.New("unsupported or corrupt audio format")

var supportedExtensions = []string{
	".mp3", ".flac", ".wav", ".aiff", ".aif", ".m4a", ".mp4", ".ogg",
}

// SupportedExtensions returns the lowercase audio extensions supported by this package.
func SupportedExtensions() []string {
	out := make([]string, len(supportedExtensions))
	copy(out, supportedExtensions)
	return out
}

func (f AudioFormat) matchesExtWithCanonical(ext, canonicalExt string) bool {
	ext = strings.ToLower(ext)
	switch f {
	case FormatMP3:
		return ext == ".mp3"
	case FormatFLAC:
		return ext == ".flac"
	case FormatWAV:
		return ext == ".wav"
	case FormatAIFF:
		return ext == ".aiff" || ext == ".aif"
	case FormatMP4:
		return ext == ".m4a" || ext == ".mp4"
	case FormatOGG:
		// For OGG, TagLib FileRef selects Ogg::Vorbis vs Ogg::Opus vs Ogg::FLAC vs
		// Ogg::Speex strictly by filename extension, so require an exact codec match.
		return canonicalExt != "" && ext == strings.ToLower(canonicalExt)
	default:
		return false
	}
}

func isNonMP3AudioExt(ext string) bool {
	switch strings.ToLower(ext) {
	case ".flac", ".wav", ".aiff", ".aif", ".m4a", ".mp4", ".ogg", ".oga", ".opus", ".spx":
		return true
	default:
		return false
	}
}

// nonAudioISOBrands lists ISO BMFF major brands that are still images (HEIF/AVIF/JPEG2000),
// not audio containers, and must be rejected fail-closed.
var nonAudioISOBrands = map[string]bool{
	"heic": true, "heix": true, "hevc": true, "hevx": true,
	"heim": true, "heis": true, "hevm": true, "hevs": true,
	"mif1": true, "msf1": true, "avif": true, "avis": true,
	"jp2 ": true, "jpx ": true, "jpm ": true,
}

// DetectFormat inspects file magic bytes (never blindly trusting extension alone)
// and returns the detected audio container format, failing closed on unsupported,
// truncated, or corrupt files.
func DetectFormat(filePath string) (AudioFormat, error) {
	format, _, err := detectFormatAndExt(filePath)
	return format, err
}

// detectFormatAndExt returns both the detected AudioFormat and the exact canonical
// extension required by TagLib FileRef (e.g., ".ogg" for Vorbis, ".opus" for Opus,
// ".oga" for Ogg FLAC, ".spx" for Speex).
func detectFormatAndExt(filePath string) (AudioFormat, string, error) {
	f, err := os.Open(filePath)
	if err != nil {
		return FormatUnknown, "", err
	}
	defer f.Close()

	info, err := f.Stat()
	if err != nil {
		return FormatUnknown, "", err
	}
	if info.IsDir() {
		return FormatUnknown, "", fmt.Errorf("%w: path is a directory", ErrUnsupportedFormat)
	}
	fileSize := info.Size()
	if fileSize < 4 {
		return FormatUnknown, "", fmt.Errorf("%w: file too small (%d bytes)", ErrUnsupportedFormat, fileSize)
	}

	var head [64]byte
	n, err := io.ReadFull(f, head[:min(int64(len(head)), fileSize)])
	if err != nil && !errors.Is(err, io.EOF) && !errors.Is(err, io.ErrUnexpectedEOF) {
		return FormatUnknown, "", err
	}
	buf := head[:n]

	// 1. FLAC: "fLaC" followed by mandatory 34-byte STREAMINFO metadata block (type 0).
	if len(buf) >= 8 && bytes.Equal(buf[0:4], []byte("fLaC")) {
		blockType := buf[4] & 0x7F
		blockLen := (int(buf[5]) << 16) | (int(buf[6]) << 8) | int(buf[7])
		if fileSize < 42 || blockType != 0 || blockLen != 34 {
			return FormatUnknown, "", fmt.Errorf("%w: invalid or truncated FLAC STREAMINFO header", ErrUnsupportedFormat)
		}
		return FormatFLAC, ".flac", nil
	}

	// 2. WAV: "RIFF" + size (>= 12) + "WAVE" + bounded chunk scan confirming valid "fmt " chunk.
	if len(buf) >= 12 && bytes.Equal(buf[0:4], []byte("RIFF")) && bytes.Equal(buf[8:12], []byte("WAVE")) {
		if err := verifyWAVContainer(f, buf, fileSize); err != nil {
			return FormatUnknown, "", err
		}
		return FormatWAV, ".wav", nil
	}

	// 3. AIFF / AIFC: "FORM" + size (>= 12) + ("AIFF" | "AIFC") + valid "COMM" chunk.
	if len(buf) >= 12 && bytes.Equal(buf[0:4], []byte("FORM")) &&
		(bytes.Equal(buf[8:12], []byte("AIFF")) || bytes.Equal(buf[8:12], []byte("AIFC"))) {
		if err := verifyAIFFContainer(f, buf, fileSize); err != nil {
			return FormatUnknown, "", err
		}
		return FormatAIFF, ".aiff", nil
	}

	// 4. MP4 / M4A: 4-byte box size + "ftyp" + printable non-image brand + following box.
	if len(buf) >= 12 && bytes.Equal(buf[4:8], []byte("ftyp")) {
		if err := verifyMP4Container(f, buf, fileSize); err != nil {
			return FormatUnknown, "", err
		}
		return FormatMP4, ".m4a", nil
	}

	// 5. OGG (Vorbis / Opus / OggFLAC / Speex): verify BOS page structure & audio codec magic.
	if len(buf) >= 5 && bytes.Equal(buf[0:4], []byte("OggS")) && buf[4] == 0x00 {
		ext, err := detectOggCodecExt(f, buf, fileSize)
		if err != nil {
			return FormatUnknown, "", err
		}
		return FormatOGG, ext, nil
	}

	// 6. MP3 starting with ID3v2 header: validate header AND ensure payload is valid MPEG
	//    audio (never zero-only or a corrupted non-MP3 container with prepended ID3).
	if len(buf) >= 10 && bytes.Equal(buf[0:3], []byte("ID3")) {
		ver := buf[3]
		rev := buf[4]
		flags := buf[5]
		if ver < 2 || ver > 4 || rev != 0 {
			return FormatUnknown, "", fmt.Errorf("%w: invalid ID3v2 version %d.%d", ErrUnsupportedFormat, ver, rev)
		}
		if (buf[6]|buf[7]|buf[8]|buf[9])&0x80 != 0 {
			return FormatUnknown, "", fmt.Errorf("%w: invalid synchsafe ID3v2 size", ErrUnsupportedFormat)
		}
		tagSize := parseSynchsafe32(buf[6:10])
		totalTag := int64(10) + tagSize
		if ver == 4 && (flags&0x10) != 0 {
			totalTag += 10 // ID3v2.4 footer
		}
		if totalTag >= fileSize {
			return FormatUnknown, "", fmt.Errorf("%w: ID3v2 tag has no audio payload", ErrUnsupportedFormat)
		}
		// Reject files that carry a non-MP3 audio extension with prepended ID3.
		if isNonMP3AudioExt(filepath.Ext(filePath)) {
			return FormatUnknown, "", fmt.Errorf("%w: non-MP3 extension %q has raw ID3v2 header", ErrUnsupportedFormat, filepath.Ext(filePath))
		}
		if err := verifyPostID3Payload(f, totalTag, fileSize); err != nil {
			return FormatUnknown, "", err
		}
		return FormatMP3, ".mp3", nil
	}

	// 7. Raw MP3 without ID3v2 tag: must contain a complete valid MPEG audio frame
	//    near the start of the file (allowing small zero padding).
	if hasValidMPEGFrameSync(f, 0, fileSize) {
		if isNonMP3AudioExt(filepath.Ext(filePath)) {
			return FormatUnknown, "", fmt.Errorf("%w: extension %q conflicts with MPEG audio data", ErrUnsupportedFormat, filepath.Ext(filePath))
		}
		return FormatMP3, ".mp3", nil
	}

	return FormatUnknown, "", fmt.Errorf("%w: unrecognized file header", ErrUnsupportedFormat)
}

func parseSynchsafe32(b []byte) int64 {
	return (int64(b[0]) << 21) | (int64(b[1]) << 14) | (int64(b[2]) << 7) | int64(b[3])
}

func isPrintableBrand(b []byte) bool {
	for _, c := range b {
		if c < 0x20 || c > 0x7E {
			return false
		}
	}
	return true
}

func verifyWAVContainer(f *os.File, head []byte, fileSize int64) error {
	if fileSize < 20 {
		return fmt.Errorf("%w: truncated WAV container", ErrUnsupportedFormat)
	}
	riffSize := uint64(binary.LittleEndian.Uint32(head[4:8]))
	if riffSize < 12 {
		return fmt.Errorf("%w: invalid WAV RIFF size %d", ErrUnsupportedFormat, riffSize)
	}

	limit := fileSize
	if end := uint64(8) + riffSize; end < uint64(limit) {
		limit = int64(end)
	}

	pos := int64(12)
	var ch [8]byte
	for range 64 {
		if pos+8 > limit {
			break
		}
		if _, err := f.ReadAt(ch[:], pos); err != nil {
			return fmt.Errorf("%w: truncated WAV chunk header", ErrUnsupportedFormat)
		}
		chunkSize := int64(binary.LittleEndian.Uint32(ch[4:8]))
		if chunkSize < 0 || pos+8+chunkSize > fileSize {
			return fmt.Errorf("%w: WAV chunk %q exceeds file bounds", ErrUnsupportedFormat, string(ch[0:4]))
		}
		if bytes.Equal(ch[0:4], []byte("fmt ")) && chunkSize >= 16 {
			return nil
		}
		next := pos + 8 + chunkSize + (chunkSize & 1) // RIFF chunks are word-aligned
		if next <= pos {
			break
		}
		pos = next
	}
	return fmt.Errorf("%w: WAV container missing valid fmt chunk", ErrUnsupportedFormat)
}

func verifyAIFFContainer(f *os.File, head []byte, fileSize int64) error {
	if fileSize < 20 {
		return fmt.Errorf("%w: truncated AIFF container", ErrUnsupportedFormat)
	}
	formSize := uint64(binary.BigEndian.Uint32(head[4:8]))
	if formSize < 12 {
		return fmt.Errorf("%w: invalid AIFF FORM size %d", ErrUnsupportedFormat, formSize)
	}

	limit := fileSize
	if end := uint64(8) + formSize; end < uint64(limit) {
		limit = int64(end)
	}

	pos := int64(12)
	var ch [8]byte
	for range 64 {
		if pos+8 > limit {
			break
		}
		if _, err := f.ReadAt(ch[:], pos); err != nil {
			return fmt.Errorf("%w: truncated AIFF chunk header", ErrUnsupportedFormat)
		}
		chunkSize := int64(binary.BigEndian.Uint32(ch[4:8]))
		if chunkSize < 0 || pos+8+chunkSize > fileSize {
			return fmt.Errorf("%w: AIFF chunk %q exceeds file bounds", ErrUnsupportedFormat, string(ch[0:4]))
		}
		if bytes.Equal(ch[0:4], []byte("COMM")) && chunkSize >= 18 {
			return nil
		}
		next := pos + 8 + chunkSize + (chunkSize & 1) // IFF chunks are word-aligned
		if next <= pos {
			break
		}
		pos = next
	}
	return fmt.Errorf("%w: AIFF container missing valid COMM chunk", ErrUnsupportedFormat)
}

func verifyMP4Container(f *os.File, head []byte, fileSize int64) error {
	boxSize := binary.BigEndian.Uint32(head[0:4])
	if boxSize < 12 || int64(boxSize)+8 > fileSize || !isPrintableBrand(head[8:12]) {
		return fmt.Errorf("%w: invalid or truncated MP4 ftyp box", ErrUnsupportedFormat)
	}
	majorBrand := strings.ToLower(string(head[8:12]))
	if nonAudioISOBrands[majorBrand] {
		return fmt.Errorf("%w: non-audio ISO BMFF brand %q", ErrUnsupportedFormat, majorBrand)
	}

	// Verify the next top-level box header after ftyp has a printable 4CC and sane size.
	var nextBox [8]byte
	if _, err := f.ReadAt(nextBox[:], int64(boxSize)); err != nil {
		return fmt.Errorf("%w: truncated MP4 after ftyp box", ErrUnsupportedFormat)
	}
	if !isPrintableBrand(nextBox[4:8]) {
		return fmt.Errorf("%w: invalid MP4 box type after ftyp", ErrUnsupportedFormat)
	}
	nextSize := binary.BigEndian.Uint32(nextBox[0:4])
	if nextSize != 0 && nextSize != 1 && (nextSize < 8 || int64(boxSize)+int64(nextSize) > fileSize) {
		return fmt.Errorf("%w: invalid MP4 box size after ftyp", ErrUnsupportedFormat)
	}
	return nil
}

// detectOggCodecExt validates the Ogg BOS page structure and inspects its codec
// identification magic to return the exact TagLib extension (".ogg" for Vorbis,
// ".opus" for Opus), failing closed on non-audio or unsafe Ogg streams.
// Note: Ogg FLAC (\x7fFLAC) is intentionally rejected fail-closed because upstream
// TagLib v2.1.1's Ogg::FLAC::File::save() clears the 0x80 last-metadata-block bit
// on VORBIS_COMMENT, rendering saved .oga files unreadable.
func detectOggCodecExt(f *os.File, head []byte, fileSize int64) (string, error) {
	if len(head) < 27 || fileSize < 27 {
		return "", fmt.Errorf("%w: truncated OGG page header", ErrUnsupportedFormat)
	}
	// Page 0 must have the Beginning-Of-Stream (BOS) flag set.
	if (head[5] & 0x02) == 0 {
		return "", fmt.Errorf("%w: OGG stream missing BOS flag", ErrUnsupportedFormat)
	}
	numSegments := int(head[26])
	payloadOffset := int64(27 + numSegments)
	if payloadOffset > fileSize {
		return "", fmt.Errorf("%w: truncated OGG segment table", ErrUnsupportedFormat)
	}

	segTable := make([]byte, numSegments)
	if _, err := f.ReadAt(segTable, 27); err != nil {
		return "", fmt.Errorf("%w: failed to read OGG segment table", ErrUnsupportedFormat)
	}
	var payloadLen int64
	for _, s := range segTable {
		payloadLen += int64(s)
	}
	if payloadLen < 7 || payloadOffset+payloadLen > fileSize {
		return "", fmt.Errorf("%w: truncated OGG BOS page payload", ErrUnsupportedFormat)
	}

	var magic [16]byte
	readLen := min(payloadLen, int64(len(magic)))
	if _, err := f.ReadAt(magic[:readLen], payloadOffset); err != nil {
		return "", fmt.Errorf("%w: failed to read OGG codec header", ErrUnsupportedFormat)
	}
	m := magic[:readLen]

	switch {
	case len(m) >= 7 && bytes.Equal(m[0:7], []byte("\x01vorbis")):
		return ".ogg", nil
	case len(m) >= 8 && bytes.Equal(m[0:8], []byte("OpusHead")):
		return ".opus", nil
	default:
		return "", fmt.Errorf("%w: unsupported OGG stream codec", ErrUnsupportedFormat)
	}
}

func verifyPostID3Payload(f *os.File, offset, fileSize int64) error {
	// Skip up to 64 KiB of zero padding after ID3v2 tag, then require valid MPEG audio.
	const maxZeroPad = 64 * 1024
	const chunkSize = 4096

	pos := offset
	zeroScanned := int64(0)
	var buf [chunkSize]byte

	for pos < fileSize {
		toRead := min(int64(len(buf)), fileSize-pos)
		n, err := f.ReadAt(buf[:toRead], pos)
		if err != nil && !errors.Is(err, io.EOF) {
			return err
		}
		if n == 0 {
			break
		}
		nonZero := 0
		for nonZero < n && buf[nonZero] == 0 {
			nonZero++
		}
		if nonZero < n {
			// Found first non-zero byte at absPos = pos + nonZero.
			absPos := pos + int64(nonZero)
			scanLen := min(fileSize-absPos, int64(4096))
			payload := make([]byte, scanLen)
			pn, perr := f.ReadAt(payload, absPos)
			if perr != nil && !errors.Is(perr, io.EOF) {
				return perr
			}
			payload = payload[:pn]

			// Guard against non-MP3 containers corrupted with a prepended ID3 header.
			if (len(payload) >= 4 && bytes.Equal(payload[0:4], []byte("fLaC"))) ||
				(len(payload) >= 12 && bytes.Equal(payload[0:4], []byte("RIFF")) && bytes.Equal(payload[8:12], []byte("WAVE"))) ||
				(len(payload) >= 12 && bytes.Equal(payload[0:4], []byte("FORM")) && (bytes.Equal(payload[8:12], []byte("AIFF")) || bytes.Equal(payload[8:12], []byte("AIFC")))) ||
				(len(payload) >= 8 && bytes.Equal(payload[4:8], []byte("ftyp"))) ||
				(len(payload) >= 4 && bytes.Equal(payload[0:4], []byte("OggS"))) {
				return fmt.Errorf("%w: non-MP3 container with prepended ID3v2 header", ErrUnsupportedFormat)
			}

			// Verify a complete valid MPEG frame header in payload within file bounds.
			if idx := findMPEGFrameHeader(payload); idx >= 0 {
				frameLen := mpegFrameLength(payload[idx : idx+4])
				if frameLen > 0 && absPos+int64(idx+frameLen) <= fileSize {
					return nil
				}
			}
			return fmt.Errorf("%w: ID3v2 header not followed by valid MPEG audio", ErrUnsupportedFormat)
		}
		zeroScanned += int64(n)
		pos += int64(n)
		if zeroScanned > maxZeroPad {
			return fmt.Errorf("%w: excessive zero padding after ID3v2 header", ErrUnsupportedFormat)
		}
	}

	return fmt.Errorf("%w: ID3v2 header followed only by zero padding", ErrUnsupportedFormat)
}

func hasValidMPEGFrameSync(f *os.File, offset, fileSize int64) bool {
	scanLen := min(fileSize-offset, int64(4096))
	if scanLen < 4 {
		return false
	}
	buf := make([]byte, scanLen)
	n, err := f.ReadAt(buf, offset)
	if err != nil && !errors.Is(err, io.EOF) {
		return false
	}
	buf = buf[:n]

	// Skip leading zero bytes only (a real raw MP3 starts with MPEG sync, possibly after zero padding).
	pos := 0
	for pos < len(buf) && buf[pos] == 0 {
		pos++
	}
	if pos+4 > len(buf) {
		return false
	}
	if !isValidMPEGFrameHeader(buf[pos : pos+4]) {
		return false
	}
	frameLen := mpegFrameLength(buf[pos : pos+4])
	if frameLen <= 0 || offset+int64(pos+frameLen) > fileSize {
		return false
	}
	// If the file is large enough to hold a second frame, verify the next frame sync
	// at the computed frame length (or trailing 128-byte ID3v1 tag).
	if offset+int64(pos+frameLen)+4 <= fileSize {
		var nextHdr [4]byte
		if _, err := f.ReadAt(nextHdr[:], offset+int64(pos+frameLen)); err == nil {
			if isValidMPEGFrameHeader(nextHdr[:]) {
				return true
			}
			if bytes.Equal(nextHdr[0:3], []byte("TAG")) && offset+int64(pos+frameLen)+id3v1Size == fileSize {
				return true
			}
			return false
		}
		return false
	}
	return true
}

func findMPEGFrameHeader(buf []byte) int {
	for i := 0; i+4 <= len(buf); i++ {
		if buf[i] == 0xFF && isValidMPEGFrameHeader(buf[i:i+4]) {
			return i
		}
	}
	return -1
}

// isValidMPEGFrameHeader checks a 4-byte MPEG-1/2/2.5 Layer I/II/III frame header.
// Note that layer == 0 is reserved in MPEG audio (and used by ADTS AAC), so this
// also rejects raw ADTS AAC streams cleanly.
func isValidMPEGFrameHeader(h []byte) bool {
	if len(h) < 4 {
		return false
	}
	if h[0] != 0xFF || (h[1]&0xE0) != 0xE0 {
		return false
	}
	version := (h[1] >> 3) & 0x03
	layer := (h[1] >> 1) & 0x03
	bitrateIdx := (h[2] >> 4) & 0x0F
	sampleRateIdx := (h[2] >> 2) & 0x03

	if version == 0x01 { // reserved
		return false
	}
	if layer == 0x00 { // reserved (rejects ADTS AAC)
		return false
	}
	if bitrateIdx == 0x00 || bitrateIdx == 0x0F { // free / invalid
		return false
	}
	if sampleRateIdx == 0x03 { // reserved
		return false
	}
	return true
}

// mpegFrameLength returns the byte length of an MPEG audio frame, or 0 if indeterminate.
func mpegFrameLength(h []byte) int {
	if !isValidMPEGFrameHeader(h) {
		return 0
	}
	version := (h[1] >> 3) & 0x03 // 0=2.5, 2=2, 3=1
	layer := (h[1] >> 1) & 0x03   // 1=L3, 2=L2, 3=L1
	bitrateIdx := (h[2] >> 4) & 0x0F
	sampleRateIdx := (h[2] >> 2) & 0x03
	padding := int((h[2] >> 1) & 0x01)

	var sampleRates = [4][3]int{
		0: {11025, 12000, 8000},  // MPEG 2.5
		2: {22050, 24000, 16000}, // MPEG 2
		3: {44100, 48000, 32000}, // MPEG 1
	}
	sr := sampleRates[version][sampleRateIdx]
	if sr == 0 {
		return 0
	}

	var bitrateKbps int
	if version == 3 { // MPEG 1
		switch layer {
		case 3: // Layer I
			bitrateKbps = [...]int{0, 32, 64, 96, 128, 160, 192, 224, 256, 288, 320, 352, 384, 416, 448, 0}[bitrateIdx]
		case 2: // Layer II
			bitrateKbps = [...]int{0, 32, 48, 56, 64, 80, 96, 112, 128, 160, 192, 224, 256, 320, 384, 0}[bitrateIdx]
		case 1: // Layer III
			bitrateKbps = [...]int{0, 32, 40, 48, 56, 64, 80, 96, 112, 128, 160, 192, 224, 256, 320, 0}[bitrateIdx]
		}
	} else { // MPEG 2 / 2.5
		switch layer {
		case 3: // Layer I
			bitrateKbps = [...]int{0, 32, 48, 56, 64, 80, 96, 112, 128, 144, 160, 176, 192, 224, 256, 0}[bitrateIdx]
		case 2, 1: // Layer II & III
			bitrateKbps = [...]int{0, 8, 16, 24, 32, 40, 48, 56, 64, 80, 96, 112, 128, 144, 160, 0}[bitrateIdx]
		}
	}
	if bitrateKbps == 0 {
		return 0
	}

	bitrate := bitrateKbps * 1000
	if layer == 3 { // Layer I
		return (12*bitrate/sr + padding) * 4
	}
	if layer == 1 && version != 3 { // MPEG 2/2.5 Layer III uses 576 samples/frame -> 72
		return 72*bitrate/sr + padding
	}
	return 144*bitrate/sr + padding
}
