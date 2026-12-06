package id3

import (
	"bytes"
	"encoding/binary"
	"errors"
	"fmt"
	"io"
	"os"
	"strings"
	"unicode/utf16"
)

const (
	id3v1Size       = 128
	maxID3v2TagSize = 256 << 20 // 256 MiB safety cap

	ptFrontCover byte = 3
)

// errMP3UseTaglib signals that an MP3 uses legacy ID3v2.2, tag-level unsync/extended
// headers, or frame-level compression/encryption/unsync flags and should be delegated
// to TagLib's full C++ ID3v2 parser/writer.
var errMP3UseTaglib = errors.New("MP3 requires TagLib ID3v2 parser")

type rawID3Frame struct {
	ID    string
	Flags uint16
	Body  []byte
}

type mp3Picture struct {
	FrameIdx    int // index in parsedMP3.frames (-1 for newly constructed pictures)
	Flags       uint16
	MimeType    string
	PictureType byte
	Description string
	Picture     []byte
}

type parsedMP3 struct {
	version     byte // 3 or 4
	origTagSize int64
	hasID3v1    bool
	frames      []rawID3Frame // ALL frames preserved verbatim in original order
	pictures    []mp3Picture
}

// openMP3Tag safely opens and parses an MP3's ID3v2.3/v2.4 frames directly from
// raw tag bytes so untouched frames (TXXX, COMM, USLT, GEOB, PRIV, etc.) are
// preserved 100% byte-for-byte verbatim. Delegates to TagLib (errMP3UseTaglib)
// for ID3v2.2, unsynchronised/extended-header tags, or frames with low-byte
// format flags.
func openMP3Tag(filePath string) (*parsedMP3, error) {
	f, err := os.Open(filePath)
	if err != nil {
		return nil, fmt.Errorf("failed to open file: %w", err)
	}
	defer f.Close()

	info, err := f.Stat()
	if err != nil {
		return nil, fmt.Errorf("failed to stat file: %w", err)
	}
	fileSize := info.Size()

	var hdr [10]byte
	n, err := io.ReadFull(f, hdr[:min(int64(len(hdr)), fileSize)])
	if err != nil && !errors.Is(err, io.EOF) && !errors.Is(err, io.ErrUnexpectedEOF) {
		return nil, fmt.Errorf("failed to read header: %w", err)
	}

	if n >= 10 && bytes.Equal(hdr[0:3], []byte("ID3")) {
		ver := hdr[3]
		flags := hdr[5]
		if ver == 2 {
			return nil, errMP3UseTaglib
		}
		if ver != 3 && ver != 4 {
			return nil, fmt.Errorf("unsupported ID3v2 version 2.%d", ver)
		}
		// Delegate tags with unsynchronisation (0x80), extended header (0x40),
		// or experimental/footer complexities cleanly to TagLib.
		if (flags & 0xC0) != 0 {
			return nil, errMP3UseTaglib
		}
		if (hdr[6]|hdr[7]|hdr[8]|hdr[9])&0x80 != 0 {
			return nil, fmt.Errorf("invalid synchsafe ID3v2 tag size")
		}
		framesSize := parseSynchsafe32(hdr[6:10])
		origTagSize := int64(10) + framesSize
		if ver == 4 && (flags&0x10) != 0 {
			origTagSize += 10
		}
		if origTagSize > fileSize {
			return nil, fmt.Errorf("ID3v2 tag size (%d) exceeds file size (%d)", origTagSize, fileSize)
		}
		if origTagSize > maxID3v2TagSize {
			return nil, fmt.Errorf("ID3v2 tag size (%d) exceeds safety limit", origTagSize)
		}

		rawTag := make([]byte, origTagSize)
		if _, err := f.ReadAt(rawTag, 0); err != nil {
			return nil, fmt.Errorf("failed to read ID3v2 tag: %w", err)
		}

		frames, pics, err := parseRawID3v2Frames(rawTag, ver)
		if err != nil {
			return nil, err
		}

		return &parsedMP3{
			version:     ver,
			origTagSize: origTagSize,
			hasID3v1:    hasID3v1At(f, fileSize, origTagSize),
			frames:      frames,
			pictures:    pics,
		}, nil
	}

	// No ID3v2 header present yet — prepare a fresh ID3v2.4 tag in memory.
	return &parsedMP3{
		version:     4,
		origTagSize: 0,
		hasID3v1:    hasID3v1At(f, fileSize, 0),
	}, nil
}

