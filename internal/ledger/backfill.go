package ledger

import (
	"encoding/json"
	"errors"
	"slices"
	"sort"
	"time"

	"github.com/WhitenWhiten/topophany/internal/model"
	"github.com/WhitenWhiten/topophany/internal/secure"
)

// Backfill imports completed episodes without generating notification changes.
// The local collector owns any episode it is still judging.
func (l *Ledger) Backfill(records []model.IncidentRecord, since, now time.Time) (int, error) {
	if len(records) > MaxRecords+4096 {
		return 0, errors.New("source incident ledger exceeds its record limit")
	}
	l.writeMu.Lock()
	defer l.writeMu.Unlock()
	l.mu.Lock()
	defer l.mu.Unlock()
	next := With(l.records)
	inserted := 0
	for _, rec := range records {
		if err := valid(rec); err != nil {
			return 0, err
		}
		if rec.State != "closed" || rec.Closed.Before(since) || rec.Closed.After(now) || now.Sub(rec.Closed) > Retention {
			continue
		}
		overlap := slices.ContainsFunc(next.records, func(local model.IncidentRecord) bool {
			return local.ID == rec.ID && !rec.Closed.Before(local.Since) && (local.State != "closed" || !rec.Since.After(local.Closed))
		})
		if overlap {
			continue
		}
		rec.Checks = slices.Clone(rec.Checks)
		next.records = append(next.records, rec)
		inserted++
	}
	if inserted == 0 {
		return 0, nil
	}
	sort.SliceStable(next.records, func(i, j int) bool { return next.records[i].Opened.Before(next.records[j].Opened) })
	if len(next.records) > MaxRecords {
		return 0, errors.New("backfilled incident ledger exceeds its record budget; destination preserved")
	}
	if l.path != "" {
		raw, err := json.Marshal(disk{Schema: 1, Records: next.records})
		if err != nil {
			return 0, err
		}
		if len(raw) > maxBytes {
			return 0, errors.New("backfilled incident ledger exceeds its byte budget")
		}
		write := l.writeFile
		if write == nil {
			write = secure.AtomicWrite
		}
		if err = write(l.path, raw, 0600); err != nil {
			return 0, err
		}
	}
	l.records = next.records
	l.unwritten = false
	return inserted, nil
}
