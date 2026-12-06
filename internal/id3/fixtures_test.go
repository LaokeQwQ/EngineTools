package id3

import (
	"bytes"
	"encoding/binary"
	"hash/crc32"
	"image"
	"image/color"
	"image/gif"
	"image/jpeg"
	"image/png"
	"math/rand/v2"
	"testing"

	"github.com/bogem/id3v2/v2"
)

// makeMPEGFrames returns n minimal valid MPEG-1 Layer III 128kbps 44.1kHz frames (417 bytes each).
func makeMPEGFrames(n int) []byte {
	const frameSize = 417
	out := make([]byte, n*frameSize)
	for i := range n {
		off := i * frameSize
		out[off+0] = 0xFF
		out[off+1] = 0xFB // MPEG1, Layer III, no CRC
		out[off+2] = 0x90 // 128 kbps, 44100 Hz, no padding
		out[off+3] = 0x00
	}
	return out
}

func makeRawMP3() []byte {
	return makeMPEGFrames(2)
}

func makeID3v1MP3(title, artist, album, year string, genre byte) []byte {
	out := makeMPEGFrames(2)
	v1 := make([]byte, 128)
	copy(v1[0:3], "TAG")
	copy(v1[3:33], title)
	copy(v1[33:63], artist)
	copy(v1[63:93], album)
	copy(v1[93:97], year)
	v1[127] = genre
	return append(out, v1...)
}

func makeMP3WithID3v23(t *testing.T, title, artist, album, year, genre string, extraFrames []rawID3Frame) []byte {
	t.Helper()
	p := &parsedMP3{version: 3}
	if title != "" {
		p.setTextFrame("TIT2", title)
	}
	if artist != "" {
		p.setTextFrame("TPE1", artist)
	}
	if album != "" {
		p.setTextFrame("TALB", album)
	}
	if year != "" {
		p.setTextFrame("TYER", year)
	}
	if genre != "" {
		p.setTextFrame("TCON", genre)
	}
	p.frames = append(p.frames, extraFrames...)
	tagBytes, err := p.serialize()
	if err != nil {
		t.Fatalf("serialize ID3v2.3 tag: %v", err)
	}
	return append(tagBytes, makeMPEGFrames(2)...)
}

func makeMP3WithID3v24(t *testing.T, title, artist, album, year, genre string) []byte {
	t.Helper()
	tag := id3v2.NewEmptyTag()
	tag.SetVersion(4)
	if title != "" {
		tag.AddTextFrame(tag.CommonID("Title"), id3v2.EncodingUTF8, title)
	}
	if artist != "" {
		tag.AddTextFrame(tag.CommonID("Artist"), id3v2.EncodingUTF8, artist)
	}
	if album != "" {
		tag.AddTextFrame(tag.CommonID("Album/Movie/Show title"), id3v2.EncodingUTF8, album)
	}
	if year != "" {
		tag.AddTextFrame(tag.CommonID("Year"), id3v2.EncodingUTF8, year)
	}
	if genre != "" {
		tag.AddTextFrame(tag.CommonID("Content type"), id3v2.EncodingUTF8, genre)
	}
	var buf bytes.Buffer
	if _, err := tag.WriteTo(&buf); err != nil {
		t.Fatalf("write ID3v2.4 tag: %v", err)
	}
	buf.Write(makeMPEGFrames(2))
	return buf.Bytes()
}

// makeMP3WithID3v22 constructs a legacy ID3v2.2 MP3 (3-char frame IDs TT2, TP1).
func makeMP3WithID3v22(title, artist string) []byte {
	var frames bytes.Buffer
	writeV22Frame := func(id, text string) {
		body := append([]byte{0x00}, []byte(text)...)
		frames.WriteString(id)
		sz := len(body)
		frames.Write([]byte{byte(sz >> 16), byte(sz >> 8), byte(sz)})
		frames.Write(body)
	}
	if title != "" {
		writeV22Frame("TT2", title)
	}
	if artist != "" {
		writeV22Frame("TP1", artist)
	}

	sz := frames.Len()
	var out bytes.Buffer
	out.WriteString("ID3")
	out.Write([]byte{2, 0, 0}) // v2.2.0
	out.Write([]byte{
		byte((sz >> 21) & 0x7F),
		byte((sz >> 14) & 0x7F),
		byte((sz >> 7) & 0x7F),
		byte(sz & 0x7F),
	})
	out.Write(frames.Bytes())
	out.Write(makeMPEGFrames(2))
	return out.Bytes()
}

