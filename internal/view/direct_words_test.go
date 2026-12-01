package view

import (
	"strings"
	"testing"

	"github.com/WhitenWhiten/topophany/internal/model"
)

func TestDirectReportedVocabularyPreservesResourceOnlyWords(t *testing.T) {
	v := View{Snapshot: model.Snapshot{Topology: model.Config{Checks: []model.Check{{External: &model.ExternalBinding{Report: "resource"}}}}}}
	for _, key := range []string{"ready", "no_data", "scope", "counts"} {
		if v.DirectWord(key) != DirectText(key) {
			t.Fatalf("resource-only wording changed: %s", key)
		}
	}
	v.Snapshot.Topology.Checks = append(v.Snapshot.Topology.Checks, model.Check{External: &model.ExternalBinding{Report: "status"}})
	for _, key := range []string{"ready", "loading", "partial", "no_data", "samples_stale", "unavailable", "scope", "counts"} {
		got := v.DirectWord(key)
		if got == "" || strings.Contains(strings.ToLower(got), "resource") {
			t.Fatalf("reported %s wording: %q", key, got)
		}
	}
	for adapter, want := range map[string]string{"nezha": "Nezha direct", "uptime-kuma": "Uptime Kuma direct"} {
		if got := DirectConnection(SourcesStatus{Sources: []SourceStatus{{DirectSource: model.DirectSource{Adapter: adapter}}}}); got != want {
			t.Fatal(got)
		}
	}
	mixed := SourcesStatus{Sources: []SourceStatus{{DirectSource: model.DirectSource{Adapter: "beszel"}}, {DirectSource: model.DirectSource{Adapter: "uptime-kuma"}}}}
	if DirectConnection(mixed) != "Direct sources" {
		t.Fatal(DirectConnection(mixed))
	}
}
