package id3

import (
	"os"
	"path/filepath"
	"testing"
)

func TestWriteAndReadTagRoundTrip(t *testing.T) {
	dir := t.TempDir()
	mp3Path := filepath.Join(dir, "sample.mp3")
	dummyMP3 := make([]byte, 64)
	copy(dummyMP3, []byte{0xff, 0xfb, 0x90, 0x00})
	if err := os.WriteFile(mp3Path, dummyMP3, 0o644); err != nil {
		t.Fatalf("create dummy mp3: %v", err)
	}

	if err := WriteTag(mp3Path, "Test Track", "Engine DJ", "Unicode Album", "2026", "Electronic"); err != nil {
		t.Fatalf("WriteTag failed: %v", err)
	}

	info, err := ReadTag(mp3Path)
	if err != nil {
		t.Fatalf("ReadTag failed: %v", err)
	}

	if info.Title != "Test Track" || info.Artist != "Engine DJ" || info.Album != "Unicode Album" || info.Year != "2026" || info.Genre != "Electronic" {
		t.Fatalf("unexpected TagInfo: %+v", info)
	}
	if info.HasCover {
		t.Fatalf("expected HasCover=false before SetCover")
	}

	if err := WriteBPMKey(mp3Path, "128.00", "Am"); err != nil {
		t.Fatalf("WriteBPMKey failed: %v", err)
	}

	if err := ClearAllTags(mp3Path); err != nil {
		t.Fatalf("ClearAllTags failed: %v", err)
	}

	cleared, err := ReadTag(mp3Path)
	if err != nil {
		t.Fatalf("ReadTag after clear failed: %v", err)
	}
	if cleared.Title != "" || cleared.Artist != "" || cleared.Album != "" {
		t.Fatalf("expected cleared tags, got %+v", cleared)
	}
}