// makeMinimalWAV returns a valid synthetic PCM WAV file.
func makeMinimalWAV() []byte {
	var fmtChunk bytes.Buffer
	fmtChunk.WriteString("fmt ")
	_ = binary.Write(&fmtChunk, binary.LittleEndian, uint32(16))
	_ = binary.Write(&fmtChunk, binary.LittleEndian, uint16(1))     // PCM
	_ = binary.Write(&fmtChunk, binary.LittleEndian, uint16(1))     // mono
	_ = binary.Write(&fmtChunk, binary.LittleEndian, uint32(44100)) // sample rate
	_ = binary.Write(&fmtChunk, binary.LittleEndian, uint32(88200)) // byte rate
	_ = binary.Write(&fmtChunk, binary.LittleEndian, uint16(2))     // block align
	_ = binary.Write(&fmtChunk, binary.LittleEndian, uint16(16))    // bits per sample

	var dataChunk bytes.Buffer
	dataChunk.WriteString("data")
	_ = binary.Write(&dataChunk, binary.LittleEndian, uint32(16))
	dataChunk.Write(make([]byte, 16))

	var out bytes.Buffer
	out.WriteString("RIFF")
	_ = binary.Write(&out, binary.LittleEndian, uint32(4+fmtChunk.Len()+dataChunk.Len()))
	out.WriteString("WAVE")
	out.Write(fmtChunk.Bytes())
	out.Write(dataChunk.Bytes())
	return out.Bytes()
}

// makeMinimalAIFF returns a valid synthetic PCM AIFF file.
func makeMinimalAIFF() []byte {
	var comm bytes.Buffer
	comm.WriteString("COMM")
	_ = binary.Write(&comm, binary.BigEndian, uint32(18))
	_ = binary.Write(&comm, binary.BigEndian, uint16(1))  // channels
	_ = binary.Write(&comm, binary.BigEndian, uint32(4))  // sample frames
	_ = binary.Write(&comm, binary.BigEndian, uint16(16)) // sample size
	// 80-bit IEEE extended float for 44100.0 Hz
	comm.Write([]byte{0x40, 0x0E, 0xAC, 0x44, 0x00, 0x00, 0x00, 0x00, 0x00, 0x00})

	var ssnd bytes.Buffer
	ssnd.WriteString("SSND")
	_ = binary.Write(&ssnd, binary.BigEndian, uint32(16))
	_ = binary.Write(&ssnd, binary.BigEndian, uint32(0)) // offset
	_ = binary.Write(&ssnd, binary.BigEndian, uint32(0)) // blockSize
	ssnd.Write(make([]byte, 8))

	var out bytes.Buffer
	out.WriteString("FORM")
	_ = binary.Write(&out, binary.BigEndian, uint32(4+comm.Len()+ssnd.Len()))
	out.WriteString("AIFF")
	out.Write(comm.Bytes())
	out.Write(ssnd.Bytes())
	return out.Bytes()
}

// makeMinimalFLAC returns a valid synthetic FLAC file (STREAMINFO + silence frame).
func makeMinimalFLAC() []byte {
	var out bytes.Buffer
	out.WriteString("fLaC")
	// Metadata block header: last=1 (0x80), type=0 (STREAMINFO), length=34
	out.Write([]byte{0x80, 0x00, 0x00, 34})

	info := make([]byte, 34)
	binary.BigEndian.PutUint16(info[0:2], 4096) // min block size
	binary.BigEndian.PutUint16(info[2:4], 4096) // max block size
	// sampleRate=44100 (20b), channels-1=0 (3b), bps-1=15 (5b), totalSamples=4096 (36b)
	packed := (uint64(44100) << 44) | (uint64(0) << 41) | (uint64(15) << 36) | uint64(4096)
	binary.BigEndian.PutUint64(info[10:18], packed)
	out.Write(info)

	// Minimal valid FLAC constant-0 audio frame (sync 0xFFF8, 4096 samples, 44.1kHz, mono, 16-bit).
	out.Write([]byte{0xFF, 0xF8, 0xC9, 0x08, 0x00, 0xC2, 0x00, 0x00, 0x00, 0x00, 0x00})
	return out.Bytes()
}

