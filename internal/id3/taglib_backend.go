package id3

import (
	"fmt"
	"math"
	"os"
	"path/filepath"
	"strconv"
	"strings"

	"go.senan.xyz/taglib"
)

// readTaglibProperties wraps taglib.ReadProperties and fails closed when TagLib
// returns an empty Properties struct (Format == "") on an unreadable/corrupt file.
func readTaglibProperties(path string) (taglib.Properties, error) {
	props, err := taglib.ReadProperties(path)
	if err != nil {
		return taglib.Properties{}, fmt.Errorf("failed to read audio properties: %w", err)
	}
	if props.Format == "" {
		return taglib.Properties{}, fmt.Errorf("%w: unreadable audio container", ErrUnsupportedFormat)
	}
	return props, nil
}

// taglibReadPath returns a path whose extension matches canonicalExt so TagLib's
// FileRef selects the exact magic-detected container/codec parser (e.g. ".oga"
// for Ogg FLAC, ".opus" for Ogg Opus, ".ogg" for Ogg Vorbis).
func taglibReadPath(filePath string, format AudioFormat, canonicalExt string) (string, func(), error) {
	if format.matchesExtWithCanonical(filepath.Ext(filePath), canonicalExt) {
		return filePath, func() {}, nil
	}
	tmp, err := os.CreateTemp("", "et-read-*"+canonicalExt)
	if err != nil {
		return "", nil, err
	}
	tmpPath := tmp.Name()
	if _, err := copyFileToTemp(filePath, tmp); err != nil {
		_ = tmp.Close()
		_ = os.Remove(tmpPath)
		return "", nil, err
	}
	if err := tmp.Close(); err != nil {
		_ = os.Remove(tmpPath)
		return "", nil, err
	}
	return tmpPath, func() { _ = os.Remove(tmpPath) }, nil
}

func firstTagValue(tags map[string][]string, keys ...string) string {
	for _, k := range keys {
		if vals := tags[k]; len(vals) > 0 {
			for _, v := range vals {
				if v != "" {
					return v
				}
			}
		}
	}
	return ""
}

func selectFrontTaglibImage(images []taglib.ImageDesc) int {
	if len(images) == 0 {
		return -1
	}
	for i, img := range images {
		if strings.EqualFold(strings.TrimSpace(img.Type), "Front Cover") {
			return i
		}
	}
	return 0
}

func taglibReadTag(filePath string, format AudioFormat, canonicalExt string) (TagInfo, error) {
	readPath, cleanup, err := taglibReadPath(filePath, format, canonicalExt)
	if err != nil {
		return TagInfo{}, fmt.Errorf("prepare read: %w", err)
	}
	defer cleanup()

	tags, err := taglib.ReadTags(readPath)
	if err != nil {
		return TagInfo{}, fmt.Errorf("failed to read tags: %w", err)
	}
	props, err := readTaglibProperties(readPath)
	if err != nil {
		return TagInfo{}, err
	}

	return TagInfo{
		FilePath: filePath,
		Title:    firstTagValue(tags, taglib.Title),
		Artist:   firstTagValue(tags, taglib.Artist),
		Album:    firstTagValue(tags, taglib.Album),
		Year:     firstTagValue(tags, taglib.Date, "YEAR"),
		Genre:    firstTagValue(tags, taglib.Genre),
		HasCover: len(props.Images) > 0,
	}, nil
}

// withVerifiedTaglibWrite stages an atomic copy, executes mutate, and verifies
// the resulting staged file is still readable by TagLib before committing the
// atomic rename so a TagLib serialization failure can never corrupt the original.
func withVerifiedTaglibWrite(filePath, canonicalExt string, mutate func(stagedPath string) error) error {
	return withAtomicStagedCopy(filePath, canonicalExt, func(stagedPath string) error {
		if err := mutate(stagedPath); err != nil {
			return err
		}
		if _, err := readTaglibProperties(stagedPath); err != nil {
			return fmt.Errorf("post-write verification failed (original file preserved): %w", err)
		}
		return nil
	})
}