func isValidFrameID(id []byte) bool {
	if len(id) != 4 {
		return false
	}
	for _, c := range id {
		if !((c >= 'A' && c <= 'Z') || (c >= '0' && c <= '9')) {
			return false
		}
	}
	return true
}

func parseRawID3v2Frames(rawTag []byte, version byte) ([]rawID3Frame, []mp3Picture, error) {
	if len(rawTag) < 10 || !bytes.Equal(rawTag[0:3], []byte("ID3")) {
		return nil, nil, fmt.Errorf("invalid ID3v2 header")
	}
	framesSize := parseSynchsafe32(rawTag[6:10])
	end := int64(10) + framesSize
	if end > int64(len(rawTag)) {
		return nil, nil, fmt.Errorf("ID3v2 frames exceed buffer")
	}

	var frames []rawID3Frame
	var pics []mp3Picture
	pos := int64(10)

	for pos+10 <= end {
		frameID := rawTag[pos : pos+4]
		if frameID[0] == 0 {
			break // padding
		}
		if !isValidFrameID(frameID) {
			return nil, nil, errMP3UseTaglib
		}

		var frameSize int64
		if version == 4 {
			if (rawTag[pos+4]|rawTag[pos+5]|rawTag[pos+6]|rawTag[pos+7])&0x80 != 0 {
				// Some legacy v2.4 writers mistakenly emit non-synchsafe frame sizes;
				// delegate to TagLib which handles recovery cleanly.
				return nil, nil, errMP3UseTaglib
			}
			frameSize = parseSynchsafe32(rawTag[pos+4 : pos+8])
		} else {
			frameSize = int64(binary.BigEndian.Uint32(rawTag[pos+4 : pos+8]))
		}
		frameFlags := binary.BigEndian.Uint16(rawTag[pos+8 : pos+10])
		pos += 10
		if frameSize <= 0 || pos+frameSize > end {
			return nil, nil, errMP3UseTaglib
		}
		// Only low-byte format flags (compression, encryption, grouping, per-frame
		// unsync, data length indicator) alter frame body decoding; high-byte status
		// flags (e.g. 0x4000 File Alter Preservation) are benign and preserved verbatim.
		if (frameFlags & 0x00FF) != 0 {
			return nil, nil, errMP3UseTaglib
		}

		body := make([]byte, frameSize)
		copy(body, rawTag[pos:pos+frameSize])
		pos += frameSize

		idStr := string(frameID)
		frameIdx := len(frames)
		frames = append(frames, rawID3Frame{
			ID:    idStr,
			Flags: frameFlags,
			Body:  body,
		})

		if idStr == "APIC" {
			pic, ok := parseAPICBody(body)
			if !ok {
				return nil, nil, errMP3UseTaglib
			}
			pic.FrameIdx = frameIdx
			pic.Flags = frameFlags
			pics = append(pics, pic)
		}
	}

	return frames, pics, nil
}

func (p *parsedMP3) yearFrameID() string {
	if p.version == 3 {
		return "TYER"
	}
	return "TDRC"
}

func (p *parsedMP3) getText(frameID string) string {
	for _, fr := range p.frames {
		if fr.ID == frameID {
			return decodeID3TextBody(fr.Body)
		}
	}
	return ""
}

func (p *parsedMP3) hasFrame(frameID string) bool {
	for _, fr := range p.frames {
		if fr.ID == frameID {
			return true
		}
	}
	return false
}

func (p *parsedMP3) getYear() string {
	if y := p.getText(p.yearFrameID()); y != "" {
		return y
	}
	if p.version == 4 {
		return p.getText("TYER")
	}
	return p.getText("TDRC")
}

func (p *parsedMP3) deleteFrames(frameID string) {
	out := p.frames[:0]
	for _, fr := range p.frames {
		if fr.ID == frameID {
			continue
		}
		out = append(out, fr)
	}
	p.frames = out
}

func (p *parsedMP3) setTextFrame(frameID, value string) {
	if value == "" {
		p.deleteFrames(frameID)
		return
	}
	body := encodeID3TextBody(p.version, value)
	replaced := false
	out := p.frames[:0]
	for _, fr := range p.frames {
		if fr.ID == frameID {
			if !replaced {
				out = append(out, rawID3Frame{ID: frameID, Flags: fr.Flags, Body: body})
				replaced = true
			}
			continue
		}
		out = append(out, fr)
	}
	if !replaced {
		out = append(out, rawID3Frame{ID: frameID, Flags: 0, Body: body})
	}
	p.frames = out
}

