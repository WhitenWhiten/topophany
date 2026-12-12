package view

import (
	"fmt"
	"reflect"
	"sort"
	"strings"
	"testing"
	"time"

	"github.com/WhitenWhiten/topophany/internal/config"
	"github.com/WhitenWhiten/topophany/internal/model"
)

func endpointRowsFixture(n int) View {
	v := View{Now: time.Now()}
	v.Snapshot.Topology.Schema = 1
	v.Snapshot.Topology.Project = "benchmark"
	for i := 0; i < n; i++ {
		id, via := fmt.Sprint("node-", i), fmt.Sprint("node-", (i+1)%n)
		v.Snapshot.Topology.Nodes = append(v.Snapshot.Topology.Nodes, model.Node{ID: id, Name: id, Kind: "server"})
		v.Snapshot.Topology.Endpoints = append(v.Snapshot.Topology.Endpoints, model.Endpoint{ID: fmt.Sprint("ep-", i), Node: id, Via: []string{via}, Network: "public", Address: "192.0.2.1"})
	}
	return v
}

func definitionRowsFixture(n int) View {
	v := endpointRowsFixture(n)
	for i := 0; i < n; i++ {
		id := fmt.Sprint("item-", i)
		node := fmt.Sprint("node-", i)
		v.Snapshot.Topology.Services = append(v.Snapshot.Topology.Services, model.Service{ID: id, Name: "service " + id, Node: node, Endpoints: []string{fmt.Sprint("ep-", i)}})
		v.Snapshot.Topology.Paths = append(v.Snapshot.Topology.Paths, model.Path{ID: id, Name: "path " + id, Observer: id, Nodes: []string{node}})
		v.Snapshot.Topology.Observers = append(v.Snapshot.Topology.Observers, model.Observer{ID: id, Name: "observer " + id, Node: node, Context: "benchmark", StaleSeconds: 90})
		health := "up"
		if i%32 == 0 {
			health = "down"
		}
		v.Snapshot.Services = append(v.Snapshot.Services, model.EntityState{ID: id, Health: health})
		v.Snapshot.Paths = append(v.Snapshot.Paths, model.EntityState{ID: id, Health: health})
		v.Snapshot.Observers = append(v.Snapshot.Observers, model.ObserverState{ID: id, Health: health})
		v.Snapshot.Nodes = append(v.Snapshot.Nodes, model.EntityState{ID: node, Health: health})
	}
	return v
}

func TestIndexedDefinitionsAndOverviewMatchFullRows(t *testing.T) {
	v := definitionRowsFixture(256)
	for _, tab := range []int{Services, Paths, Observers} {
		rows := v.Rows(tab)
		for i, row := range rows {
			if row.Title != map[int]string{Services: "service", Paths: "path", Observers: "observer"}[tab]+" "+fmt.Sprint("item-", i) {
				t.Fatal("definition did not match state", tab, row.ID, row.Title)
			}
		}
	}
	want := []Row{}
	for _, tab := range []int{Services, Paths, Topology, Observers} {
		for _, r := range v.Rows(tab) {
			if (tab != Topology || r.Kind == "node") && NeedsAttention(r) {
				r.Tree, r.Cols = "", []string{r.Kind}
				want = append(want, r)
			}
		}
	}
	sort.SliceStable(want, func(i, j int) bool { return AttentionRank(want[i]) < AttentionRank(want[j]) })
	if got := v.Rows(Overview); !reflect.DeepEqual(got, want) {
		t.Fatal("attention-only derivation differs from full tabs", len(got), len(want))
	}
}

func BenchmarkDefinitionRows(b *testing.B) {
	for _, n := range []int{51, 204, 819} {
		v := definitionRowsFixture(n)
		if err := config.Validate(v.Snapshot.Topology); err != nil {
			b.Fatal(err)
		}
		for _, tab := range []int{Services, Paths, Observers, Overview} {
			b.Run(fmt.Sprintf("%d/%s", n*5, Tabs[tab]), func(b *testing.B) {
				b.ReportAllocs()
				for b.Loop() {
					v.Rows(tab)
				}
			})
		}
	}
}

func TestBulkScopeLookupPreservesServiceOverrides(t *testing.T) {
	c := model.Config{
		Applications: []model.Application{{ID: "app", Name: "Application"}},
		Services:     []model.Service{{ID: "web", Application: "app", Environment: "production", Node: "host"}},
		Checks: []model.Check{
			{ID: "attached", Application: "check-app", Service: "web", Observer: "remote", Path: "route"},
			{ID: "standalone", Application: "check-app", Environment: "test", Observer: "remote"},
			{ID: "missing-service", Application: "check-app", Service: "missing"},
		},
	}
	defs := indexScopes(c)
	for _, pair := range [][2]string{{"service", "web"}, {"check", "attached"}, {"check", "standalone"}, {"check", "missing-service"}, {"check", "absent"}} {
		if got, want := defs.scope(pair[0], pair[1]), EntityScope(c, pair[0], pair[1]); got != want {
			t.Fatal(pair, got, want)
		}
	}
	if defs.application("app") != "Application" || defs.application("") != "Ungrouped" || defs.application("unknown") != "unknown" {
		t.Fatal("application name fallback changed")
	}
}