func mp4Box(typ string, payload []byte) []byte {
	out := make([]byte, 8+len(payload))
	binary.BigEndian.PutUint32(out[0:4], uint32(len(out)))
	copy(out[4:8], typ)
	copy(out[8:], payload)
	return out
}

func mp4FullBox(typ string, version byte, flags uint32, payload []byte) []byte {
	body := make([]byte, 4+len(payload))
	body[0] = version
	body[1] = byte(flags >> 16)
	body[2] = byte(flags >> 8)
	body[3] = byte(flags)
	copy(body[4:], payload)
	return mp4Box(typ, body)
}

// makeMinimalM4A constructs a valid synthetic MP4/M4A AAC container with proper stco offset.
func makeMinimalM4A() []byte {
	ftypPayload := []byte("M4A \x00\x00\x02\x00M4A mp42isom")
	ftyp := mp4Box("ftyp", ftypPayload)

	// mvhd (version 0: 96 bytes after version+flags)
	mvhdBody := make([]byte, 96)
	binary.BigEndian.PutUint32(mvhdBody[8:12], 44100)       // timescale
	binary.BigEndian.PutUint32(mvhdBody[12:16], 44100)      // duration (1s)
	binary.BigEndian.PutUint32(mvhdBody[16:20], 0x00010000) // rate 1.0
	binary.BigEndian.PutUint16(mvhdBody[20:22], 0x0100)     // volume 1.0
	binary.BigEndian.PutUint32(mvhdBody[32:36], 0x00010000) // matrix[0]
	binary.BigEndian.PutUint32(mvhdBody[48:52], 0x00010000) // matrix[4]
	binary.BigEndian.PutUint32(mvhdBody[64:68], 0x40000000) // matrix[8]
	binary.BigEndian.PutUint32(mvhdBody[92:96], 2)          // next_track_ID
	mvhd := mp4FullBox("mvhd", 0, 0, mvhdBody)

	// tkhd (version 0: 80 bytes after version+flags)
	tkhdBody := make([]byte, 80)
	binary.BigEndian.PutUint32(tkhdBody[8:12], 1)           // track_ID
	binary.BigEndian.PutUint32(tkhdBody[16:20], 44100)      // duration
	binary.BigEndian.PutUint16(tkhdBody[32:34], 0x0100)     // volume
	binary.BigEndian.PutUint32(tkhdBody[36:40], 0x00010000) // matrix[0]
	binary.BigEndian.PutUint32(tkhdBody[52:56], 0x00010000) // matrix[4]
	binary.BigEndian.PutUint32(tkhdBody[68:72], 0x40000000) // matrix[8]
	tkhd := mp4FullBox("tkhd", 0, 3, tkhdBody)

	// mdhd (version 0: 20 bytes after version+flags)
	mdhdBody := make([]byte, 20)
	binary.BigEndian.PutUint32(mdhdBody[8:12], 44100)
	binary.BigEndian.PutUint32(mdhdBody[12:16], 44100)
	mdhd := mp4FullBox("mdhd", 0, 0, mdhdBody)

	// hdlr (soun)
	hdlrBody := make([]byte, 21)
	copy(hdlrBody[4:8], "soun")
	hdlr := mp4FullBox("hdlr", 0, 0, hdlrBody)

	// smhd
	smhd := mp4FullBox("smhd", 0, 0, make([]byte, 4))

	// dinf -> dref -> url
	urlBox := mp4FullBox("url ", 0, 1, nil)
	drefBody := make([]byte, 4+len(urlBox))
	binary.BigEndian.PutUint32(drefBody[0:4], 1)
	copy(drefBody[4:], urlBox)
	dinf := mp4Box("dinf", mp4FullBox("dref", 0, 0, drefBody))

	// esds (minimal MPEG-4 Audio AAC-LC 44.1kHz stereo descriptor)
	esdsPayload := []byte{
		0x03, 0x19, 0x00, 0x01, 0x00, // ES_Descriptor
		0x04, 0x11, 0x40, 0x15, 0x00, 0x00, 0x00, // DecoderConfigDescriptor (objectType=0x40 AAC)
		0x00, 0x01, 0xF4, 0x00, // maxBitrate 128000
		0x00, 0x01, 0xF4, 0x00, // avgBitrate 128000
		0x05, 0x02, 0x12, 0x10, // DecoderSpecificInfo (AAC-LC, 44100Hz, stereo)
		0x06, 0x01, 0x02, // SLConfigDescriptor
	}
	esds := mp4FullBox("esds", 0, 0, esdsPayload)

	// mp4a sample entry (28 bytes + esds)
	mp4aBody := make([]byte, 28+len(esds))
	binary.BigEndian.PutUint16(mp4aBody[6:8], 1)           // data_reference_index
	binary.BigEndian.PutUint16(mp4aBody[16:18], 2)         // channelcount
	binary.BigEndian.PutUint16(mp4aBody[18:20], 16)        // samplesize
	binary.BigEndian.PutUint32(mp4aBody[24:28], 44100<<16) // samplerate 16.16 fixed
	copy(mp4aBody[28:], esds)
	mp4a := mp4Box("mp4a", mp4aBody)

	stsdBody := make([]byte, 4+len(mp4a))
	binary.BigEndian.PutUint32(stsdBody[0:4], 1)
	copy(stsdBody[4:], mp4a)
	stsd := mp4FullBox("stsd", 0, 0, stsdBody)

	// stts (1 entry: count=1, delta=1024)
	sttsBody := make([]byte, 12)
	binary.BigEndian.PutUint32(sttsBody[0:4], 1)
	binary.BigEndian.PutUint32(sttsBody[4:8], 1)
	binary.BigEndian.PutUint32(sttsBody[8:12], 1024)
	stts := mp4FullBox("stts", 0, 0, sttsBody)

	// stsc (1 entry: first=1, spc=1, sdi=1)
	stscBody := make([]byte, 16)
	binary.BigEndian.PutUint32(stscBody[0:4], 1)
	binary.BigEndian.PutUint32(stscBody[4:8], 1)
	binary.BigEndian.PutUint32(stscBody[8:12], 1)
	binary.BigEndian.PutUint32(stscBody[12:16], 1)
	stsc := mp4FullBox("stsc", 0, 0, stscBody)

	// stsz (1 sample of 8 bytes)
	stszBody := make([]byte, 12)
	binary.BigEndian.PutUint32(stszBody[4:8], 1)
	binary.BigEndian.PutUint32(stszBody[8:12], 8)
	stsz := mp4FullBox("stsz", 0, 0, stszBody)

	// Build with placeholder stco first so we know exact mdat offset.
	buildMoov := func(mdatDataOffset uint32) []byte {
		stcoBody := make([]byte, 8)
		binary.BigEndian.PutUint32(stcoBody[0:4], 1)
		binary.BigEndian.PutUint32(stcoBody[4:8], mdatDataOffset)
		stco := mp4FullBox("stco", 0, 0, stcoBody)

		stbl := mp4Box("stbl", bytes.Join([][]byte{stsd, stts, stsc, stsz, stco}, nil))
		minf := mp4Box("minf", bytes.Join([][]byte{smhd, dinf, stbl}, nil))
		mdia := mp4Box("mdia", bytes.Join([][]byte{mdhd, hdlr, minf}, nil))
		trak := mp4Box("trak", bytes.Join([][]byte{tkhd, mdia}, nil))
		return mp4Box("moov", bytes.Join([][]byte{mvhd, trak}, nil))
	}

	moov0 := buildMoov(0)
	mdatOffset := uint32(len(ftyp) + len(moov0) + 8)
	moov := buildMoov(mdatOffset)
	mdat := mp4Box("mdat", make([]byte, 8))

	return bytes.Join([][]byte{ftyp, moov, mdat}, nil)
}