// sanitizeV23TextFrames converts any pre-existing ID3v2.3 standard text frame
// (T*** except TXXX) that used illegal v2.3 encodings (0x03 UTF-8 or 0x02 UTF-16BE)
// into spec-compliant 0x00 ISO-8859-1 or 0x01 UTF-16LE+BOM. Non-text frames and
// TXXX/COMM/USLT/GEOB frames are NEVER modified.
func (p *parsedMP3) sanitizeV23TextFrames() {
	if p.version != 3 {
		return
	}
	for i := range p.frames {
		fr := &p.frames[i]
		if len(fr.ID) != 4 || fr.ID[0] != 'T' || fr.ID == "TXXX" || len(fr.Body) == 0 {
			continue
		}
		enc := fr.Body[0]
		if enc == 0x02 || enc == 0x03 {
			text := decodeID3TextBody(fr.Body)
			fr.Body = encodeID3TextBody(3, text)
		}
	}
}

func (p *parsedMP3) serialize() ([]byte, error) {
	if len(p.frames) == 0 {
		return nil, nil
	}
	p.sanitizeV23TextFrames()

	var totalFrames int64
	for _, fr := range p.frames {
		if len(fr.Body) == 0 {
			continue
		}
		totalFrames += 10 + int64(len(fr.Body))
	}
	if totalFrames == 0 {
		return nil, nil
	}
	if totalFrames > (1<<28)-1 {
		return nil, fmt.Errorf("ID3v2 tag size %d exceeds synchsafe 256 MiB limit", totalFrames)
	}

	out := make([]byte, 0, 10+totalFrames)
	out = append(out, 'I', 'D', '3', p.version, 0x00, 0x00)
	out = appendSynchsafe32(out, uint32(totalFrames))

	for _, fr := range p.frames {
		if len(fr.Body) == 0 {
			continue
		}
		out = append(out, fr.ID...)
		if p.version == 4 {
			out = appendSynchsafe32(out, uint32(len(fr.Body)))
		} else {
			out = binary.BigEndian.AppendUint32(out, uint32(len(fr.Body)))
		}
		out = binary.BigEndian.AppendUint16(out, fr.Flags)
		out = append(out, fr.Body...)
	}
	return out, nil
}

func appendSynchsafe32(dst []byte, v uint32) []byte {
	return append(dst,
		byte((v>>21)&0x7F),
		byte((v>>14)&0x7F),
		byte((v>>7)&0x7F),
		byte(v&0x7F),
	)
}

func encodeISO88591(s string) []byte {
	out := make([]byte, 0, len(s))
	for _, r := range s {
		out = append(out, byte(r))
	}
	return out
}

func encodeID3TextBody(version byte, text string) []byte {
	if version == 3 {
		if isISO88591(text) {
			enc := encodeISO88591(text)
			buf := make([]byte, 0, 1+len(enc)+1)
			buf = append(buf, 0x00)
			buf = append(buf, enc...)
			buf = append(buf, 0x00)
			return buf
		}
		enc := encodeUTF16LEWithBOM(text)
		buf := make([]byte, 0, 1+len(enc)+2)
		buf = append(buf, 0x01)
		buf = append(buf, enc...)
		buf = append(buf, 0x00, 0x00)
		return buf
	}
	// ID3v2.4: UTF-8 (0x03)
	buf := make([]byte, 0, 1+len(text)+1)
	buf = append(buf, 0x03)
	buf = append(buf, text...)
	buf = append(buf, 0x00)
	return buf
}

func encodeAPICBody(version byte, p mp3Picture) []byte {
	var encByte byte
	var descBytes []byte
	var term []byte

	if version == 3 {
		if isISO88591(p.Description) {
			encByte = 0x00
			descBytes = encodeISO88591(p.Description)
			term = []byte{0x00}
		} else {
			encByte = 0x01
			descBytes = encodeUTF16LEWithBOM(p.Description)
			term = []byte{0x00, 0x00}
		}
	} else {
		encByte = 0x03
		descBytes = []byte(p.Description)
		term = []byte{0x00}
	}

	buf := make([]byte, 0, 1+len(p.MimeType)+1+1+len(descBytes)+len(term)+len(p.Picture))
	buf = append(buf, encByte)
	buf = append(buf, p.MimeType...)
	buf = append(buf, 0x00)
	buf = append(buf, p.PictureType)
	buf = append(buf, descBytes...)
	buf = append(buf, term...)
	buf = append(buf, p.Picture...)
	return buf
}

