package id3

import (
	"bytes"
	"encoding/base64"
	"fmt"
	"image"
	_ "image/gif"
	_ "image/jpeg"
	_ "image/png"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"strings"

	_ "golang.org/x/image/bmp"
	_ "golang.org/x/image/webp"
)

const (
	maxCoverFileSize  = 20 << 20 // 20 MiB upper bound for SetCover input
	maxImageDimension = 12000
	maxImagePixels    = 64_000_000 // 64 MP decompression bomb limit
)

var allowedCoverMIMEs = map[string]bool{
	"image/jpeg": true,
	"image/png":  true,
	"image/gif":  true,
	"image/webp": true,
	"image/bmp":  true,
}

func formatNameToMIME(format string) (string, bool) {
	switch strings.ToLower(format) {
	case "jpeg", "jpg":
		return "image/jpeg", true
	case "png":
		return "image/png", true
	case "gif":
		return "image/gif", true
	case "webp":
		return "image/webp", true
	case "bmp":
		return "image/bmp", true
	default:
		return "", false
	}
}

func sniffAllowedImageMIME(data []byte) (string, bool) {
	if len(data) == 0 {
		return "", false
	}
	detected := http.DetectContentType(data)
	// Strip any parameters (e.g. "; charset=...") defensively.
	if idx := strings.IndexByte(detected, ';'); idx >= 0 {
		detected = detected[:idx]
	}
	detected = strings.TrimSpace(strings.ToLower(detected))
	if allowedCoverMIMEs[detected] {
		return detected, true
	}
	return "", false
}

func checkImageDimensions(cfg image.Config) error {
	if cfg.Width <= 0 || cfg.Height <= 0 {
		return fmt.Errorf("invalid image dimensions %dx%d", cfg.Width, cfg.Height)
	}
	if cfg.Width > maxImageDimension || cfg.Height > maxImageDimension {
		return fmt.Errorf("image dimensions %dx%d exceed maximum %d", cfg.Width, cfg.Height, maxImageDimension)
	}
	if int64(cfg.Width)*int64(cfg.Height) > maxImagePixels {
		return fmt.Errorf("image pixel count %dx%d exceeds maximum %d pixels", cfg.Width, cfg.Height, maxImagePixels)
	}
	return nil
}

// validateCoverImage verifies actual image content via MIME sniffing and
// image.DecodeConfig (never trusting file extensions) and rejects oversized
// dimensions to prevent decompression bombs.
func validateCoverImage(data []byte) (string, image.Config, error) {
	if len(data) == 0 {
		return "", image.Config{}, fmt.Errorf("image file is empty")
	}
	if int64(len(data)) > maxCoverFileSize {
		return "", image.Config{}, fmt.Errorf("image file exceeds maximum size of %d MiB", maxCoverFileSize>>20)
	}

	sniffed, ok := sniffAllowedImageMIME(data)
	if !ok {
		return "", image.Config{}, fmt.Errorf("unsupported or invalid image content (detected %q)", http.DetectContentType(data))
	}

	cfg, format, err := image.DecodeConfig(bytes.NewReader(data))
	if err != nil {
		return "", image.Config{}, fmt.Errorf("invalid image header: %w", err)
	}
	if err := checkImageDimensions(cfg); err != nil {
		return "", image.Config{}, err
	}

	mime, ok := formatNameToMIME(format)
	if !ok {
		mime = sniffed
	}
	return mime, cfg, nil
}

func readBoundedImageFile(imagePath string) ([]byte, error) {
	f, err := os.Open(imagePath)
	if err != nil {
		return nil, fmt.Errorf("failed to open image: %w", err)
	}
	defer f.Close()

	info, err := f.Stat()
	if err != nil {
		return nil, fmt.Errorf("failed to stat image: %w", err)
	}
	if info.IsDir() {
		return nil, fmt.Errorf("image path is a directory")
	}
	if info.Size() > maxCoverFileSize {
		return nil, fmt.Errorf("image file size (%d bytes) exceeds maximum %d MiB", info.Size(), maxCoverFileSize>>20)
	}

	data, err := io.ReadAll(io.LimitReader(f, maxCoverFileSize+1))
	if err != nil {
		return nil, fmt.Errorf("failed to read image: %w", err)
	}
	if int64(len(data)) > maxCoverFileSize {
		return nil, fmt.Errorf("image file exceeds maximum size of %d MiB", maxCoverFileSize>>20)
	}
	return data, nil
}

