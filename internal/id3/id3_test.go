package id3

import (
	"bytes"
	"encoding/base64"
	"encoding/json"
	"errors"
	"image"
	"image/color"
	"image/jpeg"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/bogem/id3v2/v2"
	"go.senan.xyz/taglib"
)

func useTempBackupDir(t *testing.T) string {
	t.Helper()
	dir := t.TempDir()
	orig := backupDirFunc
	backupDirFunc = func() string { return dir }
	t.Cleanup(func() { backupDirFunc = orig })
	return dir
}

func writeFile(t *testing.T, path string, data []byte) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0755); err != nil {
		t.Fatalf("mkdir %s: %v", path, err)
	}
	if err := os.WriteFile(path, data, 0644); err != nil {
		t.Fatalf("write %s: %v", path, err)
	}
}

func assertHeaderPrefix(t *testing.T, path string, format AudioFormat) {
	t.Helper()
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("read %s: %v", path, err)
	}
	switch format {
	case FormatFLAC:
		if !bytes.HasPrefix(data, []byte("fLaC")) {
			t.Fatalf("%s: FLAC header corrupted: got %x", path, data[:min(16, len(data))])
		}
	case FormatWAV:
		if len(data) < 12 || !bytes.Equal(data[0:4], []byte("RIFF")) || !bytes.Equal(data[8:12], []byte("WAVE")) {
			t.Fatalf("%s: WAV RIFF/WAVE header corrupted: got %x", path, data[:min(16, len(data))])
		}
	case FormatAIFF:
		if len(data) < 12 || !bytes.Equal(data[0:4], []byte("FORM")) || !bytes.Equal(data[8:12], []byte("AIFF")) {
			t.Fatalf("%s: AIFF FORM/AIFF header corrupted: got %x", path, data[:min(16, len(data))])
		}
	case FormatMP4:
		if len(data) < 8 || !bytes.Equal(data[4:8], []byte("ftyp")) {
			t.Fatalf("%s: MP4 ftyp header corrupted: got %x", path, data[:min(16, len(data))])
		}
	case FormatOGG:
		if !bytes.HasPrefix(data, []byte("OggS")) {
			t.Fatalf("%s: OGG OggS header corrupted: got %x", path, data[:min(16, len(data))])
		}
	case FormatMP3:
		gotFmt, err := DetectFormat(path)
		if err != nil || gotFmt != FormatMP3 {
			t.Fatalf("%s: MP3 failed magic check after write: fmt=%q err=%v", path, gotFmt, err)
		}
	}
}

func TestDetectFormat_AllContainersAndRejectInvalid(t *testing.T) {
	dir := t.TempDir()

	validCases := []struct {
		name    string
		data    []byte
		want    AudioFormat
		wantExt string
	}{
		{"raw.mp3", makeRawMP3(), FormatMP3, ".mp3"},
		{"v23.mp3", makeMP3WithID3v23(t, "A", "B", "", "", "", nil), FormatMP3, ".mp3"},
		{"v24.mp3", makeMP3WithID3v24(t, "A", "B", "", "", ""), FormatMP3, ".mp3"},
		{"v22.mp3", makeMP3WithID3v22("Old", "Artist"), FormatMP3, ".mp3"},
		{"v1.mp3", makeID3v1MP3("OldV1", "Art", "Alb", "1999", 17), FormatMP3, ".mp3"},
		{"song.flac", makeMinimalFLAC(), FormatFLAC, ".flac"},
		{"song.wav", makeMinimalWAV(), FormatWAV, ".wav"},
		{"song.aiff", makeMinimalAIFF(), FormatAIFF, ".aiff"},
		{"song.m4a", makeMinimalM4A(), FormatMP4, ".m4a"},
		{"song.ogg", makeMinimalOGGVorbis(), FormatOGG, ".ogg"},
		{"song.opus", makeMinimalOggOpus(), FormatOGG, ".opus"},
		// Misnamed extension: WAV content inside .mp3 filename must detect as WAV!
		{"misnamed_wav.mp3", makeMinimalWAV(), FormatWAV, ".wav"},
		// Misnamed Ogg Opus stored as .ogg must detect canonical .opus!
		{"misnamed_opus.ogg", makeMinimalOggOpus(), FormatOGG, ".opus"},
	}

	for _, tc := range validCases {
		t.Run("valid_"+tc.name, func(t *testing.T) {
			p := filepath.Join(dir, tc.name)
			writeFile(t, p, tc.data)
			got, ext, err := detectFormatAndExt(p)
			if err != nil {
				t.Fatalf("detectFormatAndExt(%s) unexpected error: %v", tc.name, err)
			}
			if got != tc.want || ext != tc.wantExt {
				t.Fatalf("detectFormatAndExt(%s) = (%q, %q), want (%q, %q)", tc.name, got, ext, tc.want, tc.wantExt)
			}
		})
	}

	// Build malformed/corrupt/non-audio cases that MUST fail closed.
	corruptWAV := append([]byte("ID3\x04\x00\x00\x00\x00\x00\x00"), makeMinimalWAV()...)
	hiddenFLAC := append(append([]byte("ID3\x04\x00\x00\x00\x00\x00\x00"), make([]byte, 4096)...), makeMinimalFLAC()...)
	rawADTS := []byte{0xFF, 0xF1, 0x50, 0x80, 0x02, 0x00, 0xFC, 0x00, 0x00, 0x00, 0x00, 0x00}
	heicBytes := append(mp4Box("ftyp", []byte("heic\x00\x00\x00\x00mif1heic")), mp4Box("meta", make([]byte, 16))...)
	avifBytes := append(mp4Box("ftyp", []byte("avif\x00\x00\x00\x00mif1avif")), mp4Box("meta", make([]byte, 16))...)
	ftypOnlyMP4 := mp4Box("ftyp", []byte("M4A \x00\x00\x02\x00M4A isom"))
	wavNoFmt := append([]byte("RIFF\x14\x00\x00\x00WAVEdata\x08\x00\x00\x00"), make([]byte, 8)...)
	aiffNoComm := append([]byte("FORM\x00\x00\x00\x14AIFFSSND\x00\x00\x00\x08"), make([]byte, 8)...)
	oggNoBOS := oggPage(0x00, 0, 1, 0, []byte("\x01vorbis0123456789012345678901"))
	oggTruncPayload := makeMinimalOGGVorbis()[:35]

	invalidCases := []struct {
		name string
		data []byte
	}{
		{"text_as.mp3", []byte("this is definitely not an mp3 file")},
		{"png_as.flac", makeHighEntropyPNG(t, 16, 16)},
		{"truncated.flac", []byte("fLaC\x80\x00\x00\x02\x00\x00")},
		{"corrupt_id3_on.wav", corruptWAV},
		{"corrupt_id3_wav.mp3", corruptWAV},
		{"hidden_flac_after_4k_zeros.mp3", hiddenFLAC},
		{"id3_plus_zero_only.mp3", []byte("ID3\x04\x00\x00\x00\x00\x00\x00\x00")},
		{"id3_plus_512_zeros.mp3", append([]byte("ID3\x04\x00\x00\x00\x00\x00\x00"), make([]byte, 512)...)},
		{"raw_mpeg_4bytes.mp3", []byte{0xFF, 0xFB, 0x90, 0x00}},
		{"raw_mpeg_100bytes.mp3", append([]byte{0xFF, 0xFB, 0x90, 0x00}, make([]byte, 96)...)},
		{"raw_adts.mp3", rawADTS},
		{"empty.mp3", []byte{}},
		{"tiny.wav", []byte("RIF")},
		{"trunc12.wav", []byte("RIFF\x04\x00\x00\x00WAVE")},
		{"zero_size.wav", append([]byte("RIFF\x00\x00\x00\x00WAVE"), make([]byte, 24)...)},
		{"no_fmt.wav", wavNoFmt},
		{"trunc12.aiff", []byte("FORM\x00\x00\x00\x04AIFF")},
		{"no_comm.aiff", aiffNoComm},
		{"ftyp_only.m4a", ftypOnlyMP4},
		{"heic_as.m4a", heicBytes},
		{"avif_as.m4a", avifBytes},
		{"ogg_flac.oga", makeMinimalOggFLAC()},
		{"ogg_flac_as.ogg", makeMinimalOggFLAC()},
		{"ogg_theora.ogg", makeOggTheora()},
		{"ogg_no_bos.ogg", oggNoBOS},
		{"ogg_trunc_payload.ogg", oggTruncPayload},
		{"id3_header_only.mp3", []byte("ID3\x04\x00\x00\x00\x00\x00\x00")},
		{"bad_flac_streaminfo.flac", append([]byte("fLaC\x84\x00\x00\x22"), make([]byte, 40)...)},
		{"id3_garbage.mp3", []byte("ID3\x04\x00\x00\x00\x00\x00\x00NOT_MPEG_AUDIO_PAYLOAD_123456")},
	}

	for _, tc := range invalidCases {
		t.Run("reject_"+tc.name, func(t *testing.T) {
			p := filepath.Join(dir, tc.name)
			writeFile(t, p, tc.data)
			before, _ := os.ReadFile(p)

			if fmtGot, err := DetectFormat(p); err == nil {
				t.Fatalf("DetectFormat(%s) unexpectedly succeeded with %q", tc.name, fmtGot)
			}
			if err := WriteTag(p, "Title", "Artist", "", "", ""); !errors.Is(err, ErrUnsupportedFormat) {
				t.Fatalf("WriteTag(%s) err = %v, want ErrUnsupportedFormat", tc.name, err)
			}
			if err := WriteBPMKey(p, "128", "Am"); !errors.Is(err, ErrUnsupportedFormat) {
				t.Fatalf("WriteBPMKey(%s) err = %v, want ErrUnsupportedFormat", tc.name, err)
			}
			if _, err := GetCoverBase64(p); !errors.Is(err, ErrUnsupportedFormat) {
				t.Fatalf("GetCoverBase64(%s) err = %v, want ErrUnsupportedFormat", tc.name, err)
			}
			after, _ := os.ReadFile(p)
			if !bytes.Equal(before, after) {
				t.Fatalf("rejected file %s was mutated on disk!", tc.name)
			}
		})
	}
}