func decodeID3TextBody(body []byte) string {
	if len(body) < 2 {
		return ""
	}
	enc := body[0]
	data := body[1:]
	switch enc {
	case 0: // ISO-8859-1
		if idx := bytes.IndexByte(data, 0); idx >= 0 {
			data = data[:idx]
		}
		return decodeISO88591(data)
	case 3: // UTF-8
		if idx := bytes.IndexByte(data, 0); idx >= 0 {
			data = data[:idx]
		}
		return string(data)
	case 1: // UTF-16 with BOM
		return decodeUTF16Bytes(data, false)
	case 2: // UTF-16BE without BOM
		return decodeUTF16Bytes(data, true)
	default:
		if idx := bytes.IndexByte(data, 0); idx >= 0 {
			data = data[:idx]
		}
		return string(data)
	}
}

func isISO88591(s string) bool {
	for _, r := range s {
		if r > 0xFF {
			return false
		}
	}
	return true
}

func encodeUTF16LEWithBOM(s string) []byte {
	u16 := utf16.Encode([]rune(s))
	out := make([]byte, 2+len(u16)*2)
	out[0], out[1] = 0xFF, 0xFE // UTF-16LE BOM
	for i, v := range u16 {
		binary.LittleEndian.PutUint16(out[2+i*2:], v)
	}
	return out
}

func parseAPICBody(body []byte) (mp3Picture, bool) {
	if len(body) < 4 {
		return mp3Picture{}, false
	}
	enc := body[0]
	rest := body[1:]
	mimeEnd := bytes.IndexByte(rest, 0)
	if mimeEnd < 0 || mimeEnd+2 > len(rest) {
		return mp3Picture{}, false
	}
	mime := string(rest[:mimeEnd])
	picType := rest[mimeEnd+1]
	descAndPic := rest[mimeEnd+2:]

	var desc string
	var imgBytes []byte
	switch enc {
	case 0, 3: // ISO-8859-1 or UTF-8: single 0x00 terminator
		term := bytes.IndexByte(descAndPic, 0)
		if term < 0 {
			return mp3Picture{}, false
		}
		if enc == 0 {
			desc = decodeISO88591(descAndPic[:term])
		} else {
			desc = string(descAndPic[:term])
		}
		imgBytes = descAndPic[term+1:]
	case 1, 2: // UTF-16 with BOM or UTF-16BE: 2-byte aligned 0x00 0x00 terminator
		term := -1
		for i := 0; i+1 < len(descAndPic); i += 2 {
			if descAndPic[i] == 0 && descAndPic[i+1] == 0 {
				term = i
				break
			}
		}
		if term < 0 {
			return mp3Picture{}, false
		}
		desc = decodeUTF16Bytes(descAndPic[:term], enc == 2)
		imgBytes = descAndPic[term+2:]
	default:
		return mp3Picture{}, false
	}

	picCopy := make([]byte, len(imgBytes))
	copy(picCopy, imgBytes)
	return mp3Picture{
		FrameIdx:    -1,
		MimeType:    mime,
		PictureType: picType,
		Description: desc,
		Picture:     picCopy,
	}, true
}

func decodeISO88591(b []byte) string {
	runes := make([]rune, len(b))
	for i, c := range b {
		runes[i] = rune(c)
	}
	return string(runes)
}

func decodeUTF16Bytes(b []byte, forceBE bool) string {
	if len(b) < 2 {
		return ""
	}
	littleEndian := false
	if !forceBE && len(b) >= 2 {
		if b[0] == 0xFF && b[1] == 0xFE {
			littleEndian = true
			b = b[2:]
		} else if b[0] == 0xFE && b[1] == 0xFF {
			littleEndian = false
			b = b[2:]
		}
	}
	u16 := make([]uint16, 0, len(b)/2)
	for i := 0; i+1 < len(b); i += 2 {
		var code uint16
		if littleEndian {
			code = binary.LittleEndian.Uint16(b[i : i+2])
		} else {
			code = binary.BigEndian.Uint16(b[i : i+2])
		}
		if code == 0 {
			break // stop at UTF-16 NUL terminator (tolerates legacy odd-NUL padding)
		}
		u16 = append(u16, code)
	}
	return string(utf16.Decode(u16))
}