func taglibReplaceBasicTags(filePath string, format AudioFormat, canonicalExt, title, artist, album, year, genre string) error {
	readPath, cleanup, err := taglibReadPath(filePath, format, canonicalExt)
	if err != nil {
		return fmt.Errorf("prepare read: %w", err)
	}
	tags, err := taglib.ReadTags(readPath)
	if err != nil {
		cleanup()
		return fmt.Errorf("failed to read tags: %w", err)
	}
	if _, err := readTaglibProperties(readPath); err != nil {
		cleanup()
		return err
	}
	cleanup()

	curTitle := firstTagValue(tags, taglib.Title)
	curArtist := firstTagValue(tags, taglib.Artist)
	curAlbum := firstTagValue(tags, taglib.Album)
	curYear := firstTagValue(tags, taglib.Date, "YEAR")
	curGenre := firstTagValue(tags, taglib.Genre)

	_, hasLegacyYear := tags["YEAR"]
	if curTitle == title && curArtist == artist && curAlbum == album &&
		curYear == year && curGenre == genre && !(year == "" && hasLegacyYear) {
		return nil // skip no-op rewrite
	}

	updates := map[string][]string{
		taglib.Title:  tagSliceOrEmpty(title),
		taglib.Artist: tagSliceOrEmpty(artist),
		taglib.Album:  tagSliceOrEmpty(album),
		taglib.Date:   tagSliceOrEmpty(year),
		taglib.Genre:  tagSliceOrEmpty(genre),
	}
	if hasLegacyYear {
		// Prevent stale non-standard YEAR Vorbis/custom tags from shadowing cleared/updated DATE.
		updates["YEAR"] = nil
	}

	return withVerifiedTaglibWrite(filePath, canonicalExt, func(stagedPath string) error {
		if err := taglib.WriteTags(stagedPath, updates, 0); err != nil {
			return fmt.Errorf("failed to write tags: %w", err)
		}
		return nil
	})
}

func tagSliceOrEmpty(v string) []string {
	if v == "" {
		return nil
	}
	return []string{v}
}

func formatBPMForContainer(bpm string, format AudioFormat) string {
	bpm = strings.TrimSpace(bpm)
	if bpm == "" || format != FormatMP4 {
		return bpm
	}
	// MP4 tmpo atom stores an unsigned 16-bit integer; round rather than truncate.
	if f, err := strconv.ParseFloat(bpm, 64); err == nil && f > 0 && f <= 65535 {
		rounded := int(math.Round(f))
		if rounded > 0 {
			return strconv.Itoa(rounded)
		}
	}
	return bpm
}

func taglibWriteBPMKey(filePath string, format AudioFormat, canonicalExt, bpm, key string) error {
	bpm = formatBPMForContainer(bpm, format)
	normKey := normalizeInitialKey(key)
	if bpm == "" && normKey == "" {
		return nil
	}

	readPath, cleanup, err := taglibReadPath(filePath, format, canonicalExt)
	if err != nil {
		return fmt.Errorf("prepare read: %w", err)
	}
	tags, err := taglib.ReadTags(readPath)
	if err != nil {
		cleanup()
		return fmt.Errorf("failed to read tags: %w", err)
	}
	if _, err := readTaglibProperties(readPath); err != nil {
		cleanup()
		return err
	}
	cleanup()

	updates := map[string][]string{}
	if bpm != "" && firstTagValue(tags, taglib.BPM) != bpm {
		updates[taglib.BPM] = []string{bpm}
	}
	if normKey != "" && firstTagValue(tags, taglib.InitialKey) != normKey {
		updates[taglib.InitialKey] = []string{normKey}
	}
	if len(updates) == 0 {
		return nil // skip no-op rewrite
	}

	return withVerifiedTaglibWrite(filePath, canonicalExt, func(stagedPath string) error {
		if err := taglib.WriteTags(stagedPath, updates, 0); err != nil {
			return fmt.Errorf("failed to write BPM/Key tags: %w", err)
		}
		return nil
	})
}

func taglibGetCover(filePath string, format AudioFormat, canonicalExt string) ([]byte, string, error) {
	readPath, cleanup, err := taglibReadPath(filePath, format, canonicalExt)
	if err != nil {
		return nil, "", fmt.Errorf("prepare read: %w", err)
	}
	defer cleanup()

	props, err := readTaglibProperties(readPath)
	if err != nil {
		return nil, "", err
	}
	idx := selectFrontTaglibImage(props.Images)
	if idx < 0 {
		return nil, "", nil
	}
	imgData, err := taglib.ReadImageOptions(readPath, idx)
	if err != nil {
		return nil, "", fmt.Errorf("failed to read embedded image: %w", err)
	}
	if len(imgData) == 0 {
		return nil, "", nil
	}
	return imgData, props.Images[idx].MIMEType, nil
}

