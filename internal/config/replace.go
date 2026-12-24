// Copyright (c) 2021 - 2026, Ludvig Lundgren and the autobrr contributors.
// SPDX-License-Identifier: GPL-2.0-or-later

package config

import (
	"io/fs"
	"os"
	"path/filepath"
	"syscall"

	"github.com/autobrr/autobrr/pkg/errors"
)

// replaceFile swaps in the new content of an existing file only once it is fully
// written, so a full disk or a crash cannot leave a truncated file behind.
func replaceFile(name string, data []byte) error {
	name, err := filepath.EvalSymlinks(name)
	if err != nil {
		return err
	}

	info, err := os.Stat(name)
	if err != nil {
		return err
	}

	tmp, err := os.CreateTemp(filepath.Dir(name), ".config-*.tmp")
	if errors.Is(err, fs.ErrPermission) || errors.Is(err, syscall.EROFS) {
		// the file can be writable in a directory that is not
		return os.WriteFile(name, data, info.Mode().Perm())
	}
	if err != nil {
		return err
	}
	defer os.Remove(tmp.Name())

	_, err = tmp.Write(data)
	if err == nil {
		err = tmp.Sync()
	}
	if closeErr := tmp.Close(); err == nil {
		err = closeErr
	}
	if err != nil {
		return err
	}

	keepOwner(tmp.Name(), info)
	if err := os.Chmod(tmp.Name(), info.Mode().Perm()); err != nil {
		return err
	}

	if err := os.Rename(tmp.Name(), name); err != nil {
		// a file that is a mount point of its own, as in a container, cannot be replaced
		return os.WriteFile(name, data, info.Mode().Perm())
	}

	return nil
}
