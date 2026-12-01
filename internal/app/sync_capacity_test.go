package app

import (
	"encoding/json"
	"path/filepath"
	"testing"
	"time"

	"github.com/WhitenWhiten/topophany/internal/config"
	"github.com/WhitenWhiten/topophany/internal/model"
	"github.com/WhitenWhiten/topophany/internal/store"
	"github.com/WhitenWhiten/topophany/internal/testkit"
)

func TestHistorySyncWithSmallerTarget(t *testing.T) {
	c := testkit.Config()
	now := time.Now().UTC().Truncate(time.Second)
	path := filepath.Join(t.TempDir(), "topology.json")
	saveConfig(t, path, c)
	src, dst := t.TempDir(), t.TempDir()
	opts := store.Options{}.WithTopology(c)
	s, e := store.Open(src, opts)
	if e != nil {
		t.Fatal(e)
	}
	var rows []model.Observation
	for i := 1; i <= 100; i++ {
		rows = append(rows, testkit.Observation(c, "home-http", uint64(i), now.Add(-time.Hour+time.Duration(i)*time.Second), "ok"))
	}
	if e = s.Put(model.Batch{Schema: model.BatchSchema, Project: c.Project, Revision: config.Revision(c), Observations: rows}); e != nil {
		t.Fatal(e)
	}
	retained, _ := s.View()
	if len(retained) != 100 {
		t.Fatalf("fixture: only %d source rows", len(retained))
	}
	if e = s.Close(); e != nil {
		t.Fatal(e)
	}
	destOpts := opts
	destOpts.MaxHistory = 10
	d, e := store.Open(dst, destOpts)
	if e != nil {
		t.Fatal(e)
	}
	if e = d.Close(); e != nil {
		t.Fatal(e)
	}
	t.Setenv("TMPDIR", filepath.Join(dst, "no-system-temp"))
	out, _, e := invoke("", "sync", "--from", src, "--to", dst, "--config", path, "--max-history", "10")
	if e != nil {
		t.Fatal(e)
	}
	var result historySyncResult
	if e = json.Unmarshal([]byte(out), &result); e != nil {
		t.Fatal(e)
	}
	// Receipts retain identity even after the destination raw quota discarded
	// most imported rows; repeating the import must not count those rows again.
	if _, _, err := invoke("", "sync", "--from", src, "--to", dst, "--config", path, "--max-history", "10"); err != nil {
		t.Fatal(err)
	}
	d, e = store.Open(dst, destOpts)
	if e != nil {
		t.Fatal(e)
	}
	defer d.Close()
	stat, _, _ := d.Rollups("home-http", config.Contracts(c)["home-http"], now.Add(-24*time.Hour), 5*time.Minute, now.Add(time.Second))
	t.Logf("source_retained=%d submitted=%d outside=%d incompatible=%d target_rollup_samples=%d", len(retained), result.Submitted, result.OutsideWindow, result.OtherContracts, stat.Samples)
	if result.Submitted != len(retained) || stat.Samples != int64(len(retained)) {
		t.Error("eligible source rows dropped before backfill")
	}
}