func oggCRC(data []byte) uint32 {
	var crc uint32
	for _, b := range data {
		crc ^= uint32(b) << 24
		for range 8 {
			if (crc & 0x80000000) != 0 {
				crc = (crc << 1) ^ 0x04C11DB7
			} else {
				crc <<= 1
			}
		}
	}
	return crc
}

func oggPage(headerType byte, granule uint64, serial, seq uint32, packet []byte) []byte {
	var segTable []byte
	rem := len(packet)
	for rem >= 255 {
		segTable = append(segTable, 255)
		rem -= 255
	}
	segTable = append(segTable, byte(rem))

	hdr := make([]byte, 27+len(segTable)+len(packet))
	copy(hdr[0:4], "OggS")
	hdr[4] = 0 // version
	hdr[5] = headerType
	binary.LittleEndian.PutUint64(hdr[6:14], granule)
	binary.LittleEndian.PutUint32(hdr[14:18], serial)
	binary.LittleEndian.PutUint32(hdr[18:22], seq)
	// CRC at [22:26] filled below
	hdr[26] = byte(len(segTable))
	copy(hdr[27:27+len(segTable)], segTable)
	copy(hdr[27+len(segTable):], packet)

	crc := oggCRC(hdr)
	binary.LittleEndian.PutUint32(hdr[22:26], crc)
	return hdr
}

