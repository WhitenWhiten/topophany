package app

import (
	"path/filepath"
	"testing"
	"time"

	"github.com/WhitenWhiten/topophany/internal/api"
	"github.com/WhitenWhiten/topophany/internal/config"
	"github.com/WhitenWhiten/topophany/internal/ledger"
	"github.com/WhitenWhiten/topophany/internal/model"
	"github.com/WhitenWhiten/topophany/internal/store"
	"github.com/WhitenWhiten/topophany/internal/testkit"
)

func TestLiveCollectorBackupPreservesCapturedState(t *testing.T) {
	c := testkit.Config()
	now := time.Now().UTC()
	opts := store.Options{Now: func() time.Time { return now }}.WithTopology(c)
	source, err := store.Open(t.TempDir(), opts)
	if err != nil {
		t.Fatal(err)
	}
	defer source.Close()
	backend := api.New(c, "test", source, api.Auth{})
	backend.Ledger = ledger.New()
	add := func(n uint64, at time.Time) {
		t.Helper()
		v := testkit.Observation(c, "home-http", n, at, "ok")
		if err := source.Put(model.Batch{Schema: model.BatchSchema, Project: c.Project, Revision: config.Revision(c), Observations: []model.Observation{v}}); err != nil {
			t.Fatal(err)
		}
	}
	add(1, now.Add(-time.Minute))
	target, err := publishCollectorBackup(t.TempDir(), now, func() (func(string) error, error) {
		write, err := backend.CaptureBackup(nil)
		if err != nil {
			return nil, err
		}
		add(2, now.Add(-time.Second))
		return write, nil
	})
	if err != nil {
		t.Fatal(err)
	}
	backup, err := store.Open(target, opts)
	if err != nil {
		t.Fatal(err)
	}
	defer backup.Close()
	rows, _ := backup.View()
	if len(rows) != 1 || rows[0].Sequence != 1 || backup.CollectorID() != source.CollectorID() {
		t.Fatal("live backup lost identity or captured later writes", rows)
	}
	if _, err = ledger.Open(filepath.Join(target, "incidents.json")); err != nil {
		t.Fatal("backup ledger cannot be opened", err)
	}
}
