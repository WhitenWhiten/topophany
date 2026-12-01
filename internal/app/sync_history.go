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
	"github.com/WhitenWhiten/topophany/internal/bootstrap"
	"github.com/WhitenWhiten/topophany/internal/config"
	"github.com/WhitenWhiten/topophany/internal/ledger"
	"github.com/WhitenWhiten/topophany/internal/model"
	"github.com/WhitenWhiten/topophany/internal/rollup"
	"github.com/WhitenWhiten/topophany/internal/secure"
	"github.com/WhitenWhiten/topophany/internal/store"
)

type historySyncResult struct {
	ArchiveBuckets   int `json:"archive_buckets_added,omitempty"`
	ArchiveConflicts int `json:"archive_conflicts,omitempty"`
	IncidentSkipped  int `json:"incidents_skipped,omitempty"`
	Incidents        int `json:"closed_incidents_added,omitempty"`
	Submitted        int `json:"submitted"`
	OutsideWindow    int `json:"outside_window"`
	OtherContracts   int `json:"other_contracts"`
}

func (a *App) syncHistory(ctx context.Context, args []string) error {
	f := a.flags("sync")
	live := f.Bool("live", false, "apply to a running destination collector")
	wait := f.Duration("wait", time.Minute, "maximum wait for a live snapshot or sync receipt")
	authoritative := f.Bool("prefer-source-archive", false, "use the source for conflicting sealed buckets of equal width")
	from := f.String("from", "", "source snapshot or collector data directory (live sources require --backup-dir)")
	to := f.String("to", "", "destination collector data directory (use --live while running)")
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
	if *wait < time.Second || *wait > 10*time.Minute {
		return errors.New("sync wait must be 1s..10m")
	}
	now := a.now().UTC()
	var sinceTime time.Time
	if *since != "" {
		start, err := time.Parse(time.RFC3339, *since)
		if err != nil || start.After(now) {
			return errors.New("since must be an RFC3339 timestamp at or before now")
		}
		sinceTime = start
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
	request := replicaRequest{Source: sourceID, Target: targetID, Project: c.Project, Revision: config.Revision(c), Since: sinceTime, PreferSource: *authoritative}
	request.ID, err = secure.Token()
	if err != nil {
		return err
	}
	parent := ""
	if *live {
		parent = *to
	}
	stage, err := os.MkdirTemp(parent, ".replica-stage-")
	if err != nil {
		return err
	}
	defer os.RemoveAll(stage)
	if err = bootstrap.RestrictPrivateDirectory(ctx, stage); err != nil {
		return err
	}
	src := *from
	unlock, err := secure.Lock(filepath.Join(src, "writer.lock"))
	if errors.Is(err, secure.ErrLocked) {
		receipt, e := awaitLiveBackup(ctx, src, *wait)
		if e != nil {
			return e
		}
		src = receipt.Path
		unlock, err = secure.Lock(filepath.Join(src, "writer.lock"))
	}
	if err != nil {
		return err
	}
	err = errors.Join(copyReplicaFiles(ctx, src, stage), unlock())
	if err != nil {
		return err
	}
	if *live {
		result, err := submitReplica(ctx, *to, stage, request, *wait)
		if err != nil {
			_ = printJSON(a.Out, result)
			return err
		}
		return printJSON(a.Out, result)
	}
	opts := store.Options{ExpectedProject: c.Project, Now: func() time.Time { return now }, Observers: observerIDs(c), ObserverWeights: config.StorageWeights(c),
		Retention: *retention, MaxHistory: *maxHistory, MaxReceipts: *maxReceipts, MaxStateBytes: *stateBytes, RollupBytes: *rollupBytes}.WithTopology(c)
	target, err := store.Open(*to, opts)
	if err != nil {
		return err
	}
	defer target.Close()
	book, err := ledger.Open(filepath.Join(*to, "incidents.json"))
	if err != nil {
		return err
	}
	result, err := importReplica(ctx, stage, request, c, target, book, now, *retention)
	if err != nil {
		_ = printJSON(a.Out, result)
		return err
	}
	if err = target.Close(); err != nil {
		return err
	}
	return printJSON(a.Out, result)
}

func importReplica(ctx context.Context, stage string, request replicaRequest, c model.Config, target *store.Store, book *ledger.Ledger, now time.Time, retention time.Duration) (historySyncResult, error) {
	var result historySyncResult
	if request.Project != c.Project || request.Revision != config.Revision(c) || request.Target != target.CollectorID() || request.Target == request.Source || request.Since.After(now) {
		return result, errors.New("sync collector identity, topology or time window changed")
	}
	// Opening a source copy must preserve every retained source row, independently
	// of the receiver's quotas. The staging copy is bounded to 1 GiB.
	opts := store.Options{ExpectedProject: c.Project, Now: func() time.Time { return now }, Retention: 30 * 24 * time.Hour,
		MaxHistory: 1 << 30, MaxReceipts: 1 << 30, RollupBytes: rollup.MaxLimit}.WithTopology(c)
	source, err := store.Open(stage, opts)
	if err != nil {
		return result, err
	}
	defer source.Close()
	if source.CollectorID() != request.Source {
		return result, errors.New("source identity changed during sync")
	}
	if _, err := source.ValidateProject(c.Project); err != nil {
		return result, err
	}
	if _, err := target.ValidateProject(c.Project); err != nil {
		return result, err
	}
	sourceBook, err := ledger.Open(filepath.Join(stage, "incidents.json"))
	if err != nil {
		return result, err
	}
	rows, _ := source.View()
	earliest := now.Add(-retention)
	if request.Since.After(earliest) {
		earliest = request.Since
	}
	batches, result, err := prepareHistorySync(ctx, c, rows, now, earliest)
	if err != nil {
		return result, err
	}
	for _, batch := range batches {
		if err = ctx.Err(); err == nil {
			err = target.Put(batch)
		}
		if err != nil {
			return result, fmt.Errorf("after submitting %d samples: %w", result.Submitted, err)
		}
		result.Submitted += len(batch.Observations)
	}
	result.ArchiveBuckets, result.ArchiveConflicts, err = target.Backfill(source, request.Since, now, request.PreferSource)
	if err == nil && book != nil {
		records := sourceBook.Records()
		result.Incidents, err = book.Backfill(records, request.Since, now)
		result.IncidentSkipped = len(records) - result.Incidents
	}
	return result, err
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
	raw, err := readCollectorIPC(dir, filepath.Join(dir, "collector-id"))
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