func TestAllFormats_MetadataBPMKeyCoverRoundTrip(t *testing.T) {
	dir := t.TempDir()
	coverPath := filepath.Join(dir, "cover.jpg")
	coverJPG := makeTestJPEG(t, 64, 64, color.RGBA{R: 20, G: 120, B: 220, A: 255})
	writeFile(t, coverPath, coverJPG)

	fixtures := []struct {
		name      string
		format    AudioFormat
		canonExt  string
		data      []byte
		expectBPM string
	}{
		{"mp3_v23.mp3", FormatMP3, ".mp3", makeMP3WithID3v23(t, "Init", "", "", "", "", nil), "128.50"},
		{"mp3_v24.mp3", FormatMP3, ".mp3", makeMP3WithID3v24(t, "Init", "", "", "", ""), "128.50"},
		{"mp3_v22.mp3", FormatMP3, ".mp3", makeMP3WithID3v22("Init", "OldArt"), "128.50"},
		{"mp3_raw.mp3", FormatMP3, ".mp3", makeRawMP3(), "128.50"},
		{"track.flac", FormatFLAC, ".flac", makeMinimalFLAC(), "128.50"},
		{"track.wav", FormatWAV, ".wav", makeMinimalWAV(), "128.50"},
		{"track.aiff", FormatAIFF, ".aiff", makeMinimalAIFF(), "128.50"},
		{"track.aif", FormatAIFF, ".aiff", makeMinimalAIFF(), "128.50"},
		{"track.m4a", FormatMP4, ".m4a", makeMinimalM4A(), "129"}, // MP4 tmpo rounds 128.50 -> 129
		{"track.ogg", FormatOGG, ".ogg", makeMinimalOGGVorbis(), "128.50"},
		{"track.opus", FormatOGG, ".opus", makeMinimalOggOpus(), "128.50"},
		// Misnamed Ogg Opus saved with .ogg extension: must stage as .opus and NEVER corrupt!
		{"misnamed_opus.ogg", FormatOGG, ".opus", makeMinimalOggOpus(), "128.50"},
		// Misnamed WAV stored with .mp3 extension: must still write safely as WAV RIFF!
		{"misnamed_wav.mp3", FormatWAV, ".wav", makeMinimalWAV(), "128.50"},
	}

	for _, fx := range fixtures {
		t.Run(fx.name, func(t *testing.T) {
			p := filepath.Join(dir, fx.name)
			writeFile(t, p, fx.data)

			// 1. Write CJK + Unicode basic tags
			if err := WriteTag(p, "测试曲目 テスト", "艺术家 アーティスト", "专辑名", "2026", "Electronic"); err != nil {
				t.Fatalf("WriteTag: %v", err)
			}
			assertHeaderPrefix(t, p, fx.format)

			info, err := ReadTag(p)
			if err != nil {
				t.Fatalf("ReadTag: %v", err)
			}
			if info.Title != "测试曲目 テスト" || info.Artist != "艺术家 アーティスト" ||
				info.Album != "专辑名" || info.Year != "2026" || info.Genre != "Electronic" {
				t.Fatalf("ReadTag mismatch: %+v", info)
			}
			if info.HasCover {
				t.Fatalf("expected HasCover=false before SetCover")
			}

			// 2. Write BPM & Unicode Key (B♭m -> ASCII Bbm)
			if err := WriteBPMKey(p, "128.50", "B♭m"); err != nil {
				t.Fatalf("WriteBPMKey: %v", err)
			}
			assertHeaderPrefix(t, p, fx.format)

			// Independently verify BPM/Key via TagLib (using canonical temp ext if misnamed).
			readPath, cleanup, err := taglibReadPath(p, fx.format, fx.canonExt)
			if err != nil {
				t.Fatalf("taglibReadPath: %v", err)
			}
			tTags, err := taglib.ReadTags(readPath)
			cleanup()
			if err != nil {
				t.Fatalf("taglib.ReadTags: %v", err)
			}
			if got := firstTagValue(tTags, taglib.BPM); got != fx.expectBPM {
				t.Fatalf("BPM = %q, want %q (all tags: %v)", got, fx.expectBPM, tTags)
			}
			if got := firstTagValue(tTags, taglib.InitialKey); got != "Bbm" {
				t.Fatalf("InitialKey = %q, want %q (all tags: %v)", got, "Bbm", tTags)
			}

			// 3. Set & Get Cover
			if err := SetCover(p, coverPath); err != nil {
				t.Fatalf("SetCover: %v", err)
			}
			assertHeaderPrefix(t, p, fx.format)

			info2, err := ReadTag(p)
			if err != nil || !info2.HasCover {
				t.Fatalf("expected HasCover=true after SetCover; info=%+v err=%v", info2, err)
			}
			dataURI, err := GetCoverBase64(p)
			if err != nil {
				t.Fatalf("GetCoverBase64: %v", err)
			}
			if !strings.HasPrefix(dataURI, "data:image/jpeg;base64,") {
				t.Fatalf("unexpected data URI prefix: %q", dataURI[:min(40, len(dataURI))])
			}
			decoded, err := base64.StdEncoding.DecodeString(strings.TrimPrefix(dataURI, "data:image/jpeg;base64,"))
			if err != nil || !bytes.Equal(decoded, coverJPG) {
				t.Fatalf("decoded cover mismatch (err=%v, len=%d vs %d)", err, len(decoded), len(coverJPG))
			}

			// 4. Clear empty field via WriteTag (must actually clear Album & preserve Cover/BPM)
			if err := WriteTag(p, "测试曲目 テスト", "艺术家 アーティスト", "", "2026", "Electronic"); err != nil {
				t.Fatalf("WriteTag clear Album: %v", err)
			}
			info3, err := ReadTag(p)
			if err != nil {
				t.Fatalf("ReadTag after clear Album: %v", err)
			}
			if info3.Album != "" || !info3.HasCover {
				t.Fatalf("expected Album cleared and Cover preserved, got %+v", info3)
			}

			// 5. ClearCover (must keep text tags)
			if err := ClearCover(p); err != nil {
				t.Fatalf("ClearCover: %v", err)
			}
			assertHeaderPrefix(t, p, fx.format)
			if uri, err := GetCoverBase64(p); err != nil || uri != "" {
				t.Fatalf("expected empty cover after ClearCover, got len=%d err=%v", len(uri), err)
			}
			info4, _ := ReadTag(p)
			if info4.Title != "测试曲目 テスト" {
				t.Fatalf("ClearCover unexpectedly wiped Title: %+v", info4)
			}

			// 6. Re-embed cover then ClearAllTags (must clear BOTH text and cover)
			if err := SetCover(p, coverPath); err != nil {
				t.Fatalf("re-SetCover: %v", err)
			}
			if err := ClearAllTags(p); err != nil {
				t.Fatalf("ClearAllTags: %v", err)
			}
			assertHeaderPrefix(t, p, fx.format)
			info5, err := ReadTag(p)
			if err != nil {
				t.Fatalf("ReadTag after ClearAllTags: %v", err)
			}
			if info5.Title != "" || info5.Artist != "" || info5.Album != "" ||
				info5.Year != "" || info5.Genre != "" || info5.HasCover {
				t.Fatalf("expected completely blank tags after ClearAllTags, got %+v", info5)
			}
		})
	}
}

func TestMP3_ID3v23EncodingAndSpecValidTKEY(t *testing.T) {
	dir := t.TempDir()
	p := filepath.Join(dir, "v23_cjk.mp3")
	writeFile(t, p, makeMP3WithID3v23(t, "Old", "OldArtist", "", "", "", nil))

	if err := WriteTag(p, "周杰伦 - 晴天", "周杰伦", "叶惠美", "2003", "华语流行"); err != nil {
		t.Fatalf("WriteTag ID3v2.3 CJK: %v", err)
	}
	if err := WriteBPMKey(p, "128.00", "F♯m"); err != nil {
		t.Fatalf("WriteBPMKey ID3v2.3: %v", err)
	}

	coverPath := filepath.Join(dir, "c.jpg")
	jpg := makeTestJPEG(t, 32, 32, color.RGBA{R: 100, G: 50, B: 200, A: 255})
	writeFile(t, coverPath, jpg)
	if err := SetCover(p, coverPath); err != nil {
		t.Fatalf("SetCover ID3v2.3: %v", err)
	}

	// Verify raw ID3v2 header stayed version 2.3 and NO frame uses illegal 0x03 UTF-8.
	raw, err := os.ReadFile(p)
	if err != nil {
		t.Fatalf("read raw: %v", err)
	}
	if !bytes.HasPrefix(raw, []byte{'I', 'D', '3', 3, 0}) {
		t.Fatalf("expected ID3v2.3 header preserved, got %x", raw[:10])
	}
	tagEnd := 10 + parseSynchsafe32(raw[6:10])
	pos := int64(10)
	sawTIT2, sawTKEY, sawAPIC := false, false, false
	for pos+10 <= tagEnd && raw[pos] != 0 {
		id := string(raw[pos : pos+4])
		sz := int64(raw[pos+4])<<24 | int64(raw[pos+5])<<16 | int64(raw[pos+6])<<8 | int64(raw[pos+7])
		body := raw[pos+10 : pos+10+sz]
		pos += 10 + sz

		if len(body) == 0 {
			continue
		}
		if id[0] == 'T' || id == "APIC" {
			if body[0] == 0x03 {
				t.Fatalf("ILLEGAL UTF-8 encoding (0x03) written in ID3v2.3 frame %s!", id)
			}
		}
		switch id {
		case "TIT2":
			sawTIT2 = true
			if body[0] != 0x01 || len(body) < 3 || body[1] != 0xFF || body[2] != 0xFE {
				t.Fatalf("expected UTF-16LE+BOM (0x01 FF FE) for CJK TIT2, got %x", body[:min(8, len(body))])
			}
			if (len(body)-1)%2 != 0 {
				t.Fatalf("UTF-16 TIT2 payload has odd byte count (%d): %x", len(body)-1, body)
			}
		case "TKEY":
			sawTKEY = true
			if body[0] != 0x00 {
				t.Fatalf("expected ISO-8859-1 (0x00) for TKEY, got 0x%02x", body[0])
			}
			keyBytes := bytes.TrimRight(body[1:], "\x00")
			if string(keyBytes) != "F#m" {
				t.Fatalf("TKEY = %q, want %q", string(keyBytes), "F#m")
			}
		case "APIC":
			sawAPIC = true
		}
	}
	if !sawTIT2 || !sawTKEY || !sawAPIC {
		t.Fatalf("missing expected frames: TIT2=%v TKEY=%v APIC=%v", sawTIT2, sawTKEY, sawAPIC)
	}

	// Independent strict TagLib readback must match 100% including exact JPEG bytes.
	tTags, err := taglib.ReadTags(p)
	if err != nil {
		t.Fatalf("taglib.ReadTags: %v", err)
	}
	if firstTagValue(tTags, taglib.Title) != "周杰伦 - 晴天" ||
		firstTagValue(tTags, taglib.InitialKey) != "F#m" ||
		firstTagValue(tTags, taglib.BPM) != "128.00" {
		t.Fatalf("TagLib readback mismatch: %v", tTags)
	}
	imgBytes, err := taglib.ReadImage(p)
	if err != nil || !bytes.Equal(imgBytes, jpg) {
		t.Fatalf("TagLib ID3v2.3 cover readback mismatch: err=%v len=%d vs %d", err, len(imgBytes), len(jpg))
	}
}

