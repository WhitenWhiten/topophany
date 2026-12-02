//go:build !linux && !darwin

package management

import (
	"errors"
	"os"
)

const localReadFlags = os.O_RDONLY

func checkOwner(os.FileInfo, bool, bool) error {
	return errors.New("management_platform_not_supported")
}