// makeMinimalOGGVorbis constructs a valid synthetic Ogg Vorbis file with proper page CRCs.
func makeMinimalOGGVorbis() []byte {
	const serial = uint32(0x12345678)

	// Identification header (30 bytes)
	idPkt := make([]byte, 30)
	idPkt[0] = 1
	copy(idPkt[1:7], "vorbis")
	binary.LittleEndian.PutUint32(idPkt[7:11], 0)      // vorbis_version
	idPkt[11] = 2                                      // audio_channels
	binary.LittleEndian.PutUint32(idPkt[12:16], 44100) // audio_sample_rate
	binary.LittleEndian.PutUint32(idPkt[20:24], 128000)
	idPkt[28] = 0xB8 // blocksize_0=256 (8), blocksize_1=2048 (11)
	idPkt[29] = 0x01 // framing bit

	// Comment header
	var cmt bytes.Buffer
	cmt.WriteByte(3)
	cmt.WriteString("vorbis")
	_ = binary.Write(&cmt, binary.LittleEndian, uint32(11))
	cmt.WriteString("EngineTools")
	_ = binary.Write(&cmt, binary.LittleEndian, uint32(0)) // 0 user comments
	cmt.WriteByte(1)                                       // framing bit

	// Minimal setup header packet (TagLib preserves this page verbatim when rewriting comments).
	setupPkt := append([]byte{5}, []byte("vorbis\x00\x01")...)

	p0 := oggPage(0x02, 0, serial, 0, idPkt)        // BOS
	p1 := oggPage(0x00, 0, serial, 1, cmt.Bytes())  // Comment
	p2 := oggPage(0x04, 44100, serial, 2, setupPkt) // EOS

	return bytes.Join([][]byte{p0, p1, p2}, nil)
}

// makeMinimalOggOpus constructs a valid synthetic Ogg Opus file with proper page CRCs.
func makeMinimalOggOpus() []byte {
	const serial = uint32(0x23456789)

	// OpusHead (19 bytes)
	head := make([]byte, 19)
	copy(head[0:8], "OpusHead")
	head[8] = 1                                       // version
	head[9] = 2                                       // channels
	binary.LittleEndian.PutUint16(head[10:12], 312)   // pre-skip
	binary.LittleEndian.PutUint32(head[12:16], 48000) // input sample rate
	binary.LittleEndian.PutUint16(head[16:18], 0)     // output gain
	head[18] = 0                                      // channel mapping family

	// OpusTags
	var tags bytes.Buffer
	tags.WriteString("OpusTags")
	_ = binary.Write(&tags, binary.LittleEndian, uint32(11))
	tags.WriteString("EngineTools")
	_ = binary.Write(&tags, binary.LittleEndian, uint32(0)) // 0 comments

	p0 := oggPage(0x02, 0, serial, 0, head)
	p1 := oggPage(0x00, 0, serial, 1, tags.Bytes())
	p2 := oggPage(0x04, 48000, serial, 2, []byte{0xF8, 0xFF, 0xFE})

	return bytes.Join([][]byte{p0, p1, p2}, nil)
}

