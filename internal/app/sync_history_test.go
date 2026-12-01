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

func TestHistorySyncBackfillsRetainedObservationsIdempotently(t *testing.T) {
	c := testkit.Config()
	configPath := filepath.Join(t.TempDir(), "topology.json")
	saveConfig(t, configPath, c)
	source, target := t.TempDir(), t.TempDir()
	now := time.Now().UTC()
	samples := []model.Observation{
		testkit.Observation(c, "home-http", 1, now.Add(-48*time.Hour), "ok"),
		testkit.Observation(c, "home-http", 2, now.Add(-2*time.Minute), "ok"),
		testkit.Observation(c, "home-http", 3, now.Add(-time.Minute), "fail"),
	}
	write := func(dir string, rows []model.Observation) string {
		t.Helper()
		st, err := store.Open(dir, store.Options{Retention: 72 * time.Hour}.WithTopology(c))
		if err != nil {
			t.Fatal(err)
		}
		if err := st.Put(model.Batch{Schema: model.BatchSchema, Project: c.Project, Revision: config.Revision(c), Observations: rows}); err != nil {
			_ = st.Close()
			t.Fatal(err)
		}
		if err := st.Close(); err != nil {
			t.Fatal(err)
		}
		return st.CollectorID()
	}
	write(source, samples)
	destID := write(target, samples[1:2])
	for range 2 {
		out, _, err := invoke("", "sync", "--config", configPath, "--from", source, "--to", target)
		if err != nil {
			t.Fatal(err)
		}
		var report historySyncResult
		if err := json.Unmarshal([]byte(out), &report); err != nil || report.Submitted != 2 || report.OutsideWindow != 1 {
			t.Fatalf("unexpected sync report %s: %v", out, err)
		}
	}
	st, err := store.Open(target, store.Options{}.WithTopology(c))
	if err != nil {
		t.Fatal(err)
	}
	defer st.Close()
	rows, _ := st.View()
	if st.CollectorID() != destID || len(rows) != 2 || rows[1].ID != samples[2].ID || !rows[1].SampledAt.Equal(samples[2].SampledAt) {
		t.Fatal("replay changed identity, timestamps or receipt count", rows)
	}
}
