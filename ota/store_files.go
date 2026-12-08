//go:build !js

package ota

import (
	"errors"
	"io/fs"
	"os"
	"path/filepath"
)

func readBlob(dir, name string) ([]byte, error) {
	return os.ReadFile(filepath.Join(dir, name))
}

func writeBlobAtomic(dir, name string, data []byte) error {
	full := filepath.Join(dir, name)
	parent := filepath.Dir(full)
	if err := os.MkdirAll(parent, 0o755); err != nil {
		return err
	}
	f, err := os.CreateTemp(parent, ".ota-*.tmp")
	if err != nil {
		return err
	}
	tmp := f.Name()
	cleanup := func() { _ = os.Remove(tmp) }
	if _, err := f.Write(data); err != nil {
		_ = f.Close()
		cleanup()
		return err
	}
	if err := f.Sync(); err != nil {
		_ = f.Close()
		cleanup()
		return err
	}
	if err := f.Close(); err != nil {
		cleanup()
		return err
	}
	if err := os.Rename(tmp, full); err != nil {
		cleanup()
		return err
	}
	return nil
}

func removeBlob(dir, name string) error {
	err := os.Remove(filepath.Join(dir, name))
	if errors.Is(err, fs.ErrNotExist) {
		return nil
	}
	return err
}