// normalizeInitialKey formats a musical key as spec-compliant ASCII for ID3 TKEY
// (and consistent cross-format INITIALKEY): converts Unicode ♭/♯ to b/#, handles
// verbose major/minor suffixes, and enforces the 3-char ASCII ID3 TKEY limit.
func normalizeInitialKey(key string) string {
	k := strings.TrimSpace(key)
	if k == "" {
		return ""
	}
	replacer := strings.NewReplacer(
		"♭", "b",
		"♯", "#",
		"♮", "",
		"－", "-",
	)
	k = replacer.Replace(k)

	lower := strings.ToLower(k)
	switch {
	case strings.HasSuffix(lower, " minor"):
		k = strings.TrimSpace(k[:len(k)-6]) + "m"
	case strings.HasSuffix(lower, " min"):
		k = strings.TrimSpace(k[:len(k)-4]) + "m"
	case strings.HasSuffix(lower, " major"):
		k = strings.TrimSpace(k[:len(k)-6])
	case strings.HasSuffix(lower, " maj"):
		k = strings.TrimSpace(k[:len(k)-4])
	}

	var ascii strings.Builder
	for _, r := range k {
		if r >= 0x21 && r <= 0x7E {
			ascii.WriteRune(r)
		}
	}
	out := ascii.String()
	// ID3v2 TKEY specification caps keys at 3 ASCII characters (e.g., "Bbm", "F#m", "12A").
	if len(out) > 3 {
		out = out[:3]
	}
	return out
}

func hasID3v1At(f *os.File, fileSize, origTagSize int64) bool {
	if fileSize-origTagSize < id3v1Size {
		return false
	}
	var magic [3]byte
	if _, err := f.ReadAt(magic[:], fileSize-id3v1Size); err != nil {
		return false
	}
	return bytes.Equal(magic[:], []byte("TAG"))
}

func readID3v1Fallback(filePath string) (title, artist, album, year, genre string, ok bool) {
	f, err := os.Open(filePath)
	if err != nil {
		return "", "", "", "", "", false
	}
	defer f.Close()

	info, err := f.Stat()
	if err != nil || info.Size() < id3v1Size {
		return "", "", "", "", "", false
	}
	var buf [id3v1Size]byte
	if _, err := f.ReadAt(buf[:], info.Size()-id3v1Size); err != nil {
		return "", "", "", "", "", false
	}
	if !bytes.Equal(buf[0:3], []byte("TAG")) {
		return "", "", "", "", "", false
	}
	trim := func(b []byte) string {
		if idx := bytes.IndexByte(b, 0); idx >= 0 {
			b = b[:idx]
		}
		return strings.TrimSpace(decodeISO88591(b))
	}
	title = trim(buf[3:33])
	artist = trim(buf[33:63])
	album = trim(buf[63:93])
	year = trim(buf[93:97])
	genreByte := buf[127]
	if int(genreByte) < len(id3v1Genres) {
		genre = id3v1Genres[genreByte]
	}
	return title, artist, album, year, genre, true
}

// seedMP3FromID3v1 copies legacy ID3v1 fields into a newly-created ID3v2 tag
// so partial operations like WriteBPMKey or SetCover on an ID3v1-only MP3 never
// hide or wipe existing Title/Artist/Album/Year/Genre metadata.
func seedMP3FromID3v1(parsed *parsedMP3, filePath string) {
	if parsed.origTagSize != 0 || !parsed.hasID3v1 {
		return
	}
	t, a, al, y, g, ok := readID3v1Fallback(filePath)
	if !ok {
		return
	}
	if t != "" {
		parsed.setTextFrame("TIT2", t)
	}
	if a != "" {
		parsed.setTextFrame("TPE1", a)
	}
	if al != "" {
		parsed.setTextFrame("TALB", al)
	}
	if y != "" {
		parsed.setTextFrame(parsed.yearFrameID(), y)
	}
	if g != "" {
		parsed.setTextFrame("TCON", g)
	}
}

