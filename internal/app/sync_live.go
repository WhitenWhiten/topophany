package app

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"io"
	"os"
	"path/filepath"
	"time"

	"github.com/WhitenWhiten/topophany/internal/bootstrap"
	"github.com/WhitenWhiten/topophany/internal/secure"
)

const replicaInbox = "replica-sync-request"
const replicaResult = "replica-sync-result.json"

type replicaRequest struct {
	ID, Source, Target, Project, Revision string
	Since                                 time.Time
	PreferSource                          bool
}
type replicaReceipt struct {
	ID     string
	Result historySyncResult
	Error  string `json:",omitempty"`
	Failed bool
}

func readReplicaFile(path string, into any) error {
	raw, err := readCollectorIPC(filepath.Dir(path), path)
	if err != nil {
		return err
	}
	return secure.Decode(bytes.NewReader(raw), into, 16<<10)
}

func writeReplicaFile(path string, value any) error {
	raw, err := json.Marshal(value)
	if err != nil {
		return err
	}
	return secure.AtomicWrite(path, raw, 0600)
}

// Only the fixed collector files are copied. A local inbox cannot cause the
// service to open an operator-selected path or follow a link outside the inbox.
func copyReplicaFiles(ctx context.Context, from, to string) error {
	root, err := os.OpenRoot(from)
	if err != nil {
		return err
	}
	defer root.Close()
	budget := int64(1 << 30)
	for _, name := range []string{"collector-id", "checkpoint.json", "journal.jsonl", "incidents.json"} {
		info, err := root.Lstat(name)
		if errors.Is(err, os.ErrNotExist) && name != "collector-id" {
			continue
		}
		if err != nil {
			return err
		}
		if !info.Mode().IsRegular() || info.Size() > budget {
			return errors.New("invalid replica snapshot file or size")
		}
		input, err := root.Open(name)
		if err != nil {
			return err
		}
		opened, err := input.Stat()
		if err != nil || !os.SameFile(info, opened) {
			input.Close()
			return errors.New("replica snapshot changed during copy")
		}
		var n int64
		err = secure.AtomicWriteStreamMeasured(filepath.Join(to, name), 0600, nil, func(output io.WriteSeeker) error {
			var copyErr error
			n, copyErr = io.Copy(output, recoveryReader{ctx, io.LimitReader(input, info.Size()+1)})
			if copyErr == nil && n != info.Size() {
				copyErr = errors.New("replica snapshot size changed")
			}
			return copyErr
		})
		err = errors.Join(err, input.Close())
		if err != nil {
			return err
		}

		budget -= n
	}
	return secure.SyncDir(to)
}

func submitReplica(parent context.Context, data, stage string, request replicaRequest, wait time.Duration) (historySyncResult, error) {
	var empty historySyncResult
	unlock, err := secure.Lock(filepath.Join(data, "replica-sync.lock"))
	if err != nil {
		return empty, err
	}
	defer unlock()
	if err = prepareCollectorIPC(parent, data, filepath.Join(data, "replica-sync.lock")); err != nil {
		return empty, err
	}
	if err = writeReplicaFile(filepath.Join(stage, "request.json"), request); err != nil {
		return empty, err
	}
	if err = prepareCollectorIPC(parent, data, stage); err != nil {
		return empty, err
	}
	if err = os.Rename(stage, filepath.Join(data, replicaInbox)); err != nil {
		return empty, err
	}
	if err = secure.SyncDir(data); err != nil {
		return empty, err
	}
	ctx, cancel := context.WithTimeout(parent, wait)
	defer cancel()
	tick := time.NewTicker(200 * time.Millisecond)
	defer tick.Stop()
	for {
		var receipt replicaReceipt
		if readReplicaFile(filepath.Join(data, replicaResult), &receipt) == nil && receipt.ID == request.ID {
			if receipt.Failed {
				if receipt.Error != "" {
					return receipt.Result, errors.New(receipt.Error)
				}
				return receipt.Result, errors.New("collector refused sync; see its local log")
			}
			return receipt.Result, nil
		}
		select {
		case <-tick.C:
		case <-ctx.Done():
			return empty, errors.New("sync receipt pending in the destination collector directory")
		}
	}
}

func consumeReplica(ctx context.Context, data string, apply func(string, replicaRequest) (historySyncResult, error)) error {
	dir := filepath.Join(data, replicaInbox)
	st, err := os.Lstat(dir)
	if errors.Is(err, os.ErrNotExist) {
		return nil
	}
	if err != nil || !st.IsDir() {
		return errors.New("invalid replica sync inbox")
	}
	var req replicaRequest
	if err := readReplicaFile(filepath.Join(dir, "request.json"), &req); err != nil {
		return err
	}
	// The scratch container has only its data volume. A single writer owns
	// this request. A retry removes its interrupted copy before opening it.
	scratch := filepath.Join(data, ".replica-work-"+secure.Hash(req.ID))
	if err := os.RemoveAll(scratch); err != nil {
		return err
	}
	receiptPath := filepath.Join(data, replicaResult)
	var old replicaReceipt
	if readReplicaFile(receiptPath, &old) == nil && old.ID == req.ID {
		return os.RemoveAll(dir)
	}
	if err := os.Mkdir(scratch, 0700); err != nil {
		return err
	}
	if err := bootstrap.RestrictPrivateDirectory(ctx, scratch); err != nil {
		return errors.Join(err, os.RemoveAll(scratch))
	}
	var result historySyncResult
	if err = copyReplicaFiles(ctx, dir, scratch); err == nil {
		result, err = apply(scratch, req)
	}
	if cleanup := os.RemoveAll(scratch); cleanup != nil {
		return errors.Join(err, cleanup)
	}
	if ctx.Err() != nil {
		return ctx.Err()
	}
	message := ""
	if err != nil {
		message = err.Error()
	}
	if writeErr := writeReplicaFile(receiptPath, replicaReceipt{ID: req.ID, Result: result, Failed: err != nil, Error: message}); writeErr != nil {
		return writeErr
	}
	return errors.Join(err, os.RemoveAll(dir))
}
