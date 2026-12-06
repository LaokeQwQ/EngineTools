//go:build !windows

package storage

import (
	"errors"
	"os"
)

func isReparsePoint(path string) (bool, error) {
	info, err := os.Lstat(path)
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return false, nil
		}
		return false, err
	}
	return info.Mode()&(os.ModeSymlink|os.ModeIrregular) != 0, nil
}