func mp3ReadTag(filePath string) (TagInfo, error) {
	parsed, err := openMP3Tag(filePath)
	if errors.Is(err, errMP3UseTaglib) {
		return taglibReadTag(filePath, FormatMP3, ".mp3")
	}
	if err != nil {
		return TagInfo{}, err
	}

	info := TagInfo{
		FilePath: filePath,
		Title:    parsed.getText("TIT2"),
		Artist:   parsed.getText("TPE1"),
		Album:    parsed.getText("TALB"),
		Year:     parsed.getYear(),
		Genre:    parsed.getText("TCON"),
		HasCover: selectFrontMP3Picture(parsed.pictures) >= 0,
	}

	// Fall back to legacy ID3v1 when no ID3v2 header exists at all.
	if parsed.origTagSize == 0 && parsed.hasID3v1 {
		if t, a, al, y, g, ok := readID3v1Fallback(filePath); ok {
			info.Title = t
			info.Artist = a
			info.Album = al
			info.Year = y
			info.Genre = g
		}
	}
	return info, nil
}

func mp3ReplaceBasicTags(filePath, title, artist, album, year, genre string) error {
	parsed, err := openMP3Tag(filePath)
	if errors.Is(err, errMP3UseTaglib) {
		return taglibReplaceBasicTags(filePath, FormatMP3, ".mp3", title, artist, album, year, genre)
	}
	if err != nil {
		return err
	}

	curTitle := parsed.getText("TIT2")
	curArtist := parsed.getText("TPE1")
	curAlbum := parsed.getText("TALB")
	curYear := parsed.getYear()
	curGenre := parsed.getText("TCON")

	if parsed.origTagSize == 0 && parsed.hasID3v1 {
		if t, a, al, y, g, ok := readID3v1Fallback(filePath); ok {
			curTitle, curArtist, curAlbum, curYear, curGenre = t, a, al, y, g
		}
	}

	strayYearFrame := (parsed.version == 4 && parsed.hasFrame("TYER")) ||
		(parsed.version == 3 && parsed.hasFrame("TDRC"))
	if curTitle == title && curArtist == artist && curAlbum == album &&
		curYear == year && curGenre == genre && !strayYearFrame {
		return nil // skip no-op rewrite
	}

	parsed.setTextFrame("TIT2", title)
	parsed.setTextFrame("TPE1", artist)
	parsed.setTextFrame("TALB", album)
	parsed.deleteFrames("TYER")
	parsed.deleteFrames("TDRC")
	parsed.setTextFrame(parsed.yearFrameID(), year)
	parsed.setTextFrame("TCON", genre)

	tagBytes, err := parsed.serialize()
	if err != nil {
		return err
	}
	stripV1 := len(tagBytes) == 0 && parsed.hasID3v1
	return saveMP3TagAtomic(filePath, tagBytes, parsed.origTagSize, stripV1)
}

func mp3WriteBPMKey(filePath, bpm, key string) error {
	bpm = strings.TrimSpace(bpm)
	normKey := normalizeInitialKey(key)
	if bpm == "" && normKey == "" {
		return nil
	}

	parsed, err := openMP3Tag(filePath)
	if errors.Is(err, errMP3UseTaglib) {
		return taglibWriteBPMKey(filePath, FormatMP3, ".mp3", bpm, normKey)
	}
	if err != nil {
		return err
	}

	changed := false
	if bpm != "" && parsed.getText("TBPM") != bpm {
		changed = true
	}
	if normKey != "" && parsed.getText("TKEY") != normKey {
		changed = true
	}
	if !changed {
		return nil // skip no-op rewrite
	}

	// Preserve legacy ID3v1 fields if this creates the first ID3v2 header on the file.
	seedMP3FromID3v1(parsed, filePath)

	if bpm != "" {
		parsed.setTextFrame("TBPM", bpm)
	}
	if normKey != "" {
		parsed.setTextFrame("TKEY", normKey)
	}

	tagBytes, err := parsed.serialize()
	if err != nil {
		return err
	}
	return saveMP3TagAtomic(filePath, tagBytes, parsed.origTagSize, false)
}

func selectFrontMP3Picture(pics []mp3Picture) int {
	fallback := -1
	for i, p := range pics {
		if len(p.Picture) == 0 {
			continue
		}
		if p.PictureType == ptFrontCover {
			return i
		}
		if fallback < 0 {
			fallback = i
		}
	}
	return fallback
}