func taglibSetCover(filePath string, format AudioFormat, canonicalExt string, imgData []byte, mime string) error {
	return withVerifiedTaglibWrite(filePath, canonicalExt, func(stagedPath string) error {
		props, err := readTaglibProperties(stagedPath)
		if err != nil {
			return err
		}

		// Replace an existing Front Cover in-place (preserving secondary images).
		// On MP4, covr atoms carry no pictureType, so index 0 is the primary cover.
		targetIdx := -1
		for i, img := range props.Images {
			if strings.EqualFold(strings.TrimSpace(img.Type), "Front Cover") {
				targetIdx = i
				break
			}
		}
		if targetIdx < 0 {
			if len(props.Images) == 0 || format == FormatMP4 {
				targetIdx = 0
			} else {
				// Append as a new Front Cover so existing secondary artwork (e.g., Back Cover) is preserved.
				targetIdx = len(props.Images)
			}
		}

		picType := "Front Cover"
		desc := "Cover"
		if format == FormatMP4 {
			picType = ""
			desc = ""
		}
		if err := taglib.WriteImageOptions(stagedPath, imgData, targetIdx, picType, desc, mime); err != nil {
			return fmt.Errorf("failed to write embedded image: %w", err)
		}
		return nil
	})
}

func taglibClearCover(filePath string, format AudioFormat, canonicalExt string) error {
	readPath, cleanup, err := taglibReadPath(filePath, format, canonicalExt)
	if err != nil {
		return fmt.Errorf("prepare read: %w", err)
	}
	props, err := readTaglibProperties(readPath)
	cleanup()
	if err != nil {
		return err
	}
	if len(props.Images) == 0 {
		return nil // skip no-op rewrite
	}

	return withVerifiedTaglibWrite(filePath, canonicalExt, func(stagedPath string) error {
		curProps, err := readTaglibProperties(stagedPath)
		if err != nil {
			return err
		}
		for i := len(curProps.Images) - 1; i >= 0; i-- {
			if err := taglib.WriteImageOptions(stagedPath, nil, i, "", "", ""); err != nil {
				return fmt.Errorf("failed to remove embedded image %d: %w", i, err)
			}
		}
		return nil
	})
}

func taglibClearAllTags(filePath string, format AudioFormat, canonicalExt string) error {
	readPath, cleanup, err := taglibReadPath(filePath, format, canonicalExt)
	if err != nil {
		return fmt.Errorf("prepare read: %w", err)
	}
	tags, err := taglib.ReadTags(readPath)
	if err != nil {
		cleanup()
		return fmt.Errorf("failed to read tags: %w", err)
	}
	props, err := readTaglibProperties(readPath)
	cleanup()
	if err != nil {
		return err
	}
	if len(tags) == 0 && len(props.Images) == 0 {
		return nil // skip no-op rewrite
	}

	return withVerifiedTaglibWrite(filePath, canonicalExt, func(stagedPath string) error {
		if len(tags) > 0 {
			if err := taglib.WriteTags(stagedPath, nil, taglib.Clear); err != nil {
				return fmt.Errorf("failed to clear tags: %w", err)
			}
		}
		curProps, err := readTaglibProperties(stagedPath)
		if err != nil {
			return err
		}
		for i := len(curProps.Images) - 1; i >= 0; i-- {
			if err := taglib.WriteImageOptions(stagedPath, nil, i, "", "", ""); err != nil {
				return fmt.Errorf("failed to clear embedded image %d: %w", i, err)
			}
		}
		return nil
	})
}

func taglibCompressCover(filePath string, format AudioFormat, canonicalExt string, maxBytes int64) (CompressCoverResult, error) {
	readPath, cleanup, err := taglibReadPath(filePath, format, canonicalExt)
	if err != nil {
		return CompressCoverResult{}, fmt.Errorf("open %s: %w", filePath, err)
	}
	props, err := readTaglibProperties(readPath)
	if err != nil {
		cleanup()
		return CompressCoverResult{}, fmt.Errorf("open %s: %w", filePath, err)
	}
	idx := selectFrontTaglibImage(props.Images)
	if idx < 0 {
		cleanup()
		return CompressCoverResult{Skipped: true}, nil
	}
	imgData, err := taglib.ReadImageOptions(readPath, idx)
	cleanup()
	if err != nil {
		return CompressCoverResult{}, fmt.Errorf("read cover in %s: %w", filePath, err)
	}
	if len(imgData) == 0 {
		return CompressCoverResult{Skipped: true}, nil
	}

	origSize := int64(len(imgData))
	if origSize <= maxBytes {
		return CompressCoverResult{Skipped: true, OriginalSize: origSize}, nil
	}

	compressed, err := compressCoverBytes(imgData, maxBytes, filePath)
	if err != nil {
		return CompressCoverResult{}, err
	}

	origDesc := props.Images[idx]
	err = withVerifiedTaglibWrite(filePath, canonicalExt, func(stagedPath string) error {
		return taglib.WriteImageOptions(stagedPath, compressed, idx, origDesc.Type, origDesc.Description, "image/jpeg")
	})
	if err != nil {
		return CompressCoverResult{}, fmt.Errorf("save %s: %w", filePath, err)
	}

	return CompressCoverResult{
		OriginalSize: origSize,
		FinalSize:    int64(len(compressed)),
	}, nil
}