// makeMinimalOggFLAC constructs a valid synthetic Ogg FLAC (.oga) file with proper page CRCs.
func makeMinimalOggFLAC() []byte {
	const serial = uint32(0x3456789A)

	// Ogg FLAC mapping v1.0 BOS packet: 0x7F "FLAC" + ver(1,0) + headerCount(1) + "fLaC" + STREAMINFO(38B)
	var bos bytes.Buffer
	bos.Write([]byte{0x7F, 'F', 'L', 'A', 'C', 0x01, 0x00})
	_ = binary.Write(&bos, binary.BigEndian, uint16(1)) // 1 additional metadata packet (Vorbis comment)
	bos.WriteString("fLaC")
	bos.Write([]byte{0x00, 0x00, 0x00, 34}) // not-last, type=0 STREAMINFO, len=34
	info := make([]byte, 34)
	binary.BigEndian.PutUint16(info[0:2], 4096)
	binary.BigEndian.PutUint16(info[2:4], 4096)
	packed := (uint64(44100) << 44) | (uint64(0) << 41) | (uint64(15) << 36) | uint64(4096)
	binary.BigEndian.PutUint64(info[10:18], packed)
	bos.Write(info)

	// Vorbis comment metadata block (last=1, type=4)
	var vcBody bytes.Buffer
	_ = binary.Write(&vcBody, binary.LittleEndian, uint32(11))
	vcBody.WriteString("EngineTools")
	_ = binary.Write(&vcBody, binary.LittleEndian, uint32(0))
	var vcBlock bytes.Buffer
	vcBlock.WriteByte(0x84) // last=1, type=4 VORBIS_COMMENT
	vcLen := vcBody.Len()
	vcBlock.Write([]byte{byte(vcLen >> 16), byte(vcLen >> 8), byte(vcLen)})
	vcBlock.Write(vcBody.Bytes())

	// Minimal FLAC silence frame on EOS page
	audioPkt := []byte{0xFF, 0xF8, 0xC9, 0x08, 0x00, 0xC2, 0x00, 0x00, 0x00, 0x00, 0x00}

	p0 := oggPage(0x02, 0, serial, 0, bos.Bytes())
	p1 := oggPage(0x00, 0, serial, 1, vcBlock.Bytes())
	p2 := oggPage(0x04, 4096, serial, 2, audioPkt)

	return bytes.Join([][]byte{p0, p1, p2}, nil)
}

func makeOggTheora() []byte {
	pkt := append([]byte{0x80}, []byte("theora\x03\x02\x01\x00\x00\x00\x00\x00\x00\x00")...)
	return oggPage(0x02, 0, 0x55555555, 0, pkt)
}

func makeTestJPEG(t *testing.T, w, h int, c color.RGBA) []byte {
	t.Helper()
	img := image.NewRGBA(image.Rect(0, 0, w, h))
	for y := range h {
		for x := range w {
			img.SetRGBA(x, y, c)
		}
	}
	var buf bytes.Buffer
	if err := jpeg.Encode(&buf, img, &jpeg.Options{Quality: 90}); err != nil {
		t.Fatalf("encode jpeg: %v", err)
	}
	return buf.Bytes()
}

// makeHighEntropyPNG creates a noisy PNG large enough to trigger Cover Compression.
func makeHighEntropyPNG(t *testing.T, w, h int) []byte {
	t.Helper()
	rng := rand.New(rand.NewPCG(42, 99))
	img := image.NewRGBA(image.Rect(0, 0, w, h))
	for i := 0; i < len(img.Pix); i += 4 {
		img.Pix[i+0] = uint8(rng.Uint32())
		img.Pix[i+1] = uint8(rng.Uint32())
		img.Pix[i+2] = uint8(rng.Uint32())
		img.Pix[i+3] = 255
	}
	var buf bytes.Buffer
	if err := png.Encode(&buf, img); err != nil {
		t.Fatalf("encode png: %v", err)
	}
	return buf.Bytes()
}

// makeTransparentPNG creates a PNG with fully transparent corners and an opaque red center.
func makeTransparentPNG(t *testing.T, w, h int) []byte {
	t.Helper()
	rng := rand.New(rand.NewPCG(7, 13))
	img := image.NewNRGBA(image.Rect(0, 0, w, h))
	for y := range h {
		for x := range w {
			if x < w/4 && y < h/4 {
				// Fully transparent top-left quadrant (should flatten to white, not black!)
				img.SetNRGBA(x, y, color.NRGBA{R: 0, G: 0, B: 0, A: 0})
			} else {
				// Noisy opaque pixels so PNG exceeds small maxBytes threshold
				img.SetNRGBA(x, y, color.NRGBA{
					R: uint8(rng.Uint32()),
					G: uint8(rng.Uint32()),
					B: uint8(rng.Uint32()),
					A: 255,
				})
			}
		}
	}
	var buf bytes.Buffer
	if err := png.Encode(&buf, img); err != nil {
		t.Fatalf("encode transparent png: %v", err)
	}
	return buf.Bytes()
}

