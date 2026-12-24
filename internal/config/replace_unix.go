// Copyright (c) 2021 - 2026, Ludvig Lundgren and the autobrr contributors.
// SPDX-License-Identifier: GPL-2.0-or-later

//go:build !windows

package config

import (
	"os"
	"syscall"
)

// keepOwner is best effort: only root may give a file to another user.
func keepOwner(name string, info os.FileInfo) {
	if stat, ok := info.Sys().(*syscall.Stat_t); ok {
		_ = os.Chown(name, int(stat.Uid), int(stat.Gid))
	}
}
