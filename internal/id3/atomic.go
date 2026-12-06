package id3

import (
	"fmt"
	"io"
	"os"
	"path/filepath"
)

const copyBufferSize = 128 * 1024

// atomicWriteBytes writes data to targetPath via a temp file in the same directory,
// syncing and closing before atomically renaming into place.
func atomicWriteBytes(targetPath string, data []byte, perm os.FileMode) error {
	dir := filepath.Dir(targetPath)
	if err := os.MkdirAll(dir, 0755); err != nil {
		return err
	}

	tmp, err := os.CreateTemp(dir, ".et-tmp-*")
	if err != nil {
		return err
	}
	tmpPath := tmp.Name()
	closed := false
	cleanup := func() {
		if !closed {
			_ = tmp.Close()
			closed = true
		}
		_ = os.Remove(tmpPath)
	}

	if _, err := tmp.Write(data); err != nil {
		cleanup()
		return err
	}
	if err := tmp.Sync(); err != nil {
		cleanup()
		return err
	}
	if err := tmp.Close(); err != nil {
		closed = true
		_ = os.Remove(tmpPath)
		return err
	}
	closed = true

	_ = os.Chmod(tmpPath, perm)
	if err := os.Rename(tmpPath, targetPath); err != nil {
		_ = os.Remove(tmpPath)
		return err
	}
	return nil
}

// withAtomicStagedCopy copies filePath into a temporary file in the same directory
// using canonicalExt, runs mutate(stagedPath), syncs the mutated file to disk,
// preserves original permissions and mtime, and atomically renames it over filePath.
// On any error, the original file is untouched and the temp file is cleaned up.
func withAtomicStagedCopy(filePath, canonicalExt string, mutate func(stagedPath string) error) error {
	dir := filepath.Dir(filePath)
	tmp, err := os.CreateTemp(dir, ".et-audio-*"+canonicalExt)
	if err != nil {
		return fmt.Errorf("create temp file: %w", err)
	}
	tmpPath := tmp.Name()

	// Stream-copy original file to staged temp file, capturing FileInfo from the
	// opened source handle and closing both handles BEFORE invoking mutate
	// (required on Windows so TagLib/WASI can open and rewrite it).
	origInfo, err := copyFileToTemp(filePath, tmp)
	if err != nil {
		_ = tmp.Close()
		_ = os.Remove(tmpPath)
		return fmt.Errorf("stage copy: %w", err)
	}
	if err := tmp.Close(); err != nil {
		_ = os.Remove(tmpPath)
		return fmt.Errorf("close staged copy: %w", err)
	}

	if err := mutate(tmpPath); err != nil {
		_ = os.Remove(tmpPath)
		return err
	}

	// Ensure TagLib's writes are flushed durably before replacing the original file.
	syncFile, err := os.OpenFile(tmpPath, os.O_RDWR, 0)
	if err != nil {
		_ = os.Remove(tmpPath)
		return fmt.Errorf("reopen staged file for sync: %w", err)
	}
	syncErr := syncFile.Sync()
	closeErr := syncFile.Close()
	if syncErr != nil {
		_ = os.Remove(tmpPath)
		return fmt.Errorf("sync staged file: %w", syncErr)
	}
	if closeErr != nil {
		_ = os.Remove(tmpPath)
		return fmt.Errorf("close synced staged file: %w", closeErr)
	}

	_ = os.Chmod(tmpPath, origInfo.Mode().Perm())
	_ = os.Chtimes(tmpPath, origInfo.ModTime(), origInfo.ModTime())

	if err := os.Rename(tmpPath, filePath); err != nil {
		_ = os.Remove(tmpPath)
		return fmt.Errorf("atomic rename: %w", err)
	}
	return nil
}

func copyFileToTemp(srcPath string, dst *os.File) (os.FileInfo, error) {
	src, err := os.Open(srcPath)
	if err != nil {
		return nil, err
	}
	defer src.Close()

	info, err := src.Stat()
	if err != nil {
		return nil, err
	}
	if info.IsDir() {
		return nil, fmt.Errorf("%w: path is a directory", ErrUnsupportedFormat)
	}

	buf := make([]byte, copyBufferSize)
	if _, err := io.CopyBuffer(dst, src, buf); err != nil {
		return nil, err
	}
	return info, nil
}

// saveMP3TagAtomic serializes tagBytes + original audio payload to a temp file
// in the same directory, syncs and closes all handles before atomically renaming
// over filePath, and preserves original file permissions and modification time.
// If stripID3v1 is true and a trailing 128-byte ID3v1 tag is present, it is omitted.
func saveMP3TagAtomic(filePath string, tagBytes []byte, origTagSize int64, stripID3v1 bool) error {
	src, err := os.Open(filePath)
	if err != nil {
		return err
	}
	srcClosed := false
	closeSrc := func() {
		if !srcClosed {
			_ = src.Close()
			srcClosed = true
		}
	}
	defer closeSrc()

	origInfo, err := src.Stat()
	if err != nil {
		return err
	}
	if origInfo.IsDir() {
		return fmt.Errorf("%w: path is a directory", ErrUnsupportedFormat)
	}
	if origTagSize < 0 || origTagSize > origInfo.Size() {
		return fmt.Errorf("invalid original ID3v2 tag size %d for file size %d", origTagSize, origInfo.Size())
	}

	audioEnd := origInfo.Size()
	if stripID3v1 && hasID3v1At(src, origInfo.Size(), origTagSize) {
		audioEnd -= id3v1Size
	}
	audioLen := audioEnd - origTagSize
	if audioLen < 0 {
		audioLen = 0
	}

	dir := filepath.Dir(filePath)
	tmp, err := os.CreateTemp(dir, ".et-audio-*.tmp")
	if err != nil {
		return fmt.Errorf("create temp file: %w", err)
	}
	tmpPath := tmp.Name()
	tmpClosed := false
	cleanupTmp := func() {
		if !tmpClosed {
			_ = tmp.Close()
			tmpClosed = true
		}
		_ = os.Remove(tmpPath)
	}

	if len(tagBytes) > 0 {
		if _, err := tmp.Write(tagBytes); err != nil {
			cleanupTmp()
			return fmt.Errorf("write ID3v2 tag: %w", err)
		}
	}

	if audioLen > 0 {
		if _, err := src.Seek(origTagSize, io.SeekStart); err != nil {
			cleanupTmp()
			return fmt.Errorf("seek audio body: %w", err)
		}
		buf := make([]byte, copyBufferSize)
		if _, err := io.CopyBuffer(tmp, io.LimitReader(src, audioLen), buf); err != nil {
			cleanupTmp()
			return fmt.Errorf("copy audio body: %w", err)
		}
	}

	if err := tmp.Sync(); err != nil {
		cleanupTmp()
		return fmt.Errorf("sync temp file: %w", err)
	}
	if err := tmp.Close(); err != nil {
		tmpClosed = true
		_ = os.Remove(tmpPath)
		return fmt.Errorf("close temp file: %w", err)
	}
	tmpClosed = true

	// Close source handle BEFORE rename (required on Windows).
	closeSrc()

	_ = os.Chmod(tmpPath, origInfo.Mode().Perm())
	_ = os.Chtimes(tmpPath, origInfo.ModTime(), origInfo.ModTime())

	if err := os.Rename(tmpPath, filePath); err != nil {
		_ = os.Remove(tmpPath)
		return fmt.Errorf("atomic rename: %w", err)
	}
	return nil
}
