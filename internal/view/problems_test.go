package view

import (
	"reflect"
	"testing"
	"time"

	"github.com/WhitenWhiten/topophany/internal/engine"
	"github.com/WhitenWhiten/topophany/internal/model"
	"github.com/WhitenWhiten/topophany/internal/testkit"
)

func TestProblemEvidenceMatchesFullRows(t *testing.T) {
	c := testkit.Config()
	now := time.Now()
	v := View{Now: now, Snapshot: engine.Build(c, "primary", "", nil, nil, now)}
	if got := v.Problems(); got == nil || len(got) != 0 {
		t.Fatal("a quiet view must return an empty JSON array")
	}
	var samples []model.Observation
	for seq := uint64(1); seq <= 3; seq++ {
		at := now.Add(-time.Duration(4-seq) * time.Second)
		samples = append(samples, testkit.Observation(c, "home-http", seq, at, "fail"), testkit.Observation(c, "cloud-http", seq, at, "ok"))
	}
	v.Snapshot = engine.Build(c, "primary", "", samples, nil, now)
	full := map[string]Row{}
	for _, row := range v.Rows(Checks) {
		full[row.ID] = row
	}
	groups := v.Problems()
	if len(groups) != 1 || !reflect.DeepEqual(groups[0].Checks, []Row{full["home-http"]}) ||
		!reflect.DeepEqual(groups[0].CounterEvidence, []Row{full["cloud-http"]}) ||
		!reflect.DeepEqual(groups[0].Incidents, v.Rows(Incidents)) {
		t.Fatal("the grouped evidence differs from the checks or incidents tab")
	}
}

func TestProblemsKeepObserverIdentityAndUnavailableCounterEvidence(t *testing.T) {
	v := View{Snapshot: model.Snapshot{Topology: model.Config{Nodes: []model.Node{{ID: "target", Name: "Target"}}, Endpoints: []model.Endpoint{{ID: "ep", Node: "target"}}, Checks: []model.Check{{ID: "a", Observer: "home", Endpoint: "ep"}, {ID: "b", Observer: "cloud", Endpoint: "ep"}}}, Incidents: []model.Incident{{ID: "home/fail", Checks: []string{"a"}, CounterEvidence: []string{"outside"}}, {ID: "cloud/fail", Checks: []string{"b"}}}}}
	groups := v.Problems()
	if len(groups) != 1 || len(groups[0].Incidents) != 2 || len(groups[0].Observers) != 2 {
		t.Fatal(groups)
	}
	if len(groups[0].CounterEvidence) != 1 || groups[0].CounterEvidence[0].ID != "outside" || groups[0].CounterEvidence[0].Health != "unknown" {
		t.Fatal(groups)
	}
	v.Cached = true
	if v.Problems()[0].Current {
		t.Fatal("cached grouping claimed current evidence")
	}
}

func TestProblemsDoNotInferTargetsForUnboundChecks(t *testing.T) {
	for _, other := range []model.Check{
		{ID: "other", Target: "https://other.invalid/health"},
		{ID: "other", Endpoint: "missing"},
	} {
		v := View{Snapshot: model.Snapshot{
			Topology: model.Config{
				Nodes: []model.Node{{ID: "target"}}, Endpoints: []model.Endpoint{{ID: "ep", Node: "target"}},
				Checks: []model.Check{{ID: "a", Endpoint: "ep"}, other},
			},
			Incidents: []model.Incident{{ID: "bound", Checks: []string{"a"}}, {ID: "mixed", Checks: []string{"a", "other"}}},
		}}
		groups := v.Problems()
		if len(groups) != 2 {
			t.Fatalf("unresolved target grouped with the declared node: %+v", groups)
		}
	}
}