func makeTestGIF(t *testing.T, w, h int) []byte {
	t.Helper()
	palette := make(color.Palette, 0, 64)
	for r := 0; r < 4; r++ {
		for g := 0; g < 4; g++ {
			for b := 0; b < 4; b++ {
				palette = append(palette, color.RGBA{
					R: uint8(r * 85),
					G: uint8(g * 85),
					B: uint8(b * 85),
					A: 255,
				})
			}
		}
	}
	rng := rand.New(rand.NewPCG(101, 202))
	img := image.NewPaletted(image.Rect(0, 0, w, h), palette)
	for i := range img.Pix {
		img.Pix[i] = uint8(rng.IntN(len(palette)))
	}
	var buf bytes.Buffer
	if err := gif.Encode(&buf, img, nil); err != nil {
		t.Fatalf("encode gif: %v", err)
	}
	return buf.Bytes()
}

// makeTestBMP constructs a valid 24-bit uncompressed BMP image.
func makeTestBMP(w, h int) []byte {
	rowStride := (w*3 + 3) &^ 3
	pixelSize := rowStride * h
	fileSize := 54 + pixelSize
	out := make([]byte, fileSize)
	out[0], out[1] = 'B', 'M'
	binary.LittleEndian.PutUint32(out[2:6], uint32(fileSize))
	binary.LittleEndian.PutUint32(out[10:14], 54) // pixel data offset
	binary.LittleEndian.PutUint32(out[14:18], 40) // DIB header size
	binary.LittleEndian.PutUint32(out[18:22], uint32(w))
	binary.LittleEndian.PutUint32(out[22:26], uint32(h))
	binary.LittleEndian.PutUint16(out[26:28], 1)  // planes
	binary.LittleEndian.PutUint16(out[28:30], 24) // bpp
	binary.LittleEndian.PutUint32(out[34:38], uint32(pixelSize))

	rng := rand.New(rand.NewPCG(303, 404))
	for y := range h {
		row := out[54+y*rowStride:]
		for x := range w {
			row[x*3+0] = uint8(rng.Uint32())
			row[x*3+1] = uint8(rng.Uint32())
			row[x*3+2] = uint8(rng.Uint32())
		}
	}
	return out
}

// makeTestWebP constructs a valid 16x16 lossless VP8L WebP image
// recognized and fully decoded by both http.DetectContentType and golang.org/x/image/webp.
func makeTestWebP() []byte {
	return []byte{
		0x52, 0x49, 0x46, 0x46, 0x1e, 0x00, 0x00, 0x00,
		0x57, 0x45, 0x42, 0x50,
		0x56, 0x50, 0x38, 0x4c, 0x11, 0x00, 0x00, 0x00,
		0x2f, 0x0f, 0xc0, 0x03, 0x00, 0x07, 0x50, 0xda,
		0x32, 0x94, 0xbb, 0xff, 0x81, 0x88, 0xe8, 0x7f,
		0x00, 0x00,
	}
}

// makeDecompressionBombPNG creates a tiny PNG whose IHDR claims w x h pixels
// (e.g. 20000x20000 = 400MP), triggering DecodeConfig bomb protection without OOM.
func makeDecompressionBombPNG(w, h uint32) []byte {
	var out bytes.Buffer
	out.Write([]byte{0x89, 'P', 'N', 'G', 0x0D, 0x0A, 0x1A, 0x0A})

	writeChunk := func(typ string, data []byte) {
		_ = binary.Write(&out, binary.BigEndian, uint32(len(data)))
		out.WriteString(typ)
		out.Write(data)
		h := crc32.NewIEEE()
		_, _ = h.Write([]byte(typ))
		_, _ = h.Write(data)
		_ = binary.Write(&out, binary.BigEndian, h.Sum32())
	}

	ihdr := make([]byte, 13)
	binary.BigEndian.PutUint32(ihdr[0:4], w)
	binary.BigEndian.PutUint32(ihdr[4:8], h)
	ihdr[8] = 8 // bit depth
	ihdr[9] = 6 // RGBA
	writeChunk("IHDR", ihdr)
	writeChunk("IEND", nil)
	return out.Bytes()
}