func TestMP3_ID3v1FallbackAndClearAllStrip(t *testing.T) {
	dir := t.TempDir()
	p := filepath.Join(dir, "id3v1.mp3")
	raw := makeID3v1MP3("Classic Track", "Retro Artist", "Retro Album", "1998", 17)
	writeFile(t, p, raw)

	info, err := ReadTag(p)
	if err != nil {
		t.Fatalf("ReadTag ID3v1: %v", err)
	}
	if info.Title != "Classic Track" || info.Artist != "Retro Artist" ||
		info.Album != "Retro Album" || info.Year != "1998" || info.Genre != "Rock" {
		t.Fatalf("ID3v1 ReadTag mismatch: %+v", info)
	}

	if err := ClearAllTags(p); err != nil {
		t.Fatalf("ClearAllTags ID3v1: %v", err)
	}
	after, err := os.ReadFile(p)
	if err != nil {
		t.Fatalf("read after clear: %v", err)
	}
	if len(after) != len(raw)-id3v1Size {
		t.Fatalf("expected 128-byte ID3v1 stripped: len=%d, want %d", len(after), len(raw)-id3v1Size)
	}
	infoAfter, err := ReadTag(p)
	if err != nil || infoAfter.Title != "" || infoAfter.Artist != "" {
		t.Fatalf("expected blank tags after ID3v1 strip: info=%+v err=%v", infoAfter, err)
	}
}

func TestAtomicRewrite_PreservesMtimeSkipsNoopAndLeavesNoTemps(t *testing.T) {
	dir := t.TempDir()
	past := time.Date(2024, 5, 10, 12, 30, 0, 0, time.UTC)

	files := []struct {
		name string
		data []byte
	}{
		{"a.mp3", makeMP3WithID3v24(t, "Same", "Art", "Alb", "2024", "House")},
		{"b.flac", makeMinimalFLAC()},
		{"c.wav", makeMinimalWAV()},
		{"d.aiff", makeMinimalAIFF()},
		{"e.m4a", makeMinimalM4A()},
		{"f.ogg", makeMinimalOGGVorbis()},
	}

	for _, f := range files {
		p := filepath.Join(dir, f.name)
		writeFile(t, p, f.data)
		if err := os.Chtimes(p, past, past); err != nil {
			t.Fatalf("chtimes: %v", err)
		}

		// Real write must preserve original mtime.
		if err := WriteTag(p, "New Title", "New Art", "New Alb", "2025", "Techno"); err != nil {
			t.Fatalf("WriteTag(%s): %v", f.name, err)
		}
		st1, _ := os.Stat(p)
		if !st1.ModTime().Equal(past) {
			t.Fatalf("%s: mtime changed from %v to %v", f.name, past, st1.ModTime())
		}

		// No-op rewrite must NOT touch the file.
		now := time.Now().Truncate(time.Second)
		_ = os.Chtimes(p, now, now)
		if err := WriteTag(p, "New Title", "New Art", "New Alb", "2025", "Techno"); err != nil {
			t.Fatalf("noop WriteTag(%s): %v", f.name, err)
		}
		if err := ClearCover(p); err != nil {
			t.Fatalf("noop ClearCover(%s): %v", f.name, err)
		}
		st2, _ := os.Stat(p)
		if !st2.ModTime().Equal(now) {
			t.Fatalf("%s: noop call unexpectedly modified mtime", f.name)
		}
	}

	// Ensure zero leftover temp files (.et-audio-* or *-id3v2).
	entries, err := os.ReadDir(dir)
	if err != nil {
		t.Fatalf("readdir: %v", err)
	}
	for _, e := range entries {
		if strings.HasPrefix(e.Name(), ".et-") || strings.HasSuffix(e.Name(), "-id3v2") {
			t.Fatalf("leftover temporary file found: %s", e.Name())
		}
	}
}

func TestCover_ValidationFormatsFallbackAndMIMEAllowlist(t *testing.T) {
	dir := t.TempDir()
	mp3Path := filepath.Join(dir, "track.mp3")
	writeFile(t, mp3Path, makeMP3WithID3v24(t, "Track", "Art", "", "", ""))

	// 1. SetCover rejects fake text disguised as .jpg
	fakeJPG := filepath.Join(dir, "fake.jpg")
	writeFile(t, fakeJPG, []byte("<html><script>alert(1)</script></html>"))
	if err := SetCover(mp3Path, fakeJPG); err == nil {
		t.Fatalf("SetCover should reject HTML disguised as .jpg")
	}

	// 2. SetCover rejects 20000x20000 decompression bomb PNG
	bombPath := filepath.Join(dir, "bomb.png")
	writeFile(t, bombPath, makeDecompressionBombPNG(20000, 20000))
	if err := SetCover(mp3Path, bombPath); err == nil {
		t.Fatalf("SetCover should reject 20000x20000 PNG decompression bomb")
	}

	// 2b. SetCover rejects files exceeding maxCoverFileSize (20 MiB) without reading into RAM
	oversizePath := filepath.Join(dir, "oversize.jpg")
	fBig, err := os.Create(oversizePath)
	if err != nil {
		t.Fatalf("create oversize file: %v", err)
	}
	if err := fBig.Truncate(maxCoverFileSize + 1); err != nil {
		_ = fBig.Close()
		t.Fatalf("truncate oversize file: %v", err)
	}
	_ = fBig.Close()
	if err := SetCover(mp3Path, oversizePath); err == nil {
		t.Fatalf("SetCover should reject files larger than 20 MiB")
	}

	// 3. SetCover accepts JPEG, PNG, GIF, BMP, WebP (even with non-image .dat extension!)
	imgCases := []struct {
		name     string
		data     []byte
		wantMIME string
	}{
		{"gif.dat", makeTestGIF(t, 24, 24), "image/gif"},
		{"bmp.dat", makeTestBMP(24, 24), "image/bmp"},
		{"webp.dat", makeTestWebP(), "image/webp"},
		{"png.dat", makeHighEntropyPNG(t, 24, 24), "image/png"},
		{"jpg.dat", makeTestJPEG(t, 24, 24, color.RGBA{R: 10, G: 20, B: 30, A: 255}), "image/jpeg"},
	}
	for _, ic := range imgCases {
		t.Run(ic.name, func(t *testing.T) {
			imgPath := filepath.Join(dir, ic.name)
			writeFile(t, imgPath, ic.data)
			if err := SetCover(mp3Path, imgPath); err != nil {
				t.Fatalf("SetCover(%s): %v", ic.name, err)
			}
			uri, err := GetCoverBase64(mp3Path)
			if err != nil {
				t.Fatalf("GetCoverBase64(%s): %v", ic.name, err)
			}
			wantPrefix := "data:" + ic.wantMIME + ";base64,"
			if !strings.HasPrefix(uri, wantPrefix) {
				t.Fatalf("GetCoverBase64(%s) prefix = %q, want %q", ic.name, uri[:min(30, len(uri))], wantPrefix)
			}
		})
	}

	// 4. GetCoverBase64 falls back to first non-front picture when multiple non-front APICs exist (LOW-6).
	backOnlyPath := filepath.Join(dir, "back_only.mp3")
	jpg1 := makeTestJPEG(t, 16, 16, color.RGBA{R: 255, G: 0, B: 0, A: 255})
	jpg2 := makeTestJPEG(t, 16, 16, color.RGBA{R: 0, G: 255, B: 0, A: 255})
	tag := id3v2.NewEmptyTag()
	tag.SetVersion(4)
	tag.AddAttachedPicture(id3v2.PictureFrame{
		Encoding: id3v2.EncodingUTF8, MimeType: "image/jpeg",
		PictureType: id3v2.PTBackCover, Description: "Back", Picture: jpg1,
	})
	tag.AddAttachedPicture(id3v2.PictureFrame{
		Encoding: id3v2.EncodingUTF8, MimeType: "image/jpeg",
		PictureType: id3v2.PTLeafletPage, Description: "Leaflet", Picture: jpg2,
	})
	var buf bytes.Buffer
	_, _ = tag.WriteTo(&buf)
	buf.Write(makeMPEGFrames(2))
	writeFile(t, backOnlyPath, buf.Bytes())

	uri, err := GetCoverBase64(backOnlyPath)
	if err != nil || !strings.HasPrefix(uri, "data:image/jpeg;base64,") {
		t.Fatalf("expected fallback cover for multi non-front APICs, got err=%v uriLen=%d", err, len(uri))
	}

	// 5. GetCoverBase64 rejects embedded SVG payload (LOW-6 MIME allowlist).
	svgMP3 := filepath.Join(dir, "svg_cover.mp3")
	tagSVG := id3v2.NewEmptyTag()
	tagSVG.SetVersion(4)
	tagSVG.AddAttachedPicture(id3v2.PictureFrame{
		Encoding: id3v2.EncodingUTF8, MimeType: "image/svg+xml",
		PictureType: id3v2.PTFrontCover, Description: "Evil",
		Picture: []byte(`<svg xmlns="http://www.w3.org/2000/svg"><script>alert(1)</script></svg>`),
	})
	var svgBuf bytes.Buffer
	_, _ = tagSVG.WriteTo(&svgBuf)
	svgBuf.Write(makeMPEGFrames(2))
	writeFile(t, svgMP3, svgBuf.Bytes())

	if _, err := GetCoverBase64(svgMP3); err == nil {
		t.Fatalf("GetCoverBase64 must reject embedded SVG payload")
	}
}

