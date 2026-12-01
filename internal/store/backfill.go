package store

import (
	"errors"
	"time"
)

// Backfill persists imported buckets before acknowledging the operation.
// Live readers keep the same rollup store throughout.
func (s *Store) Backfill(source *Store, since, now time.Time, preferSource bool) (int, int, error) {
	s.commitMu.Lock()
	defer s.commitMu.Unlock()
	s.mu.Lock()
	defer s.mu.Unlock()
	s.waitDurable()
	if s.closed {
		return 0, 0, errors.New("store closed")
	}
	if s.poisoned != nil {
		return 0, 0, s.poisoned
	}
	copied, conflicts, err := s.rollups.Backfill(source.rollups, since, now.Add(-s.options.Retention-30*time.Second), now, preferSource)
	if err != nil {
		return copied, conflicts, err
	}
	if copied > 0 {
		if err := s.checkpoint(); err != nil {
			s.poisoned = err
			return copied, conflicts, err
		}
		s.version++
	}
	return copied, conflicts, nil
}
