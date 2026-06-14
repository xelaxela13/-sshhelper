package main

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
)

var renameFile = os.Rename

func atomicWriteFile(path string, data []byte, perm os.FileMode) (err error) {
	dir := filepath.Dir(path)
	temp, err := os.CreateTemp(dir, "."+filepath.Base(path)+".tmp-*")
	if err != nil {
		return fmt.Errorf("create temporary file: %w", err)
	}

	tempPath := temp.Name()
	tempOpen := true
	defer func() {
		if tempOpen {
			err = errors.Join(err, temp.Close())
		}
		if err != nil {
			removeErr := os.Remove(tempPath)
			if removeErr != nil && !os.IsNotExist(removeErr) {
				err = errors.Join(err, removeErr)
			}
		}
	}()

	if err = temp.Chmod(perm); err != nil {
		return fmt.Errorf("set temporary file permissions: %w", err)
	}
	if _, err = temp.Write(data); err != nil {
		return fmt.Errorf("write temporary file: %w", err)
	}
	if err = temp.Sync(); err != nil {
		return fmt.Errorf("sync temporary file: %w", err)
	}
	if err = temp.Close(); err != nil {
		return fmt.Errorf("close temporary file: %w", err)
	}
	tempOpen = false
	if err = renameFile(tempPath, path); err != nil {
		return fmt.Errorf("replace file: %w", err)
	}

	dirHandle, openErr := os.Open(dir)
	if openErr != nil {
		return fmt.Errorf("open parent directory: %w", openErr)
	}

	if syncErr := dirHandle.Sync(); syncErr != nil {
		return fmt.Errorf("sync parent directory: %w", errors.Join(syncErr, dirHandle.Close()))
	}
	if closeErr := dirHandle.Close(); closeErr != nil {
		return fmt.Errorf("close parent directory: %w", closeErr)
	}
	return nil
}