func TestCompressCover_BombMultiAPICAlphaFormats(t *testing.T) {
	dir := t.TempDir()

	// 1. Decompression bomb rejection in CompressCover (HIGH-10)
	bombMP3 := filepath.Join(dir, "bomb_cover.mp3")
	bombBytes := append(makeDecompressionBombPNG(20000, 20000), make([]byte, 8192)...)
	tagBomb := id3v2.NewEmptyTag()
	tagBomb.SetVersion(4)
	tagBomb.AddAttachedPicture(id3v2.PictureFrame{
		Encoding: id3v2.EncodingUTF8, MimeType: "image/png",
		PictureType: id3v2.PTFrontCover, Description: "Bomb", Picture: bombBytes,
	})
	var bombBuf bytes.Buffer
	_, _ = tagBomb.WriteTo(&bombBuf)
	bombBuf.Write(makeMPEGFrames(2))
	writeFile(t, bombMP3, bombBuf.Bytes())

	if _, err := CompressCover(bombMP3, 1024); err == nil {
		t.Fatalf("CompressCover must reject 20000x20000 decompression bomb")
	}

	// 2. Multi-APIC preservation + CJK Description + 0x4000 status flag + transparent PNG -> white bg on ID3v2.3 MP3!
	multiMP3 := filepath.Join(dir, "multi_v23.mp3")
	transPNG := makeTransparentPNG(t, 320, 320)
	backJPG := makeTestJPEG(t, 40, 40, color.RGBA{R: 12, G: 34, B: 56, A: 255})
	multiFrames := []rawID3Frame{
		{
			ID:    "APIC",
			Flags: 0x0000,
			Body: encodeAPICBody(3, mp3Picture{
				MimeType: "image/jpeg", PictureType: id3v2.PTBackCover,
				Description: "BackCoverDesc", Picture: backJPG,
			}),
		},
		{
			ID:    "APIC",
			Flags: 0x4000, // File Alter Preservation status flag (high byte, benign)
			Body: encodeAPICBody(3, mp3Picture{
				MimeType: "image/png", PictureType: id3v2.PTFrontCover,
				Description: "中文主封面", Picture: transPNG,
			}),
		},
	}
	writeFile(t, multiMP3, makeMP3WithID3v23(t, "Multi", "Art", "", "", "", multiFrames))

	const maxBytes = 15 * 1024
	res, err := CompressCover(multiMP3, maxBytes)
	if err != nil {
		t.Fatalf("CompressCover multi_v23: %v", err)
	}
	if res.Skipped || res.FinalSize == 0 || res.FinalSize > maxBytes || res.FinalSize >= res.OriginalSize {
		t.Fatalf("unexpected CompressCoverResult: %+v", res)
	}
	// Verify 0x4000 high-byte status flag was preserved on the compressed front APIC frame!
	reParsedMulti, err := openMP3Tag(multiMP3)
	if err != nil {
		t.Fatalf("openMP3Tag after compress: %v", err)
	}
	sawFlaggedFront := false
	for _, pic := range reParsedMulti.pictures {
		if pic.PictureType == id3v2.PTFrontCover && pic.Description == "中文主封面" && pic.Flags == 0x4000 {
			sawFlaggedFront = true
		}
	}
	if !sawFlaggedFront {
		t.Fatalf("expected 0x4000 status flag and CJK description preserved on compressed APIC: %+v", reParsedMulti.pictures)
	}

	// Verify via independent TagLib reader: BOTH pictures still exist, Back Cover byte-exact,
	// Front Cover keeps "Front Cover" + "中文主封面", and top-left pixel is WHITE (not black)!
	props, err := taglib.ReadProperties(multiMP3)
	if err != nil {
		t.Fatalf("taglib.ReadProperties: %v", err)
	}
	if len(props.Images) != 2 {
		t.Fatalf("expected 2 preserved images, got %d: %+v", len(props.Images), props.Images)
	}
	var sawBack, sawFront bool
	for i, imgDesc := range props.Images {
		rawImg, err := taglib.ReadImageOptions(multiMP3, i)
		if err != nil {
			t.Fatalf("ReadImageOptions(%d): %v", i, err)
		}
		if imgDesc.Type == "Back Cover" && imgDesc.Description == "BackCoverDesc" {
			sawBack = true
			if !bytes.Equal(rawImg, backJPG) {
				t.Fatalf("secondary Back Cover bytes were altered!")
			}
		}
		if imgDesc.Type == "Front Cover" && imgDesc.Description == "中文主封面" {
			sawFront = true
			if imgDesc.MIMEType != "image/jpeg" {
				t.Fatalf("compressed front cover MIME = %q, want image/jpeg", imgDesc.MIMEType)
			}
			decoded, err := jpeg.Decode(bytes.NewReader(rawImg))
			if err != nil {
				t.Fatalf("decode compressed JPEG: %v", err)
			}
			r, g, b, _ := decoded.At(2, 2).RGBA()
			if (r>>8) < 230 || (g>>8) < 230 || (b>>8) < 230 {
				t.Fatalf("transparent PNG corner became dark (%d,%d,%d) instead of white!", r>>8, g>>8, b>>8)
			}
		}
	}
	if !sawBack || !sawFront {
		t.Fatalf("missing expected preserved images: sawBack=%v sawFront=%v (%+v)", sawBack, sawFront, props.Images)
	}

	// 3. Compress GIF, BMP, and PNG covers across all 6 containers (including large 1600x1600 PNG
	//    to exercise Strategy 2 bilinear downscaling!).
	gifPath := filepath.Join(dir, "big.gif")
	writeFile(t, gifPath, makeTestGIF(t, 260, 260)) // ~50 KB GIF
	bmpPath := filepath.Join(dir, "big.bmp")
	writeFile(t, bmpPath, makeTestBMP(200, 200)) // ~120 KB BMP
	bigPNGPath := filepath.Join(dir, "big.png")
	writeFile(t, bigPNGPath, makeHighEntropyPNG(t, 300, 300)) // ~270 KB PNG

	containerCases := []struct {
		name     string
		format   AudioFormat
		data     []byte
		cover    string
		maxBytes int64
	}{
		{"gif_cover.mp3", FormatMP3, makeRawMP3(), gifPath, 30 * 1024},
		{"bmp_cover.flac", FormatFLAC, makeMinimalFLAC(), bmpPath, 30 * 1024},
		{"png_cover.wav", FormatWAV, makeMinimalWAV(), bigPNGPath, 40 * 1024},
		{"png_cover.aiff", FormatAIFF, makeMinimalAIFF(), bigPNGPath, 40 * 1024},
		{"png_cover.m4a", FormatMP4, makeMinimalM4A(), bigPNGPath, 40 * 1024},
		{"png_cover.ogg", FormatOGG, makeMinimalOGGVorbis(), bigPNGPath, 40 * 1024},
	}

	for _, tc := range containerCases {
		t.Run(tc.name, func(t *testing.T) {
			p := filepath.Join(dir, tc.name)
			writeFile(t, p, tc.data)
			if err := SetCover(p, tc.cover); err != nil {
				t.Fatalf("SetCover: %v", err)
			}
			// For FLAC, also add a secondary Back Cover to verify multi-picture preservation!
			if tc.format == FormatFLAC {
				if err := taglib.WriteImageOptions(p, backJPG, 1, "Back Cover", "KeepBack", "image/jpeg"); err != nil {
					t.Fatalf("append back cover: %v", err)
				}
			}
			cRes, err := CompressCover(p, tc.maxBytes)
			if err != nil {
				t.Fatalf("CompressCover: %v", err)
			}
			if cRes.Skipped || cRes.FinalSize == 0 || cRes.FinalSize > tc.maxBytes || cRes.FinalSize >= cRes.OriginalSize {
				t.Fatalf("unexpected CompressCover result: %+v", cRes)
			}
			assertHeaderPrefix(t, p, tc.format)

			// Confirm compressed cover decodes as a valid JPEG.
			uri, err := GetCoverBase64(p)
			if err != nil || !strings.HasPrefix(uri, "data:image/jpeg;base64,") {
				t.Fatalf("GetCoverBase64 after compress: err=%v prefix=%q", err, uri[:min(30, len(uri))])
			}
			if tc.format == FormatFLAC {
				pr, _ := taglib.ReadProperties(p)
				if len(pr.Images) != 2 || pr.Images[1].Description != "KeepBack" {
					t.Fatalf("FLAC secondary cover lost during CompressCover: %+v", pr.Images)
				}
			}
		})
	}

	// 4. Verify Strategy 2 high-quality bilinear downscaling (1300x1300 -> <= 1200px)
	t.Run("bilinear_downscale_1300", func(t *testing.T) {
		img := image.NewRGBA(image.Rect(0, 0, 1300, 1300))
		for y := range 1300 {
			for x := range 1300 {
				v := uint8(((x * 13) ^ (y * 17)) & 0xFF)
				img.SetRGBA(x, y, color.RGBA{R: v, G: uint8(x ^ y), B: uint8((x + y) * 7), A: 255})
			}
		}
		var jbuf bytes.Buffer
		if err := jpeg.Encode(&jbuf, img, &jpeg.Options{Quality: 95}); err != nil {
			t.Fatalf("encode 1300 jpg: %v", err)
		}
		imgPath := filepath.Join(dir, "1300.jpg")
		writeFile(t, imgPath, jbuf.Bytes())
		p := filepath.Join(dir, "downscale.mp3")
		writeFile(t, p, makeRawMP3())
		if err := SetCover(p, imgPath); err != nil {
			t.Fatalf("SetCover 1300: %v", err)
		}
		// Force Strategy 2 downscaling below 1300x1300
		cRes, err := CompressCover(p, 80*1024)
		if err != nil {
			t.Fatalf("CompressCover 1300: %v", err)
		}
		if cRes.Skipped || cRes.FinalSize > 80*1024 {
			t.Fatalf("unexpected downscale result: %+v", cRes)
		}
		rawImg, _, err := mp3GetCover(p)
		if err != nil {
			t.Fatalf("mp3GetCover: %v", err)
		}
		cfg, _, err := image.DecodeConfig(bytes.NewReader(rawImg))
		if err != nil {
			t.Fatalf("DecodeConfig: %v", err)
		}
		if cfg.Width > 1200 || cfg.Height > 1200 {
			t.Fatalf("expected downscaled cover <= 1200px, got %dx%d", cfg.Width, cfg.Height)
		}
	})

	// 5. Verify WebP image decoding works end-to-end in compressCoverBytes
	t.Run("webp_compress_decode", func(t *testing.T) {
		out, err := compressCoverBytes(makeTestWebP(), 4096, "webp.mp3")
		if err != nil {
			t.Fatalf("compressCoverBytes(webp): %v", err)
		}
		if _, err := jpeg.Decode(bytes.NewReader(out)); err != nil {
			t.Fatalf("decoded webp compression output is not valid JPEG: %v", err)
		}
	})
}