func BenchmarkServiceListAndGrouping(b *testing.B) {
	for _, n := range []int{51, 204, 819} {
		v := definitionRowsFixture(n)
		if err := config.Validate(v.Snapshot.Topology); err != nil {
			b.Fatal(err)
		}
		b.Run(fmt.Sprint(n*5), func(b *testing.B) {
			b.ReportAllocs()
			for b.Loop() {
				v.GroupedList(Services, GroupOptions{By: "flat"})
			}
		})
	}
}

func TestEndpointIndexesPreserveOwnershipAndReverseVia(t *testing.T) {
	v := endpointRowsFixture(32)
	for _, tab := range []int{Topology, Servers, Overview} {
		for _, r := range v.Rows(tab) {
			if r.Kind != "node" {
				continue
			}
			var i int
			fmt.Sscanf(r.ID, "node-%d", &i)
			details := strings.Join(r.Details, "\n")
			own := fmt.Sprintf("ep-%d [public]", i)
			front := fmt.Sprintf("ep-%d → node-%d", (i+31)%32, (i+31)%32)
			if !strings.Contains(details, own) || !strings.Contains(details, front) {
				t.Fatal("ownership or reverse Via lost", r.ID, details)
			}
		}
	}
}

func BenchmarkEndpointRows(b *testing.B) {
	for _, n := range []int{128, 512, 2048} {
		v := endpointRowsFixture(n)
		if err := config.Validate(v.Snapshot.Topology); err != nil {
			b.Fatal(err)
		}
		for _, tab := range []int{Topology, Servers} {
			b.Run(fmt.Sprintf("%d/%s", n*2, Tabs[tab]), func(b *testing.B) {
				b.ReportAllocs()
				for b.Loop() {
					v.Rows(tab)
				}
			})
		}
	}
}

func BenchmarkOverviewRecentLedger(b *testing.B) {
	v := View{Now: time.Now()}
	for i := range 50 {
		v.Snapshot.Ledger = append(v.Snapshot.Ledger, model.IncidentRecord{
			ID: fmt.Sprint("item-", i), Scope: "home/check/web", Checks: []string{"web"},
			State: "closed", Ended: "recovered", Since: v.Now.Add(-time.Hour),
			Opened: v.Now.Add(-time.Hour), Closed: v.Now,
		})
	}
	b.ReportAllocs()
	for b.Loop() {
		v.Rows(Overview)
	}
}

func observerChecksFixture(b *testing.B, observers, perObserver int) View {
	v := View{Now: time.Now()}
	s := &v.Snapshot
	s.Topology = model.Config{Schema: 1, Project: "benchmark"}
	for i := range observers {
		id := fmt.Sprint("observer-", i)
		s.Topology.Observers = append(s.Topology.Observers, model.Observer{ID: id, Name: id, Context: "benchmark", StaleSeconds: 90})
		s.Observers = append(s.Observers, model.ObserverState{ID: id, Health: "up"})
		for j := range perObserver {
			check := fmt.Sprintf("check-%d-%d", i, j)
			s.Topology.Checks = append(s.Topology.Checks, model.Check{
				ID: check, Observer: id, Kind: "http", Target: "https://example.invalid/",
				HTTP: model.HTTPOptions{ExitFormat: "trace"},
			})
			s.Checks = append(s.Checks, model.CheckState{
				ID: check, Observer: id, Health: "up", Freshness: "fresh",
				Last:         &model.Observation{SampledAt: v.Now.Add(-time.Duration(j) * time.Second), Facts: map[string]string{"trace_warp": "on"}},
				Availability: []model.Availability{{Window: "24h", Rollup: model.Rollup{Pops: map[string]int64{"LAX": 4, "HKG": 1}}}},
			})
		}
	}
	config.Defaults(&s.Topology)
	if err := config.Validate(s.Topology); err != nil {
		b.Fatal(err)
	}
	return v
}

func BenchmarkObserverEvidence(b *testing.B) {
	for _, n := range []int{1, 32, 256} {
		b.Run(fmt.Sprint(n), func(b *testing.B) {
			v := observerChecksFixture(b, n, 1024/n)
			b.ReportAllocs()
			for b.Loop() {
				v.Rows(Observers)
			}
		})
	}
}

func BenchmarkProblemEvidence(b *testing.B) {
	for _, n := range []int{0, 1} {
		b.Run(fmt.Sprint(n), func(b *testing.B) {
			v := observerChecksFixture(b, 32, 32)
			if n > 0 {
				v.Snapshot.Checks[0].Health = "down"
				v.Snapshot.Checks[0].Last.Outcome = "fail"
				v.Snapshot.Incidents = []model.Incident{{
					ID: "one", Scope: "observer-0/check/check-0-0",
					Checks: []string{"check-0-0"}, CounterEvidence: []string{"check-1-0"},
				}}
			}
			b.ReportAllocs()
			for b.Loop() {
				v.Problems()
			}
		})
	}
}

func BenchmarkSelectResourcesWithoutResourceChecks(b *testing.B) {
	v := observerChecksFixture(b, 32, 32)
	b.ReportAllocs()
	for b.Loop() {
		v.SelectResources()
	}
}