func mp3GetCover(filePath string) ([]byte, string, error) {
	parsed, err := openMP3Tag(filePath)
	if errors.Is(err, errMP3UseTaglib) {
		return taglibGetCover(filePath, FormatMP3, ".mp3")
	}
	if err != nil {
		return nil, "", err
	}
	idx := selectFrontMP3Picture(parsed.pictures)
	if idx < 0 {
		return nil, "", nil
	}
	return parsed.pictures[idx].Picture, parsed.pictures[idx].MimeType, nil
}

func mp3SetCover(filePath string, imgData []byte, mime string) error {
	parsed, err := openMP3Tag(filePath)
	if errors.Is(err, errMP3UseTaglib) {
		return taglibSetCover(filePath, FormatMP3, ".mp3", imgData, mime)
	}
	if err != nil {
		return err
	}

	// Preserve legacy ID3v1 fields if this creates the first ID3v2 header on the file.
	seedMP3FromID3v1(parsed, filePath)

	newPic := mp3Picture{
		MimeType:    mime,
		PictureType: ptFrontCover,
		Description: "Cover",
		Picture:     imgData,
	}
	newBody := encodeAPICBody(parsed.version, newPic)

	// Map existing APIC frame indices so we replace front covers in-place while
	// keeping every secondary APIC frame (Back Cover, Leaflet, etc.) untouched verbatim.
	frontIdxs := make(map[int]bool)
	firstFrontIdx := -1
	for _, pic := range parsed.pictures {
		if pic.PictureType == ptFrontCover {
			frontIdxs[pic.FrameIdx] = true
			if firstFrontIdx < 0 {
				firstFrontIdx = pic.FrameIdx
			}
		}
	}

	if firstFrontIdx >= 0 {
		out := make([]rawID3Frame, 0, len(parsed.frames))
		for i, fr := range parsed.frames {
			if i == firstFrontIdx {
				out = append(out, rawID3Frame{ID: "APIC", Flags: fr.Flags, Body: newBody})
				continue
			}
			if frontIdxs[i] {
				continue // drop duplicate front covers
			}
			out = append(out, fr)
		}
		parsed.frames = out
	} else {
		parsed.frames = append(parsed.frames, rawID3Frame{ID: "APIC", Flags: 0, Body: newBody})
	}

	tagBytes, err := parsed.serialize()
	if err != nil {
		return err
	}
	return saveMP3TagAtomic(filePath, tagBytes, parsed.origTagSize, false)
}

func mp3ClearCover(filePath string) error {
	parsed, err := openMP3Tag(filePath)
	if errors.Is(err, errMP3UseTaglib) {
		return taglibClearCover(filePath, FormatMP3, ".mp3")
	}
	if err != nil {
		return err
	}
	if !parsed.hasFrame("APIC") {
		return nil // skip no-op rewrite
	}
	parsed.deleteFrames("APIC")
	tagBytes, err := parsed.serialize()
	if err != nil {
		return err
	}
	return saveMP3TagAtomic(filePath, tagBytes, parsed.origTagSize, false)
}

func mp3ClearAllTags(filePath string) error {
	parsed, err := openMP3Tag(filePath)
	if errors.Is(err, errMP3UseTaglib) {
		if err := taglibClearAllTags(filePath, FormatMP3, ".mp3"); err != nil {
			return err
		}
		// Ensure any trailing 128-byte ID3v1 tag is also stripped if TagLib left one.
		return stripTrailingID3v1IfPresent(filePath)
	}
	if err != nil {
		return err
	}
	if parsed.origTagSize == 0 && len(parsed.frames) == 0 && !parsed.hasID3v1 {
		return nil // skip no-op rewrite
	}
	return saveMP3TagAtomic(filePath, nil, parsed.origTagSize, true)
}

func stripTrailingID3v1IfPresent(filePath string) error {
	f, err := os.Open(filePath)
	if err != nil {
		return err
	}
	info, err := f.Stat()
	if err != nil {
		_ = f.Close()
		return err
	}
	hasV1 := hasID3v1At(f, info.Size(), 0)
	_ = f.Close()
	if !hasV1 {
		return nil
	}
	return saveMP3TagAtomic(filePath, nil, 0, true)
}