func TestListAudioFiles(t *testing.T) {
	dir := t.TempDir()
	wanted := []string{"a.mp3", "b.FLAC", "c.wav", "d.aiff", "e.aif", "f.m4a", "g.MP4", "h.ogg"}
	ignored := []string{"notes.txt", "cover.jpg", "db.sqlite"}

	for _, name := range append(wanted, ignored...) {
		writeFile(t, filepath.Join(dir, name), []byte("x"))
	}
	_ = os.Mkdir(filepath.Join(dir, "subdir.mp3"), 0755)

	got, err := ListAudioFiles(dir)
	if err != nil {
		t.Fatalf("ListAudioFiles: %v", err)
	}
	if len(got) != len(wanted) {
		t.Fatalf("ListAudioFiles returned %d files (%v), want %d", len(got), got, len(wanted))
	}
}

func TestAntiPiracy_LosslessV1PreservesCoversBPMKeyAndSeratoGEOB(t *testing.T) {
	useTempBackupDir(t)
	musicDir := t.TempDir()

	coverPath := filepath.Join(t.TempDir(), "art.jpg")
	coverJPG := makeTestJPEG(t, 32, 32, color.RGBA{R: 50, G: 180, B: 90, A: 255})
	writeFile(t, coverPath, coverJPG)

	// MP3 v2.3 with Serato GEOB custom binary frame + Cover + BPM + Key
	seratoGEOBPayload := []byte("\x00application/octet-stream\x00Serato BeatGrid\x00\x01\x00\x00\x00\x01")
	mp3Path := filepath.Join(musicDir, "01_serato.mp3")
	writeFile(t, mp3Path, makeMP3WithID3v23(t, "Track MP3", "DJ Alpha", "Album 1", "2025", "House", []rawID3Frame{
		{ID: "GEOB", Flags: 0, Body: seratoGEOBPayload},
	}))
	if err := WriteBPMKey(mp3Path, "126.00", "Am"); err != nil {
		t.Fatalf("mp3 WriteBPMKey: %v", err)
	}
	if err := SetCover(mp3Path, coverPath); err != nil {
		t.Fatalf("mp3 SetCover: %v", err)
	}

	// FLAC + WAV + AIFF + M4A + OGG in the same folder!
	otherFormats := []struct {
		name   string
		format AudioFormat
		data   []byte
		title  string
		artist string
	}{
		{"02_track.flac", FormatFLAC, makeMinimalFLAC(), "FLAC 曲目", "FLAC Artist"},
		{"03_track.wav", FormatWAV, makeMinimalWAV(), "WAV Track", "WAV Artist"},
		{"04_track.aiff", FormatAIFF, makeMinimalAIFF(), "AIFF Track", "AIFF Artist"},
		{"05_track.m4a", FormatMP4, makeMinimalM4A(), "M4A Track", "M4A Artist"},
		{"06_track.ogg", FormatOGG, makeMinimalOGGVorbis(), "OGG Track", "OGG Artist"},
	}
	for _, f := range otherFormats {
		p := filepath.Join(musicDir, f.name)
		writeFile(t, p, f.data)
		if err := WriteTag(p, f.title, f.artist, "SharedAlbum", "2026", "Electronic"); err != nil {
			t.Fatalf("WriteTag %s: %v", f.name, err)
		}
		if err := WriteBPMKey(p, "128", "Cm"); err != nil {
			t.Fatalf("WriteBPMKey %s: %v", f.name, err)
		}
		if err := SetCover(p, coverPath); err != nil {
			t.Fatalf("SetCover %s: %v", f.name, err)
		}
	}

	// Add a corrupt .mp3 file that ReadTag fails on — must NOT be modified!
	corruptPath := filepath.Join(musicDir, "99_corrupt.mp3")
	corruptOriginal := []byte("NOT A VALID AUDIO FILE DO NOT TOUCH")
	writeFile(t, corruptPath, corruptOriginal)

	count, err := AntiPiracyV1(musicDir)
	if err != nil {
		t.Fatalf("AntiPiracyV1: %v", err)
	}
	if count != 6 {
		t.Fatalf("AntiPiracyV1 count = %d, want 6", count)
	}
	if !HasAntiPiracyBackup(musicDir) {
		t.Fatalf("expected HasAntiPiracyBackup=true")
	}

	// Double-run V1 or V2 MUST be refused with ErrBackupExists!
	if _, err := AntiPiracyV1(musicDir); !errors.Is(err, ErrBackupExists) {
		t.Fatalf("second AntiPiracyV1 err = %v, want ErrBackupExists", err)
	}
	if _, err := AntiPiracyV2(musicDir); !errors.Is(err, ErrBackupExists) {
		t.Fatalf("AntiPiracyV2 while V1 backup active err = %v, want ErrBackupExists", err)
	}

	// Corrupt file must be completely untouched.
	if got, _ := os.ReadFile(corruptPath); !bytes.Equal(got, corruptOriginal) {
		t.Fatalf("unbacked-up corrupt file was modified by V1!")
	}

	// Verify MP3 basic tags cleared while Cover, BPM, Key, AND Serato GEOB survived!
	mp3Info, err := ReadTag(mp3Path)
	if err != nil {
		t.Fatalf("ReadTag mp3 after V1: %v", err)
	}
	if mp3Info.Title != "" || mp3Info.Artist != "" || mp3Info.Album != "" || mp3Info.Year != "" || mp3Info.Genre != "" {
		t.Fatalf("MP3 basic tags not cleared by V1: %+v", mp3Info)
	}
	if !mp3Info.HasCover {
		t.Fatalf("V1 destroyed MP3 cover art!")
	}
	parsed, err := openMP3Tag(mp3Path)
	if err != nil {
		t.Fatalf("openMP3Tag: %v", err)
	}
	if parsed.getText("TBPM") != "126.00" || parsed.getText("TKEY") != "Am" {
		t.Fatalf("V1 destroyed MP3 BPM/Key: bpm=%q key=%q", parsed.getText("TBPM"), parsed.getText("TKEY"))
	}
	var geobBody []byte
	for _, fr := range parsed.frames {
		if fr.ID == "GEOB" {
			geobBody = fr.Body
			break
		}
	}
	if !bytes.Equal(geobBody, seratoGEOBPayload) {
		t.Fatalf("Serato GEOB frame destroyed or corrupted after V1: got %x", geobBody)
	}

	// Verify all non-MP3 containers stayed valid, cleared basic tags, and preserved Cover/BPM/Key!
	for _, f := range otherFormats {
		p := filepath.Join(musicDir, f.name)
		assertHeaderPrefix(t, p, f.format)
		info, err := ReadTag(p)
		if err != nil {
			t.Fatalf("ReadTag %s after V1: %v", f.name, err)
		}
		if info.Title != "" || info.Artist != "" || !info.HasCover {
			t.Fatalf("%s after V1 unexpected state: %+v", f.name, info)
		}
		tTags, _ := taglib.ReadTags(p)
		if firstTagValue(tTags, taglib.BPM) != "128" || firstTagValue(tTags, taglib.InitialKey) != "Cm" {
			t.Fatalf("%s lost BPM/Key in V1: %v", f.name, tTags)
		}
	}

	// Restore everything and verify 100% lossless restoration + backup cleanup.
	restored, err := AntiPiracyRestore(musicDir)
	if err != nil {
		t.Fatalf("AntiPiracyRestore: %v", err)
	}
	if restored != 6 {
		t.Fatalf("restored = %d, want 6", restored)
	}
	if HasAntiPiracyBackup(musicDir) {
		t.Fatalf("expected backup removed after 100%% successful restore")
	}

	mp3Restored, _ := ReadTag(mp3Path)
	if mp3Restored.Title != "Track MP3" || mp3Restored.Artist != "DJ Alpha" || !mp3Restored.HasCover {
		t.Fatalf("MP3 restore mismatch: %+v", mp3Restored)
	}
	for _, f := range otherFormats {
		p := filepath.Join(musicDir, f.name)
		info, _ := ReadTag(p)
		if info.Title != f.title || info.Artist != f.artist || info.Album != "SharedAlbum" || !info.HasCover {
			t.Fatalf("%s restore mismatch: %+v", f.name, info)
		}
	}
}

