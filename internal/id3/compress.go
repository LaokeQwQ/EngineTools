package id3

import (
	"bytes"
	"fmt"
	"image"
	"image/draw"
	_ "image/gif"
	"image/jpeg"
	_ "image/png"
	"math"

	_ "golang.org/x/image/bmp"
	xdraw "golang.org/x/image/draw"
	_ "golang.org/x/image/webp"
)

// CompressCoverResult summarises what happened to a single file's cover.
type CompressCoverResult struct {
	Skipped      bool  // no cover, or already small enough
	OriginalSize int64 // bytes before compression
	FinalSize    int64 // bytes after compression (0 if Skipped)
}

// CompressCover reads the front cover (or first picture) from filePath across
// any supported audio container format (MP3, FLAC, WAV, AIFF, M4A/MP4, OGG).
// If it is larger than maxBytes, it re-encodes as JPEG at progressively lower
// quality (and high-quality downscaling if necessary) until it fits, while
// preserving original PictureType/Description and all secondary picture frames.
func CompressCover(filePath string, maxBytes int64) (CompressCoverResult, error) {
	if maxBytes <= 0 {
		return CompressCoverResult{}, fmt.Errorf("maxBytes must be positive, got %d", maxBytes)
	}
	format, canonicalExt, err := detectFormatAndExt(filePath)
	if err != nil {
		return CompressCoverResult{}, fmt.Errorf("detect %s: %w", filePath, err)
	}
	if format == FormatMP3 {
		return mp3CompressCover(filePath, maxBytes)
	}
	return taglibCompressCover(filePath, format, canonicalExt, maxBytes)
}

func compressCoverBytes(raw []byte, maxBytes int64, filePath string) ([]byte, error) {
	// Decompression bomb guard: check image dimensions BEFORE allocating full pixel buffer.
	cfg, _, err := image.DecodeConfig(bytes.NewReader(raw))
	if err != nil {
		return nil, fmt.Errorf("decode cover header in %s: %w", filePath, err)
	}
	if err := checkImageDimensions(cfg); err != nil {
		return nil, fmt.Errorf("reject oversized cover in %s: %w", filePath, err)
	}

	// Decode full image (JPEG, PNG, GIF, BMP, WebP registered).
	img, _, err := image.Decode(bytes.NewReader(raw))
	if err != nil {
		return nil, fmt.Errorf("decode cover in %s: %w", filePath, err)
	}

	// Flatten onto an opaque white RGBA canvas ONCE before quality/resize loops so
	// transparent PNG/GIF artwork does not turn black in JPEG and resizing never
	// repeats RGBA conversions.
	flat := flattenToOpaqueWhiteRGBA(img)

	// Strategy 1: progressive quality reduction (no resize).
	compressed := tryJPEGQualities(flat, maxBytes, []int{85, 75, 65, 55, 45, 35})

	// Strategy 2: high-quality bilinear downscale then retry.
	if compressed == nil {
		for _, maxDim := range []int{1200, 900, 600, 400, 250} {
			scaled := scaleDownImage(flat, maxDim)
			compressed = tryJPEGQualities(scaled, maxBytes, []int{80, 65, 50, 35})
			if compressed != nil {
				break
			}
		}
	}

	if compressed == nil {
		return nil, fmt.Errorf("cannot compress cover in %s below %d bytes", filePath, maxBytes)
	}
	return compressed, nil
}

// flattenToOpaqueWhiteRGBA composites src over solid white onto a zero-origin *image.RGBA.
func flattenToOpaqueWhiteRGBA(src image.Image) *image.RGBA {
	b := src.Bounds()
	rect := image.Rect(0, 0, b.Dx(), b.Dy())
	dst := image.NewRGBA(rect)
	draw.Draw(dst, rect, image.White, image.Point{}, draw.Src)
	draw.Draw(dst, rect, src, b.Min, draw.Over)
	return dst
}

// tryJPEGQualities encodes img at each quality in descending order, returning
// the first result whose size is <= maxBytes, or nil if none qualify.
func tryJPEGQualities(img image.Image, maxBytes int64, qualities []int) []byte {
	for _, q := range qualities {
		var buf bytes.Buffer
		if err := jpeg.Encode(&buf, img, &jpeg.Options{Quality: q}); err != nil {
			continue
		}
		if int64(buf.Len()) <= maxBytes {
			return buf.Bytes()
		}
	}
	return nil
}

// scaleDownImage scales src so that neither dimension exceeds maxDim using
// golang.org/x/image/draw.BiLinear (tent-kernel area averaging, avoiding
// nearest-neighbour aliasing and per-pixel interface boxing). If src already
// fits within maxDim, src is returned unchanged.
func scaleDownImage(src *image.RGBA, maxDim int) *image.RGBA {
	b := src.Bounds()
	w, h := b.Dx(), b.Dy()
	if w <= maxDim && h <= maxDim {
		return src
	}

	ratio := float64(maxDim) / math.Max(float64(w), float64(h))
	newW := max(1, int(math.Round(float64(w)*ratio)))
	newH := max(1, int(math.Round(float64(h)*ratio)))

	dst := image.NewRGBA(image.Rect(0, 0, newW, newH))
	xdraw.BiLinear.Scale(dst, dst.Bounds(), src, b, xdraw.Src, nil)
	return dst
}