func mp3CompressCover(filePath string, maxBytes int64) (CompressCoverResult, error) {
	parsed, err := openMP3Tag(filePath)
	if errors.Is(err, errMP3UseTaglib) {
		return taglibCompressCover(filePath, FormatMP3, ".mp3", maxBytes)
	}
	if err != nil {
		return CompressCoverResult{}, fmt.Errorf("open %s: %w", filePath, err)
	}

	idx := selectFrontMP3Picture(parsed.pictures)
	if idx < 0 {
		return CompressCoverResult{Skipped: true}, nil
	}

	target := parsed.pictures[idx]
	origSize := int64(len(target.Picture))
	if origSize <= maxBytes {
		return CompressCoverResult{Skipped: true, OriginalSize: origSize}, nil
	}

	compressed, err := compressCoverBytes(target.Picture, maxBytes, filePath)
	if err != nil {
		return CompressCoverResult{}, err
	}

	// Replace ONLY the target APIC frame while preserving its original Flags,
	// PictureType, Description, and all secondary APIC frames & other frames verbatim.
	replacedPic := mp3Picture{
		Flags:       target.Flags,
		MimeType:    "image/jpeg",
		PictureType: target.PictureType,
		Description: target.Description,
		Picture:     compressed,
	}
	parsed.frames[target.FrameIdx] = rawID3Frame{
		ID:    "APIC",
		Flags: target.Flags,
		Body:  encodeAPICBody(parsed.version, replacedPic),
	}

	tagBytes, err := parsed.serialize()
	if err != nil {
		return CompressCoverResult{}, fmt.Errorf("serialize %s: %w", filePath, err)
	}
	if err := saveMP3TagAtomic(filePath, tagBytes, parsed.origTagSize, false); err != nil {
		return CompressCoverResult{}, fmt.Errorf("save %s: %w", filePath, err)
	}

	return CompressCoverResult{
		OriginalSize: origSize,
		FinalSize:    int64(len(compressed)),
	}, nil
}

// Standard ID3v1 genre table (indices 0..147).
var id3v1Genres = [...]string{
	"Blues", "Classic Rock", "Country", "Dance", "Disco", "Funk", "Grunge", "Hip-Hop",
	"Jazz", "Metal", "New Age", "Oldies", "Other", "Pop", "R&B", "Rap",
	"Reggae", "Rock", "Techno", "Industrial", "Alternative", "Ska", "Death Metal", "Pranks",
	"Soundtrack", "Euro-Techno", "Ambient", "Trip-Hop", "Vocal", "Jazz+Funk", "Fusion", "Trance",
	"Classical", "Instrumental", "Acid", "House", "Game", "Sound Clip", "Gospel", "Noise",
	"AlternRock", "Bass", "Soul", "Punk", "Space", "Meditative", "Instrumental Pop", "Instrumental Rock",
	"Ethnic", "Gothic", "Darkwave", "Techno-Industrial", "Electronic", "Pop-Folk", "Eurodance", "Dream",
	"Southern Rock", "Comedy", "Cult", "Gangsta", "Top 40", "Christian Rap", "Pop/Funk", "Jungle",
	"Native American", "Cabaret", "New Wave", "Psychadelic", "Rave", "Showtunes", "Trailer", "Lo-Fi",
	"Tribal", "Acid Punk", "Acid Jazz", "Polka", "Retro", "Musical", "Rock & Roll", "Hard Rock",
	"Folk", "Folk-Rock", "National Folk", "Swing", "Fast Fusion", "Bebob", "Latin", "Revival",
	"Celtic", "Bluegrass", "Avantgarde", "Gothic Rock", "Progressive Rock", "Psychedelic Rock", "Symphonic Rock", "Slow Rock",
	"Big Band", "Chorus", "Easy Listening", "Acoustic", "Humour", "Speech", "Chanson", "Opera",
	"Chamber Music", "Sonata", "Symphony", "Booty Bass", "Primus", "Porn Groove", "Satire", "Slow Jam",
	"Club", "Tango", "Samba", "Folklore", "Ballad", "Power Ballad", "Rhythmic Soul", "Freestyle",
	"Duet", "Punk Rock", "Drum Solo", "Acapella", "Euro-House", "Dance Hall", "Goa", "Drum & Bass",
	"Club-House", "Hardcore", "Terror", "Indie", "BritPop", "Negerpunk", "Polsk Punk", "Beat",
	"Christian Gangsta Rap", "Heavy Metal", "Black Metal", "Crossover", "Contemporary Christian", "Christian Rock", "Merengue", "Salsa",
	"Thrash Metal", "Anime", "JPop", "Synthpop",
}
