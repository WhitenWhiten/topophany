//go:build !windows

package app

import (
	"context"
	"errors"
)

func runWindowsService(context.Context, string, func(context.Context, func()) error) error {
	return errors.New("Windows Service Control Manager is available only on Windows")
}