func TestAntiPiracyV2_SattoloDerangementEmptyFieldsAndMisalignment(t *testing.T) {
	useTempBackupDir(t)

	// 1. V2 must reject < 2 valid audio files without creating a backup.
	singleDir := t.TempDir()
	oneFile := filepath.Join(singleDir, "only.mp3")
	writeFile(t, oneFile, makeMP3WithID3v24(t, "Solo", "One", "", "", ""))
	if _, err := AntiPiracyV2(singleDir); err == nil {
		t.Fatalf("AntiPiracyV2 must reject single file")
	}
	if HasAntiPiracyBackup(singleDir) {
		t.Fatalf("backup must not be created when V2 rejects < 2 files")
	}

	// 2. Guaranteed derangement with 2 tracks over 15 runs (old Fisher-Yates had 50% fixed-point rate!)
	//    + verifies originally-empty fields are cleared on Restore (HIGH-9)!
	//    + verifies a corrupt file in slot 0 does NOT cause index misalignment (HIGH-9)!
	for trial := range 15 {
		dir := t.TempDir()
		corrupt := filepath.Join(dir, "00_corrupt.mp3")
		writeFile(t, corrupt, []byte("GARBAGE"))

		fA := filepath.Join(dir, "01_a.mp3")
		fB := filepath.Join(dir, "02_b.flac")
		writeFile(t, fA, makeMP3WithID3v24(t, "Alpha", "ArtA", "", "2020", ""))
		writeFile(t, fB, makeMinimalFLAC())
		if err := WriteTag(fB, "Beta", "ArtB", "BetaAlbum", "", "Techno"); err != nil {
			t.Fatalf("setup flac: %v", err)
		}

		n, err := AntiPiracyV2Files([]string{corrupt, fA, fB}, "trial-"+string(rune('a'+trial)))
		if err != nil {
			t.Fatalf("trial %d V2: %v", trial, err)
		}
		if n != 2 {
			t.Fatalf("trial %d count = %d, want 2", trial, n)
		}

		// With 2 valid files, Sattolo MUST swap them every single time!
		infoA, _ := ReadTag(fA)
		infoB, _ := ReadTag(fB)
		if infoA.Title != "Beta" || infoA.Album != "BetaAlbum" || infoA.Year != "" {
			t.Fatalf("trial %d A not swapped cleanly: %+v", trial, infoA)
		}
		if infoB.Title != "Alpha" || infoB.Album != "" || infoB.Year != "2020" {
			t.Fatalf("trial %d B not swapped cleanly: %+v", trial, infoB)
		}

		// Restore must clear Album on A (back to "") and Year on B (back to "")!
		rCount, err := AntiPiracyRestoreFiles("trial-" + string(rune('a'+trial)))
		if err != nil || rCount != 2 {
			t.Fatalf("trial %d Restore: count=%d err=%v", trial, rCount, err)
		}
		restA, _ := ReadTag(fA)
		restB, _ := ReadTag(fB)
		if restA.Title != "Alpha" || restA.Album != "" || restA.Year != "2020" || restA.Genre != "" {
			t.Fatalf("trial %d A restore left stale fields: %+v", trial, restA)
		}
		if restB.Title != "Beta" || restB.Album != "BetaAlbum" || restB.Year != "" || restB.Genre != "Techno" {
			t.Fatalf("trial %d B restore left stale fields: %+v", trial, restB)
		}
	}
}

func TestAntiPiracyRestore_PartialFailureRetainsBackup(t *testing.T) {
	useTempBackupDir(t)
	dir := t.TempDir()

	f1 := filepath.Join(dir, "1.mp3")
	f2 := filepath.Join(dir, "2.wav")
	writeFile(t, f1, makeMP3WithID3v24(t, "Song One", "Artist One", "Alb1", "2021", "Pop"))
	writeFile(t, f2, makeMinimalWAV())
	if err := WriteTag(f2, "Song Two", "Artist Two", "Alb2", "2022", "House"); err != nil {
		t.Fatalf("setup wav: %v", err)
	}

	if _, err := AntiPiracyV1(dir); err != nil {
		t.Fatalf("V1: %v", err)
	}

	// Simulate f2 temporarily offline/unplugged during Restore.
	savedF2, err := os.ReadFile(f2)
	if err != nil {
		t.Fatalf("read f2: %v", err)
	}
	if err := os.Remove(f2); err != nil {
		t.Fatalf("remove f2: %v", err)
	}

	restored, err := AntiPiracyRestore(dir)
	if err == nil {
		t.Fatalf("expected error on partial restore failure, got nil")
	}
	if restored != 1 {
		t.Fatalf("expected 1 restored file, got %d", restored)
	}
	// Backup MUST NOT be deleted!
	if !HasAntiPiracyBackup(dir) {
		t.Fatalf("CRIT-6 regression: backup was deleted despite failed restore!")
	}
	// f1 must already be restored.
	info1, _ := ReadTag(f1)
	if info1.Title != "Song One" {
		t.Fatalf("f1 was not restored: %+v", info1)
	}

	// Bring f2 back online and retry Restore — must now succeed and delete backup!
	writeFile(t, f2, savedF2)
	restored2, err := AntiPiracyRestore(dir)
	if err != nil {
		t.Fatalf("second Restore failed: %v", err)
	}
	if restored2 != 1 {
		t.Fatalf("expected 1 remaining file restored on retry, got %d", restored2)
	}
	if HasAntiPiracyBackup(dir) {
		t.Fatalf("backup should be removed once all entries restore cleanly")
	}
	info2, _ := ReadTag(f2)
	if info2.Title != "Song Two" || info2.Artist != "Artist Two" {
		t.Fatalf("f2 not restored on retry: %+v", info2)
	}
}

func TestAntiPiracy_NoPathCollisionUnmountedDirAndLegacyFallback(t *testing.T) {
	backupRoot := useTempBackupDir(t)

	// 1. Two files with identical basename in different directories must NEVER collide (HIGH-3).
	dirA := t.TempDir()
	dirB := t.TempDir()
	fileA := filepath.Join(dirA, "song.mp3")
	fileB := filepath.Join(dirB, "song.mp3")
	writeFile(t, fileA, makeMP3WithID3v24(t, "Title A", "Art A", "", "", ""))
	writeFile(t, fileB, makeMP3WithID3v24(t, "Title B", "Art B", "", "", ""))

	keyA := fileA + "_ap"
	keyB := fileB + "_ap"
	if _, err := AntiPiracyV1Files([]string{fileA}, keyA); err != nil {
		t.Fatalf("V1 A: %v", err)
	}
	if _, err := AntiPiracyV1Files([]string{fileB}, keyB); err != nil {
		t.Fatalf("V1 B collided with A: %v", err)
	}
	if _, err := AntiPiracyRestoreFiles(keyA); err != nil {
		t.Fatalf("Restore A: %v", err)
	}
	if _, err := AntiPiracyRestoreFiles(keyB); err != nil {
		t.Fatalf("Restore B: %v", err)
	}
	infoA, _ := ReadTag(fileA)
	infoB, _ := ReadTag(fileB)
	if infoA.Title != "Title A" || infoB.Title != "Title B" {
		t.Fatalf("cross-directory backup collision! A=%+v B=%+v", infoA, infoB)
	}

	// 2. Unmounted/missing directory still finds its backup (no os.Stat guessing!).
	usbDir := filepath.Join(t.TempDir(), "usb_drive")
	track := filepath.Join(usbDir, "track.mp3")
	writeFile(t, track, makeMP3WithID3v24(t, "USB Track", "DJ", "", "", ""))
	if _, err := AntiPiracyV1(usbDir); err != nil {
		t.Fatalf("V1 usbDir: %v", err)
	}
	// Remove usbDir (simulating unplugged drive).
	if err := os.RemoveAll(usbDir); err != nil {
		t.Fatalf("remove usbDir: %v", err)
	}
	if !HasAntiPiracyBackup(usbDir) {
		t.Fatalf("HIGH-3 regression: HasAntiPiracyBackup returned false for unmounted directory!")
	}

	// 3. Legacy named backup compatibility (e.g., playlist_7_backup.json).
	legacyTrack := filepath.Join(t.TempDir(), "legacy.mp3")
	writeFile(t, legacyTrack, makeMP3WithID3v24(t, "", "", "", "", ""))
	legacyBD := BackupData{
		Mode:      "v1",
		Timestamp: time.Now().Format(time.RFC3339),
		Dir:       "playlist_7",
		Tags:      []TagBackup{{FilePath: legacyTrack, Title: "Legacy Title", Artist: "Legacy Artist"}},
	}
	rawLegacy, _ := json.Marshal(legacyBD)
	writeFile(t, filepath.Join(backupRoot, "playlist_7_backup.json"), rawLegacy)

	if !HasAntiPiracyBackupKey("playlist_7") {
		t.Fatalf("expected legacy playlist_7 backup to be detected")
	}
	if n, err := AntiPiracyRestoreFiles("playlist_7"); err != nil || n != 1 {
		t.Fatalf("legacy playlist_7 restore failed: n=%d err=%v", n, err)
	}
	infoLeg, _ := ReadTag(legacyTrack)
	if infoLeg.Title != "Legacy Title" || infoLeg.Artist != "Legacy Artist" {
		t.Fatalf("legacy restore mismatch: %+v", infoLeg)
	}
}

