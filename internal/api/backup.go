package api

import (
	"errors"
	"path/filepath"

	"github.com/WhitenWhiten/topophany/internal/model"
	"github.com/WhitenWhiten/topophany/internal/secure"
)

// CaptureBackup takes a consistent view while new ingestion and ledger
// judgments wait. Streaming the checkpoint to disk happens after release.
func (s *Server) CaptureBackup(alerts func() ([]byte, error)) (func(string) error, error) {
	if s.Store == nil {
		return nil, errors.New("collector storage is unavailable")
	}
	s.reloadMu.Lock()
	defer s.reloadMu.Unlock()
	writeCheckpoint, err := s.Store.CaptureBackup()
	if err != nil {
		return nil, err
	}
	var incidents, queue []byte
	if s.Ledger != nil {
		incidents, err = s.Ledger.BackupData()
		if err != nil {
			return nil, err
		}
	}
	if alerts != nil {
		queue, err = alerts()
		if err != nil {
			return nil, err
		}
	}
	return func(dir string) error {
		if err := writeCheckpoint(dir); err != nil {
			return err
		}
		for _, item := range []struct {
			name string
			data []byte
		}{
			{"writer.lock", []byte{}}, {"incidents.json", incidents}, {"alert-queue.json", queue},
		} {
			if item.data != nil {
				if err := secure.AtomicWrite(filepath.Join(dir, item.name), item.data, 0600); err != nil {
					return err
				}
			}
		}
		return nil
	}, nil
}

// WithHistoryConfig keeps the topology and its storage rules consistent for a
// local replica import. Ingestion and read requests may continue.
func (s *Server) WithHistoryConfig(importHistory func(model.Config) error) error {
	s.reloadMu.RLock()
	defer s.reloadMu.RUnlock()
	return importHistory(s.generation().config)
}
