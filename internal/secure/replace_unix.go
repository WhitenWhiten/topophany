//go:build linux || darwin || freebsd || openbsd

package secure

import "os"

func replaceFile(from, to string) error { return os.Rename(from, to) }