func TestNormalizeInitialKey(t *testing.T) {
	cases := map[string]string{
		"Am":       "Am",
		"C":        "C",
		"B♭m":      "Bbm",
		"F♯m":      "F#m",
		"D♭":       "Db",
		"E♭ major": "Eb",
		"G♯ minor": "G#m",
		"12A":      "12A",
		"  A♭m ":   "Abm",
		"":         "",
	}
	for in, want := range cases {
		if got := normalizeInitialKey(in); got != want {
			t.Errorf("normalizeInitialKey(%q) = %q, want %q", in, got, want)
		}
	}
}

// Verify image dimensions helper rejects invalid configs directly too.
func TestCheckImageDimensions(t *testing.T) {
	if err := checkImageDimensions(image.Config{Width: 1000, Height: 1000}); err != nil {
		t.Fatalf("unexpected error for 1000x1000: %v", err)
	}
	for _, bad := range []image.Config{
		{Width: 0, Height: 100},
		{Width: -1, Height: 100},
		{Width: 12001, Height: 100},
		{Width: 9000, Height: 9000}, // 81 MP > 64 MP
	} {
		if err := checkImageDimensions(bad); err == nil {
			t.Errorf("expected error for %+v", bad)
		}
	}
}

func TestMP3_ID3v23PreservesUTF16_TXXX_COMM_USLT_AndCleansIllegalEncodings(t *testing.T) {
	dir := t.TempDir()

	// Build spec-compliant ID3v2.3 UTF-16LE+BOM TXXX ("CUSTOM_KEY"="VAL 中文"),
	// COMM ("eng", desc="D", text="Hi 你好"), and USLT ("eng", desc="L", text="歌词内容").
	var txxxBody bytes.Buffer
	txxxBody.WriteByte(0x01)
	txxxBody.Write(encodeUTF16LEWithBOM("CUSTOM_KEY"))
	txxxBody.Write([]byte{0x00, 0x00})
	txxxBody.Write(encodeUTF16LEWithBOM("VAL 中文"))

	var commBody bytes.Buffer
	commBody.WriteByte(0x01)
	commBody.WriteString("eng")
	commBody.Write(encodeUTF16LEWithBOM("D"))
	commBody.Write([]byte{0x00, 0x00})
	commBody.Write(encodeUTF16LEWithBOM("Hi 你好"))

	var usltBody bytes.Buffer
	usltBody.WriteByte(0x01)
	usltBody.WriteString("eng")
	usltBody.Write(encodeUTF16LEWithBOM("L"))
	usltBody.Write([]byte{0x00, 0x00})
	usltBody.Write(encodeUTF16LEWithBOM("歌词内容"))

	// Also plant pre-existing illegal ID3v2.3 frames: 0x03 UTF-8 TIT2 and 0x02 UTF-16BE TPE1!
	badUTF8TIT2 := append([]byte{0x03}, []byte("IllegalUTF8 标题")...)
	badUTF16BETPE1 := []byte{0x02, 0x00, 'A', 0x00, 'r', 0x00, 't'} // UTF-16BE "Art"

	rawV23Frames := []rawID3Frame{
		{ID: "TIT2", Flags: 0, Body: badUTF8TIT2},
		{ID: "TPE1", Flags: 0, Body: badUTF16BETPE1},
		{ID: "TXXX", Flags: 0x4000, Body: txxxBody.Bytes()},
		{ID: "COMM", Flags: 0, Body: commBody.Bytes()},
		{ID: "USLT", Flags: 0, Body: usltBody.Bytes()},
	}
	// Serialize raw tag manually without sanitizing so the file starts with the illegal 0x03/0x02 frames.
	var frameBuf bytes.Buffer
	for _, fr := range rawV23Frames {
		frameBuf.WriteString(fr.ID)
		sz := uint32(len(fr.Body))
		frameBuf.Write([]byte{byte(sz >> 24), byte(sz >> 16), byte(sz >> 8), byte(sz)})
		frameBuf.Write([]byte{byte(fr.Flags >> 8), byte(fr.Flags)})
		frameBuf.Write(fr.Body)
	}
	hdr := append([]byte{'I', 'D', '3', 3, 0, 0}, appendSynchsafe32(nil, uint32(frameBuf.Len()))...)
	rawMP3 := append(append(hdr, frameBuf.Bytes()...), makeMPEGFrames(2)...)

	p := filepath.Join(dir, "v23_complex.mp3")
	writeFile(t, p, rawMP3)

	// 1. WriteBPMKey (partial write) must clean illegal 0x03/0x02 text frames AND keep TXXX/COMM/USLT verbatim!
	if err := WriteBPMKey(p, "125.00", "Am"); err != nil {
		t.Fatalf("WriteBPMKey: %v", err)
	}
	// 2. WriteTag must ALSO keep TXXX/COMM/USLT 100% byte-for-byte verbatim!
	if err := WriteTag(p, "Updated 标题", "Art", "Alb", "2026", "House"); err != nil {
		t.Fatalf("WriteTag: %v", err)
	}

	parsed, err := openMP3Tag(p)
	if err != nil {
		t.Fatalf("openMP3Tag: %v", err)
	}
	if parsed.version != 3 {
		t.Fatalf("expected ID3v2.3 preserved, got 2.%d", parsed.version)
	}
	var gotTXXX, gotCOMM, gotUSLT []byte
	var gotTXXXFlags uint16
	for _, fr := range parsed.frames {
		if len(fr.ID) == 4 && fr.ID[0] == 'T' && fr.ID != "TXXX" && len(fr.Body) > 0 {
			if fr.Body[0] == 0x02 || fr.Body[0] == 0x03 {
				t.Fatalf("stale illegal ID3v2.3 encoding 0x%02x remained in frame %s!", fr.Body[0], fr.ID)
			}
		}
		switch fr.ID {
		case "TXXX":
			gotTXXX = fr.Body
			gotTXXXFlags = fr.Flags
		case "COMM":
			gotCOMM = fr.Body
		case "USLT":
			gotUSLT = fr.Body
		}
	}
	if !bytes.Equal(gotTXXX, txxxBody.Bytes()) || gotTXXXFlags != 0x4000 {
		t.Fatalf("TXXX corrupted or flags lost: flags=0x%04x body=%x want=%x", gotTXXXFlags, gotTXXX, txxxBody.Bytes())
	}
	if !bytes.Equal(gotCOMM, commBody.Bytes()) {
		t.Fatalf("COMM corrupted: got=%x want=%x", gotCOMM, commBody.Bytes())
	}
	if !bytes.Equal(gotUSLT, usltBody.Bytes()) {
		t.Fatalf("USLT corrupted: got=%x want=%x", gotUSLT, usltBody.Bytes())
	}

	// Independently verify via TagLib C++ that TXXX, COMM, USLT, and updated basic tags all read cleanly!
	tTags, err := taglib.ReadTags(p)
	if err != nil {
		t.Fatalf("taglib.ReadTags: %v", err)
	}
	if firstTagValue(tTags, "CUSTOM_KEY") != "VAL 中文" {
		t.Fatalf("TagLib TXXX mismatch: %v", tTags)
	}
	if firstTagValue(tTags, taglib.Comment) != "Hi 你好" && firstTagValue(tTags, "COMMENT:D") != "Hi 你好" {
		t.Fatalf("TagLib COMM mismatch: %v", tTags)
	}
	if firstTagValue(tTags, taglib.Lyrics) != "歌词内容" && firstTagValue(tTags, "LYRICS:L") != "歌词内容" {
		t.Fatalf("TagLib USLT mismatch: %v", tTags)
	}
}

