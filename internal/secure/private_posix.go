//go:build !windows

package secure

import (
	"errors"
	"os"
)

func checkPrivateFile(_ *os.File, info os.FileInfo) error {
	if info.Mode().Perm()&0077 != 0 {
		return errors.New("credential permissions must be 0600 or stricter")
	}
	return nil
}

func createWriteTemp(dir string, _ os.FileMode) (*os.File, error) {
	return os.CreateTemp(dir, ".topophany-*")
}
