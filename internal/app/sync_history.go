package app

import (
	"cmp"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"time"

	"github.com/WhitenWhiten/topophany/internal/api"
	"github.com/WhitenWhiten/topophany/internal/config"
	"github.com/WhitenWhiten/topophany/internal/model"
	"github.com/WhitenWhiten/topophany/internal/secure"
	"github.com/WhitenWhiten/topophany/internal/store"
)

type historySyncResult struct {
	Submitted      int `json:"submitted"`
	OutsideWindow  int `json:"outside_window"`
	OtherContracts int `json:"other_contracts"`
}

func (a *App) syncHistory(ctx context.Context, args []string) error {
	f := a.flags("sync")
	from := f.String("from", "", "stopped source collector snapshot or data directory")
	to := f.String("to", "", "stopped destination collector data directory")
	filename := f.String("config", defaultTopologyPath(), "destination's reviewed topology")
	retention := f.Duration("retention", 24*time.Hour, "destination collector retention")
	maxHistory := f.Int("max-history", 20000, "destination raw history limit")
	maxReceipts := f.Int("max-receipts", 500000, "destination receipt limit")
	stateBytes := f.Int64("state-bytes", 128<<20, "destination state budget")
	rollupBytes := f.Int64("rollup-bytes", 32<<20, "destination rollup budget")
	since := f.String("since", "", "optional earliest original sample timestamp (RFC3339)")
	if err := parsed(f, args); err != nil {
		return err
	}
	if *from == "" || *to == "" || *retention < time.Minute || *retention > 30*24*time.Hour {
		return errors.New("sync requires source and destination collector directories and retention of 1m..720h")
	}
	now := a.now().UTC()
	earliest := now.Add(-*retention)
	if *since != "" {
		start, err := time.Parse(time.RFC3339, *since)
		if err != nil || start.After(now) {
			return errors.New("since must be an RFC3339 timestamp at or before now")
		}
		if start.After(earliest) {
			earliest = start
		}
	}
	c, err := config.Load(*filename)
	if err != nil {
		return err
	}
	sourceID, err := readSyncCollectorID(*from)
	if err != nil {
		return err
	}
	targetID, err := readSyncCollectorID(*to)
	if err != nil {
		return err
	}
	if sourceID == targetID {
		return errors.New("source and destination must have different collector identities")
	}
	tmp, err := os.MkdirTemp("", "topophany-history-sync-")
	if err != nil {
		return err
	}
	defer os.RemoveAll(tmp)
	unlock, err := secure.Lock(filepath.Join(*from, "writer.lock"))
	if err != nil {
		return errors.New("stop the source writer or use a completed collector snapshot")
	}
	_, _, _, copyErr := copyRecoveryData(ctx, *from, tmp, 1<<30)
	if err := errors.Join(copyErr, unlock()); err != nil {
		return err
	}
	opts := store.Options{ExpectedProject: c.Project, Now: func() time.Time { return now }, Observers: observerIDs(c), ObserverWeights: config.StorageWeights(c),
		Retention: *retention, MaxHistory: *maxHistory, MaxReceipts: *maxReceipts, MaxStateBytes: *stateBytes, RollupBytes: *rollupBytes}.WithTopology(c)
	readOptions := opts
	readOptions.Retention = 30 * 24 * time.Hour
	source, err := store.Open(tmp, readOptions)
	if err != nil {
		return err
	}
	if _, err := source.ValidateProject(c.Project); err != nil {
		_ = source.Close()
		return err
	}
	rows, _ := source.View()
	if err := source.Close(); err != nil {
		return err
	}
	batches, report, err := prepareHistorySync(ctx, c, rows, now, earliest)
	if err != nil {
		return err
	}
	target, err := store.Open(*to, opts)
	if err != nil {
		return err
	}
	defer target.Close()
	if target.CollectorID() != targetID {
		return errors.New("destination identity changed during sync")
	}
	if _, err := target.ValidateProject(c.Project); err != nil {
		return err
	}
	for _, b := range batches {
		if err := ctx.Err(); err != nil {
			return fmt.Errorf("after submitting %d samples: %w", report.Submitted, err)
		}
		if err := target.Put(b); err != nil {
			return fmt.Errorf("after submitting %d samples: %w", report.Submitted, err)
		}
		report.Submitted += len(b.Observations)
	}
	if err := target.Close(); err != nil {
		return err
	}
	return printJSON(a.Out, report)
}

func readSyncCollectorID(dir string) (string, error) {
	info, err := os.Lstat(dir)
	if err != nil || !info.IsDir() {
		return "", errors.New("sync requires existing collector directories")
	}
	lock, err := os.Lstat(filepath.Join(dir, "writer.lock"))
	if err != nil || !lock.Mode().IsRegular() {
		return "", errors.New("sync requires each collector's regular writer.lock marker")
	}
	raw, err := secure.PrivateRead(filepath.Join(dir, "collector-id"))
	if err != nil {
		return "", err
	}
	id := strings.TrimSpace(string(raw))
	if len(id) != 64 || strings.Trim(id, "0123456789abcdef") != "" {
		return "", errors.New("invalid collector identity")
	}
	return id, nil
}

func prepareHistorySync(ctx context.Context, c model.Config, rows []model.Observation, now, earliest time.Time) ([]model.Batch, historySyncResult, error) {
	revision := config.Revision(c)
	validator := api.New(c, "history-sync", nil, api.Auth{})
	validator.Now = func() time.Time { return now }
	validator.MaxSampleAge = now.Sub(earliest)
	slices.SortStableFunc(rows, func(a, b model.Observation) int {
		if order := cmp.Compare(a.Observer, b.Observer); order != 0 {
			return order
		}
		return a.SampledAt.Compare(b.SampledAt)
	})
	var report historySyncResult
	var batches []model.Batch
	var current *model.Batch
	var bytes int
	for i := range rows {
		if err := ctx.Err(); err != nil {
			return nil, report, err
		}
		v := &rows[i]
		v.ReceivedAt = time.Time{}
		schema := model.BatchSchema
		if v.Contract == "" {
			schema = 1
		}
		one := model.Batch{Schema: schema, Project: c.Project, Revision: revision, Observations: rows[i : i+1]}
		code, _ := validator.ValidateBatch(one, v.Observer)
		switch code {
		case "sample_time_out_of_range", "external_attempt_time_out_of_range", "external_report_time_out_of_range":
			report.OutsideWindow++
			continue
		case "observer_scope_violation", "contract_mismatch", "observation_contract_mismatch":
			report.OtherContracts++
			continue
		case "":
		default:
			return nil, report, fmt.Errorf("invalid retained sample %q: %s", secure.Text(v.ID), code)
		}
		raw, err := json.Marshal(v)
		if err != nil {
			return nil, report, err
		}
		if len(raw)+1 > (1<<20)-4096 {
			return nil, report, errors.New("retained history row exceeds the replay byte budget")
		}
		if current == nil || current.Schema != schema || current.Observations[0].Observer != v.Observer ||
			len(current.Observations) == 100 || bytes+len(raw)+1 > (1<<20)-4096 {
			batches = append(batches, model.Batch{Schema: schema, Project: c.Project, Revision: revision})
			current = &batches[len(batches)-1]
			bytes = 0
		}
		current.Observations = append(current.Observations, *v)
		bytes += len(raw) + 1
	}
	return batches, report, nil
}
