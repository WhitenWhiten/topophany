package app

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/WhitenWhiten/topophany/internal/api"
	"github.com/WhitenWhiten/topophany/internal/bootstrap"
	"github.com/WhitenWhiten/topophany/internal/secure"
)

const backupRequestFile = "backup-request.json"
const backupResultFile = "backup-result.json"

type backupReceipt struct {
	ID   string `json:"id"`
	Path string `json:"path,omitempty"`
	Code string `json:"code,omitempty"`
}

func publishCollectorBackup(dir string, now time.Time, capture func() (func(string) error, error)) (string, error) {
	if err := secure.MkdirAll(dir, 0700); err != nil {
		return "", err
	}
	stage, err := os.MkdirTemp(dir, ".backup-")
	if err != nil {
		return "", err
	}
	defer os.RemoveAll(stage)
	if err = bootstrap.RestrictPrivateDirectory(context.Background(), stage); err != nil {
		return "", err
	}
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

func (a *App) runCollectorBackups(ctx context.Context, backend *api.Server, alertSnapshot func() ([]byte, error), dir, data string, every time.Duration) {
	tick := time.NewTicker(every)
	defer tick.Stop()
	requests := time.NewTicker(time.Second)
	defer requests.Stop()
	backup := func() (string, error) {
		path, err := publishCollectorBackup(dir, a.now(), func() (func(string) error, error) {
			return backend.CaptureBackup(alertSnapshot)
		})
		if err != nil {
			fmt.Fprintf(a.Err, "collector backup failed: %v\n", err)
		} else {
			fmt.Fprintf(a.Err, "collector backup written to %s\n", path)
		}
		return path, err
	}
	backup()
	for ctx.Err() == nil {
		select {
		case <-ctx.Done():
			return
		case <-tick.C:
			backup()
		case <-requests.C:
			a.completeBackupRequest(data, backup)
		}
	}
}

func readBackupReceipt(path string) (backupReceipt, error) {
	var receipt backupReceipt
	raw, err := readCollectorIPC(filepath.Dir(path), path)
	if err == nil {
		err = secure.Decode(bytes.NewReader(raw), &receipt, 16<<10)
	}
	if err == nil && (len(receipt.ID) != 64 || strings.Trim(receipt.ID, "0123456789abcdef") != "") {
		err = errors.New("invalid backup request identity")
	}
	return receipt, err
}

func publishBackupReceipt(path string, receipt backupReceipt) error {
	raw, err := json.Marshal(receipt)
	if err != nil {
		return err
	}
	return secure.AtomicWrite(path, raw, 0600)
}

func requestBackup(data string) (backupReceipt, func() error, error) {
	if data == "" {
		return backupReceipt{}, nil, errors.New("backup requires --data for a running collector with --backup-dir")
	}
	root, err := os.Lstat(data)
	if err != nil || !root.IsDir() {
		return backupReceipt{}, nil, errors.New("backup data must be an existing collector directory")
	}
	if marker, err := os.Lstat(filepath.Join(data, "writer.lock")); err != nil || !marker.Mode().IsRegular() {
		return backupReceipt{}, nil, errors.New("backup requires the collector's writer.lock marker")
	}
	requestPath := filepath.Join(data, backupRequestFile)
	unlock, err := secure.Lock(requestPath + ".lock")
	if err != nil {
		return backupReceipt{}, nil, err
	}
	if err = prepareCollectorIPC(context.Background(), data, requestPath+".lock"); err != nil {
		unlock()
		return backupReceipt{}, nil, err
	}
	receipt, err := readBackupReceipt(requestPath)
	existing := err == nil
	if errors.Is(err, os.ErrNotExist) {
		receipt.ID, err = secure.Token()
		if err == nil {
			err = publishBackupRequest(data, requestPath, receipt)
		}
	}
	if err == nil && existing {
		// Also repair a valid request left pending by an older administrator-only
		// writer, so retrying after an upgrade does not wait forever.
		err = prepareCollectorIPC(context.Background(), data, requestPath)
		if errors.Is(err, os.ErrNotExist) {
			err = nil
		}
	}
	if err != nil {
		unlock()
		return backupReceipt{}, nil, err
	}
	return receipt, unlock, nil
}

func (a *App) completeBackupRequest(data string, backup func() (string, error)) {
	requestPath := filepath.Join(data, backupRequestFile)
	receipt, err := readBackupReceipt(requestPath)
	if err != nil {
		return
	}
	resultPath := filepath.Join(data, backupResultFile)
	if previous, err := readBackupReceipt(resultPath); err != nil || previous.ID != receipt.ID {
		receipt.Path, err = backup()
		if err != nil {
			receipt.Code = "backup_failed"
		}
		if err := publishBackupReceipt(resultPath, receipt); err != nil {
			fmt.Fprintln(a.Err, "collector could not record the backup receipt")
			return
		}
	}
	_ = os.Remove(requestPath)
}

func (a *App) backup(ctx context.Context, args []string) error {
	f := a.flags("backup")
	data := f.String("data", "", "data directory of a running collector configured with --backup-dir")
	wait := f.Duration("wait", 30*time.Second, "maximum wait for the backup (1s..5m)")
	if err := parsed(f, args); err != nil {
		return err
	}
	if *wait < time.Second || *wait > 5*time.Minute {
		return errors.New("backup wait must be 1s..5m")
	}
	receipt, err := awaitLiveBackup(ctx, *data, *wait)
	if err != nil {
		return err
	}
	return printJSON(a.Out, receipt)
}

func awaitLiveBackup(ctx context.Context, data string, wait time.Duration) (backupReceipt, error) {
	request, unlock, err := requestBackup(data)
	if err != nil {
		return backupReceipt{}, err
	}
	defer unlock()
	ctx, cancel := context.WithTimeout(ctx, wait)
	defer cancel()
	tick := time.NewTicker(200 * time.Millisecond)
	defer tick.Stop()
	for {
		receipt, err := readBackupReceipt(filepath.Join(data, backupResultFile))
		if err == nil && receipt.ID == request.ID {
			if receipt.Code != "" {
				return backupReceipt{}, errors.New("collector could not complete the backup")
			}
			return receipt, nil
		}
		select {
		case <-ctx.Done():
			return backupReceipt{}, errors.New("backup is pending. Check the live collector's --backup-dir and logs")
		case <-tick.C:
		}
	}
}

// Set ownership/ACLs before publication: the daemon never observes a request
// that only the submitting administrator can read.
func publishBackupRequest(data, path string, receipt backupReceipt) error {
	stage, err := os.MkdirTemp(data, ".backup-request-")
	if err != nil {
		return err
	}
	defer os.RemoveAll(stage)
	if err = bootstrap.RestrictPrivateDirectory(context.Background(), stage); err != nil {
		return err
	}
	temp := filepath.Join(stage, "request.json")
	if err = publishBackupReceipt(temp, receipt); err != nil {
		return err
	}
	if err = prepareCollectorIPC(context.Background(), data, temp); err != nil {
		return err
	}
	if err = os.Rename(temp, path); err != nil {
		return err
	}
	return secure.SyncDir(data)
}
