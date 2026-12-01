package store

import (
	"errors"
	"io"
	"maps"
	"os"
	"path/filepath"
	"slices"

	"github.com/WhitenWhiten/topophany/internal/ioaccount"
	"github.com/WhitenWhiten/topophany/internal/model"
	"github.com/WhitenWhiten/topophany/internal/secure"
)

// Called with mu held. At most one detached checkpoint exists. Observation
// values and heartbeat payloads are immutable after admission; containers and
// mutable rollups are copied. The WAL's byte boundary names exactly this state.
func (s *Store) startCheckpoint() {
	if s.checkpointDone != nil {
		return
	}
	s.settled = s.options.Now()
	s.rollups.Settle(s.settled)
	snapshot := s.freezeCheckpoint()
	boundary := s.bytes
	done := make(chan struct{})
	s.checkpointDone = done
	go func() {
		err := snapshot.writeCheckpoint(filepath.Join(s.dir, "checkpoint.json"))
		s.commitMu.Lock()
		s.mu.Lock()
		if err == nil {
			s.checkpointSize = snapshot.checkpointSize
			err = s.retainJournalTail(boundary)
		}
		if err != nil {
			s.poisoned = err
		}
		s.checkpointDone = nil
		close(done)
		s.mu.Unlock()
		s.commitMu.Unlock()
	}()
}

// The store mutex protects the containers until they have been detached.
func (s *Store) freezeCheckpoint() *Store {
	snapshot := &Store{
		rows: slices.Clone(s.rows), tails: make(map[string][]model.Observation, len(s.tails)),
		carries: maps.Clone(s.carries), seen: maps.Clone(s.seen), beats: maps.Clone(s.beats),
		floors: maps.Clone(s.floors), floorAt: maps.Clone(s.floorAt), rollups: s.rollups.Clone(),
		format: s.format, external: model.CloneExternalState(s.external), collectorID: s.collectorID,
	}
	for k, tail := range s.tails {
		snapshot.tails[k] = slices.Clone(tail)
	}
	return snapshot
}

// CaptureBackup detaches a durable point in the store's history. The returned
// writer publishes a standalone checkpoint and identity in a new staging
// directory without keeping any lock on the live store.
func (s *Store) CaptureBackup() (func(string) error, error) {
	s.mu.Lock()
	if s.closed || s.poisoned != nil {
		s.mu.Unlock()
		return nil, errors.New("live collector storage is unavailable")
	}
	at := s.options.Now()
	copy := s.freezeCheckpoint()
	s.mu.Unlock()
	return func(dir string) error {
		copy.rollups.Settle(at)
		if err := secure.AtomicWrite(filepath.Join(dir, "collector-id"), []byte(copy.collectorID+"\n"), 0600); err != nil {
			return err
		}
		return copy.writeCheckpoint(filepath.Join(dir, "checkpoint.json"))
	}, nil
}

// copyJournalTail is the suffix copy. Tests pause it to prove readers are
// not waiting on that IO.
var copyJournalTail = io.Copy

// The durable checkpoint covers [0,boundary). Replace the WAL atomically with
// only the suffix appended while it was written. A crash before replacement
// replays the old prefix idempotently; after replacement every new ACKed sample
// is still present. Never truncate the live journal to the captured boundary.
// Called with commitMu and mu held. commitMu keeps writers out, so the copy
// itself does not hold mu.
func (s *Store) retainJournalTail(boundary int64) error {
	tail := s.bytes - boundary
	if tail < 0 {
		return errors.New("checkpoint journal boundary moved")
	}
	file := s.file
	path := filepath.Join(s.dir, "journal.jsonl")
	s.mu.Unlock()
	closed := false
	err := secure.AtomicWriteStreamMeasured(path, 0600, &ioaccount.Journal, func(w io.WriteSeeker) error {
		_, err := copyJournalTail(w, io.NewSectionReader(file, boundary, tail))
		if err != nil {
			return err
		}
		// Windows replacement requires closing the original handle first. The old
		// WAL remains durable if publication of its replacement fails.
		closed = true
		return file.Close()
	})
	if !closed {
		_ = file.Close()
	}
	reopened, openErr := os.OpenFile(path, os.O_RDWR, 0600)
	var seekErr error
	if openErr == nil {
		_, seekErr = reopened.Seek(0, io.SeekEnd)
	}
	s.mu.Lock()
	s.file = reopened
	if openErr != nil {
		return errors.Join(err, openErr)
	}
	if seekErr != nil {
		return errors.Join(err, seekErr)
	}
	if err == nil {
		s.bytes = tail
	}
	return err
}

// Wait without holding the store lock. Called with mu held and commitMu not
// held: the finisher takes commitMu before mu, so releasing mu lets it finish.
func (s *Store) waitCheckpoint() {
	for s.checkpointDone != nil {
		done := s.checkpointDone
		s.mu.Unlock()
		<-done
		s.mu.Lock()
	}
}

// waitDurable is waitCheckpoint for a caller that already holds commitMu.
// The finisher needs that lock, so both are released until it is done.
func (s *Store) waitDurable() {
	for s.checkpointDone != nil {
		done := s.checkpointDone
		s.mu.Unlock()
		s.commitMu.Unlock()
		<-done
		s.commitMu.Lock()
		s.mu.Lock()
	}
}
