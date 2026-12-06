package id3

import (
	"fmt"
)

// TagInfo holds the metadata we expose to the frontend.
type TagInfo struct {
	FilePath string `json:"filePath"`
	Title    string `json:"title"`
	Artist   string `json:"artist"`
	Album    string `json:"album"`
	Year     string `json:"year"`
	Genre    string `json:"genre"`
	HasCover bool   `json:"hasCover"`
}

// ReadTag detects the audio container by magic bytes and reads its metadata.
// Supports MP3, FLAC, WAV, AIFF, M4A/MP4, and OGG, failing closed on unsupported
// or corrupt files.
func ReadTag(filePath string) (TagInfo, error) {
	format, canonicalExt, err := detectFormatAndExt(filePath)
	if err != nil {
		return TagInfo{}, fmt.Errorf("failed to detect audio format: %w", err)
	}
	if format == FormatMP3 {
		return mp3ReadTag(filePath)
	}
	return taglibReadTag(filePath, format, canonicalExt)
}

// WriteBPMKey writes BPM and/or musical key back into the audio file's tags
// across all supported container formats (MP3, FLAC, WAV, AIFF, M4A/MP4, OGG).
// bpm should be a string like "128.00" and key a musical key like "Am", "C", or "Bbm"
// (Unicode accidentals such as ♭/♯ are automatically normalized to ASCII b/#).
// Pass empty string for either field to leave it unchanged.
func WriteBPMKey(filePath, bpm, key string) error {
	format, canonicalExt, err := detectFormatAndExt(filePath)
	if err != nil {
		return fmt.Errorf("failed to detect audio format: %w", err)
	}
	if format == FormatMP3 {
		return mp3WriteBPMKey(filePath, bpm, key)
	}
	return taglibWriteBPMKey(filePath, format, canonicalExt, bpm, key)
}

// ReplaceBasicTags sets the five basic metadata fields (title, artist, album,
// year, genre) on the audio file, clearing any field whose value is "" while
// preserving all other tags (cover art, BPM, Key, comments, ReplayGain, DJ frames).
// Skips rewriting the file if all five fields already match.
func ReplaceBasicTags(filePath, title, artist, album, year, genre string) error {
	format, canonicalExt, err := detectFormatAndExt(filePath)
	if err != nil {
		return fmt.Errorf("failed to detect audio format: %w", err)
	}
	if format == FormatMP3 {
		return mp3ReplaceBasicTags(filePath, title, artist, album, year, genre)
	}
	return taglibReplaceBasicTags(filePath, format, canonicalExt, title, artist, album, year, genre)
}

// WriteTag writes the given five basic metadata fields to the audio file across
// all supported container formats. Fields set to "" are cleared while non-basic
// metadata (cover art, BPM, Key, comments, DJ cues) is preserved untouched.
func WriteTag(filePath, title, artist, album, year, genre string) error {
	return ReplaceBasicTags(filePath, title, artist, album, year, genre)
}