func TestMP3_UnsyncAndExtendedHeaderDelegation(t *testing.T) {
	dir := t.TempDir()

	// 1. ID3v2.4 with extended header flag (0x40): 6-byte minimal synchsafe extended header + TIT2("ExtTitle")
	extHdr := []byte{0x00, 0x00, 0x00, 0x06, 0x01, 0x00}
	tit2Body := append([]byte{0x03}, []byte("ExtTitle")...)
	var v24Body bytes.Buffer
	v24Body.Write(extHdr)
	v24Body.WriteString("TIT2")
	v24Body.Write(appendSynchsafe32(nil, uint32(len(tit2Body))))
	v24Body.Write([]byte{0x00, 0x00})
	v24Body.Write(tit2Body)
	v24Tag := append([]byte{'I', 'D', '3', 4, 0, 0x40}, appendSynchsafe32(nil, uint32(v24Body.Len()))...)
	v24Tag = append(v24Tag, v24Body.Bytes()...)

	extPath := filepath.Join(dir, "ext_v24.mp3")
	writeFile(t, extPath, append(v24Tag, makeMPEGFrames(2)...))

	infoExt, err := ReadTag(extPath)
	if err != nil {
		t.Fatalf("ReadTag(ext_v24): %v", err)
	}
	if infoExt.Title != "ExtTitle" {
		t.Fatalf("ReadTag(ext_v24).Title = %q, want %q", infoExt.Title, "ExtTitle")
	}
	if err := WriteBPMKey(extPath, "128", "Cm"); err != nil {
		t.Fatalf("WriteBPMKey(ext_v24): %v", err)
	}
	infoExt2, err := ReadTag(extPath)
	if err != nil || infoExt2.Title != "ExtTitle" {
		t.Fatalf("after WriteBPMKey(ext_v24): info=%+v err=%v", infoExt2, err)
	}

	// 2. ID3v2.3 with tag-level unsynchronisation flag (0x80): UTF-16LE BOM 0xFF 0xFE -> unsynced as 0xFF 0x00 0xFE!
	rawPayload := []byte{0x01, 0xFF, 0xFE, 'A', 0x00, 0x00, 0x00} // UTF-16LE "A"
	var frameRaw bytes.Buffer
	frameRaw.WriteString("TIT2")
	frameRaw.Write([]byte{0, 0, 0, byte(len(rawPayload)), 0, 0})
	frameRaw.Write(rawPayload)
	// Apply ID3v2.3 tag-level unsynchronisation: insert 0x00 after 0xFF followed by >= 0xE0 or 0x00.
	unsynced := bytes.ReplaceAll(frameRaw.Bytes(), []byte{0xFF, 0xFE}, []byte{0xFF, 0x00, 0xFE})
	v23UnsyncTag := append([]byte{'I', 'D', '3', 3, 0, 0x80}, appendSynchsafe32(nil, uint32(len(unsynced)))...)
	v23UnsyncTag = append(v23UnsyncTag, unsynced...)

	unsyncPath := filepath.Join(dir, "unsync_v23.mp3")
	writeFile(t, unsyncPath, append(v23UnsyncTag, makeMPEGFrames(2)...))

	infoU, err := ReadTag(unsyncPath)
	if err != nil {
		t.Fatalf("ReadTag(unsync_v23): %v", err)
	}
	if infoU.Title != "A" {
		t.Fatalf("ReadTag(unsync_v23).Title = %q, want %q", infoU.Title, "A")
	}
	if err := WriteBPMKey(unsyncPath, "130", "Dm"); err != nil {
		t.Fatalf("WriteBPMKey(unsync_v23): %v", err)
	}
	infoU2, err := ReadTag(unsyncPath)
	if err != nil || infoU2.Title != "A" {
		t.Fatalf("after WriteBPMKey(unsync_v23): Title=%q (want %q), err=%v", infoU2.Title, "A", err)
	}
}

func TestMP3_ID3v1PreservedOnWriteBPMKeyAndSetCover(t *testing.T) {
	dir := t.TempDir()
	coverPath := filepath.Join(dir, "c.jpg")
	writeFile(t, coverPath, makeTestJPEG(t, 24, 24, color.RGBA{R: 200, G: 100, B: 50, A: 255}))

	// 1. WriteBPMKey on ID3v1-only MP3 must preserve all 5 ID3v1 fields!
	p1 := filepath.Join(dir, "v1_bpm.mp3")
	writeFile(t, p1, makeID3v1MP3("V1 Song", "V1 Artist", "V1 Album", "2001", 17))
	if err := WriteBPMKey(p1, "124.00", "Gm"); err != nil {
		t.Fatalf("WriteBPMKey on ID3v1: %v", err)
	}
	info1, err := ReadTag(p1)
	if err != nil {
		t.Fatalf("ReadTag after WriteBPMKey: %v", err)
	}
	if info1.Title != "V1 Song" || info1.Artist != "V1 Artist" ||
		info1.Album != "V1 Album" || info1.Year != "2001" || info1.Genre != "Rock" {
		t.Fatalf("WriteBPMKey wiped/hid ID3v1 fields: %+v", info1)
	}

	// 2. SetCover on ID3v1-only MP3 must also preserve all 5 ID3v1 fields!
	p2 := filepath.Join(dir, "v1_cover.mp3")
	writeFile(t, p2, makeID3v1MP3("V1 Cover Song", "V1 Cover Artist", "V1 Cover Album", "2002", 17))
	if err := SetCover(p2, coverPath); err != nil {
		t.Fatalf("SetCover on ID3v1: %v", err)
	}
	info2, err := ReadTag(p2)
	if err != nil {
		t.Fatalf("ReadTag after SetCover: %v", err)
	}
	if !info2.HasCover || info2.Title != "V1 Cover Song" || info2.Artist != "V1 Cover Artist" ||
		info2.Album != "V1 Cover Album" || info2.Year != "2002" || info2.Genre != "Rock" {
		t.Fatalf("SetCover wiped/hid ID3v1 fields: %+v", info2)
	}
}

func TestTaglibReadProperties_FailsClosedOnCorruptContainer(t *testing.T) {
	dir := t.TempDir()
	// Craft a file that has a valid-looking MP4 ftyp + mdat header so DetectFormat accepts it,
	// but lacks a moov atom so TagLib fails to read properties (Format == "").
	corruptMP4 := append(
		mp4Box("ftyp", []byte("M4A \x00\x00\x02\x00M4A isom")),
		mp4Box("mdat", []byte("corrupt_no_moov"))...,
	)
	p := filepath.Join(dir, "no_moov.m4a")
	writeFile(t, p, corruptMP4)

	if _, err := readTaglibProperties(p); !errors.Is(err, ErrUnsupportedFormat) {
		t.Fatalf("readTaglibProperties(no_moov.m4a) err = %v, want ErrUnsupportedFormat", err)
	}
	if _, err := GetCoverBase64(p); !errors.Is(err, ErrUnsupportedFormat) {
		t.Fatalf("GetCoverBase64(no_moov.m4a) err = %v, want ErrUnsupportedFormat", err)
	}
	if err := ClearCover(p); !errors.Is(err, ErrUnsupportedFormat) {
		t.Fatalf("ClearCover(no_moov.m4a) err = %v, want ErrUnsupportedFormat", err)
	}
	if _, err := CompressCover(p, 1024); !errors.Is(err, ErrUnsupportedFormat) {
		t.Fatalf("CompressCover(no_moov.m4a) err = %v, want ErrUnsupportedFormat", err)
	}
}

func TestMP3_ID3v23Latin1AccentedTextAndAPIC(t *testing.T) {
	dir := t.TempDir()
	p := filepath.Join(dir, "latin1_v23.mp3")

	// Start with an ID3v2.3 MP3 containing a large PNG cover with accented Latin-1 description "Tiësto Cover".
	bigPNG := makeHighEntropyPNG(t, 280, 280)
	apicFrame := rawID3Frame{
		ID:    "APIC",
		Flags: 0,
		Body: encodeAPICBody(3, mp3Picture{
			MimeType:    "image/png",
			PictureType: ptFrontCover,
			Description: "Tiësto Cover",
			Picture:     bigPNG,
		}),
	}
	writeFile(t, p, makeMP3WithID3v23(t, "Init", "Init", "", "", "", []rawID3Frame{apicFrame}))

	// 1. Write accented ISO-8859-1 (U+0080..U+00FF) text fields — must NOT leave stray 0x00 holes!
	if err := WriteTag(p, "Café del Mar", "Tiësto", "Röyksopp", "2025", "Björk"); err != nil {
		t.Fatalf("WriteTag Latin-1: %v", err)
	}
	info, err := ReadTag(p)
	if err != nil {
		t.Fatalf("ReadTag Latin-1: %v", err)
	}
	if info.Title != "Café del Mar" || info.Artist != "Tiësto" ||
		info.Album != "Röyksopp" || info.Year != "2025" || info.Genre != "Björk" {
		t.Fatalf("ReadTag Latin-1 mismatch: %+v", info)
	}
	// Independently verify via TagLib C++ parser.
	tTags, err := taglib.ReadTags(p)
	if err != nil {
		t.Fatalf("taglib.ReadTags Latin-1: %v", err)
	}
	if firstTagValue(tTags, taglib.Title) != "Café del Mar" ||
		firstTagValue(tTags, taglib.Artist) != "Tiësto" ||
		firstTagValue(tTags, taglib.Album) != "Röyksopp" ||
		firstTagValue(tTags, taglib.Genre) != "Björk" {
		t.Fatalf("TagLib Latin-1 readback mismatch: %v", tTags)
	}

	// 2. Compress cover with Latin-1 description "Tiësto Cover" — must NOT truncate description or corrupt JPEG!
	res, err := CompressCover(p, 35*1024)
	if err != nil {
		t.Fatalf("CompressCover Latin-1 APIC: %v", err)
	}
	if res.Skipped || res.FinalSize == 0 || res.FinalSize > 35*1024 {
		t.Fatalf("unexpected CompressCover result: %+v", res)
	}
	uri, err := GetCoverBase64(p)
	if err != nil || !strings.HasPrefix(uri, "data:image/jpeg;base64,") {
		t.Fatalf("GetCoverBase64 after Latin-1 APIC compress failed: err=%v prefix=%q", err, uri[:min(30, len(uri))])
	}
	props, err := taglib.ReadProperties(p)
	if err != nil || len(props.Images) != 1 || props.Images[0].Description != "Tiësto Cover" {
		t.Fatalf("TagLib APIC description mismatch after compress: err=%v imgs=%+v", err, props.Images)
	}
	imgBytes, err := taglib.ReadImage(p)
	if err != nil {
		t.Fatalf("taglib.ReadImage: %v", err)
	}
	if _, err := jpeg.Decode(bytes.NewReader(imgBytes)); err != nil {
		t.Fatalf("TagLib compressed cover is not a valid JPEG: %v", err)
	}

	// 3. Verify decodeID3TextBody stops at first NUL on multi-value ID3v2.4 frames.
	if got := decodeID3TextBody([]byte{0x03, 'A', 'r', 't', '1', 0x00, 'A', 'r', 't', '2', 0x00}); got != "Art1" {
		t.Fatalf("decodeID3TextBody multi-value = %q, want %q", got, "Art1")
	}
}