// SetCover validates an image file (size limit, magic-byte MIME sniffing, and
// decoded dimensions) and embeds it as the front cover across all supported
// audio container formats while preserving secondary artwork frames.
func SetCover(filePath, imagePath string) error {
	format, canonicalExt, err := detectFormatAndExt(filePath)
	if err != nil {
		return fmt.Errorf("failed to detect audio format: %w", err)
	}

	imgData, err := readBoundedImageFile(imagePath)
	if err != nil {
		return err
	}
	mime, _, err := validateCoverImage(imgData)
	if err != nil {
		return fmt.Errorf("invalid cover image: %w", err)
	}

	if format == FormatMP3 {
		return mp3SetCover(filePath, imgData, mime)
	}
	return taglibSetCover(filePath, format, canonicalExt, imgData, mime)
}

// GetCoverBase64 returns the front cover (falling back to the first valid
// picture if no front cover exists) as a base64-encoded raster image data URI,
// or "" if no cover exists.
func GetCoverBase64(filePath string) (string, error) {
	format, canonicalExt, err := detectFormatAndExt(filePath)
	if err != nil {
		return "", fmt.Errorf("failed to detect audio format: %w", err)
	}

	var picData []byte
	var declaredMIME string
	if format == FormatMP3 {
		picData, declaredMIME, err = mp3GetCover(filePath)
	} else {
		picData, declaredMIME, err = taglibGetCover(filePath, format, canonicalExt)
	}
	if err != nil {
		return "", err
	}
	if len(picData) == 0 {
		return "", nil
	}

	// Enforce a strict raster image MIME allowlist, preferring actual content sniffing.
	mime, ok := sniffAllowedImageMIME(picData)
	if !ok {
		normDeclared := strings.TrimSpace(strings.ToLower(declaredMIME))
		if normDeclared == "image/jpg" {
			normDeclared = "image/jpeg"
		}
		if !allowedCoverMIMEs[normDeclared] {
			return "", fmt.Errorf("embedded cover has unsupported MIME type %q", declaredMIME)
		}
		// Reject mismatched non-raster payloads even if declared MIME claims a raster type.
		return "", fmt.Errorf("embedded cover bytes are not a supported raster image (detected %q)", http.DetectContentType(picData))
	}

	encoded := base64.StdEncoding.EncodeToString(picData)
	return fmt.Sprintf("data:%s;base64,%s", mime, encoded), nil
}

// ClearCover removes all embedded picture frames/atoms from the audio file.
// Skips rewriting the file if no cover exists.
func ClearCover(filePath string) error {
	format, canonicalExt, err := detectFormatAndExt(filePath)
	if err != nil {
		return fmt.Errorf("failed to detect audio format: %w", err)
	}
	if format == FormatMP3 {
		return mp3ClearCover(filePath)
	}
	return taglibClearCover(filePath, format, canonicalExt)
}

// ClearAllTags removes all metadata tags and embedded cover art from the audio
// file (including any trailing 128-byte ID3v1 tag on MP3). Skips rewriting if
// the file already has no tags.
func ClearAllTags(filePath string) error {
	format, canonicalExt, err := detectFormatAndExt(filePath)
	if err != nil {
		return fmt.Errorf("failed to detect audio format: %w", err)
	}
	if format == FormatMP3 {
		return mp3ClearAllTags(filePath)
	}
	return taglibClearAllTags(filePath, format, canonicalExt)
}

// ListAudioFiles returns supported audio files (.mp3, .flac, .wav, .aiff, .aif,
// .m4a, .mp4, .ogg) in the given directory (non-recursive).
func ListAudioFiles(dir string) ([]string, error) {
	entries, err := os.ReadDir(dir)
	if err != nil {
		return nil, err
	}

	exts := make(map[string]bool, len(supportedExtensions))
	for _, ext := range supportedExtensions {
		exts[ext] = true
	}

	var files []string
	for _, e := range entries {
		if e.IsDir() {
			continue
		}
		ext := strings.ToLower(filepath.Ext(e.Name()))
		if exts[ext] {
			files = append(files, filepath.Join(dir, e.Name()))
		}
	}
	return files, nil
}
