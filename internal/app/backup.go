package app

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"time"

	"github.com/WhitenWhiten/topophany/internal/api"
	"github.com/WhitenWhiten/topophany/internal/secure"
)

func publishCollectorBackup(dir string, now time.Time, capture func() (func(string) error, error)) (string, error) {
	if err := secure.MkdirAll(dir, 0700); err != nil {
		return "", err
	}
	stage, err := os.MkdirTemp(dir, ".backup-")
	if err != nil {
		return "", err
	}
	defer os.RemoveAll(stage)
	write, err := capture()
	if err != nil {
		return "", err
	}
	if err = write(stage); err != nil {
		return "", err
	}
	target := filepath.Join(dir, "backup-"+now.UTC().Format("20060102T150405.000000000Z"))
	if err = os.Rename(stage, target); err != nil {
		return "", err
	}
	return target, secure.SyncDir(dir)
}

func (a *App) runCollectorBackups(ctx context.Context, backend *api.Server, alertSnapshot func() ([]byte, error), dir string, every time.Duration) {
	tick := time.NewTicker(every)
	defer tick.Stop()
	for ctx.Err() == nil {
		path, err := publishCollectorBackup(dir, a.now(), func() (func(string) error, error) {
			return backend.CaptureBackup(alertSnapshot)
		})
		if err != nil {
			fmt.Fprintf(a.Err, "collector backup failed: %v\n", err)
		} else {
			fmt.Fprintf(a.Err, "collector backup written to %s\n", path)
		}
		select {
		case <-ctx.Done():
			return
		case <-tick.C:
		}
	}
}
