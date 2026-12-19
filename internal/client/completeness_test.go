package client

import (
	"encoding/json"
	"testing"
	"time"

	"github.com/WhitenWhiten/topophany/internal/engine"
	"github.com/WhitenWhiten/topophany/internal/model"
	"github.com/WhitenWhiten/topophany/internal/testkit"
)

func TestSnapshotRequiresEveryStateInItsView(t *testing.T) {
	for _, observer := range []string{"", "home", "cloud"} {
		for name, omit := range map[string]func(*model.Snapshot){
			"check":    func(s *model.Snapshot) { s.Checks = s.Checks[1:] },
			"node":     func(s *model.Snapshot) { s.Nodes = s.Nodes[1:] },
			"endpoint": func(s *model.Snapshot) { s.Endpoints = s.Endpoints[1:] },
			"service":  func(s *model.Snapshot) { s.Services = s.Services[1:] },
			"path":     func(s *model.Snapshot) { s.Paths = s.Paths[1:] },
			"link":     func(s *model.Snapshot) { s.Links = s.Links[1:] },
			"observer": func(s *model.Snapshot) { s.Observers = s.Observers[1:] },
		} {
			t.Run(observer+"/"+name, func(t *testing.T) {
				s := engine.Build(testkit.Config(), "fixture", observer, nil, nil, time.Now())
				raw, _ := json.Marshal(s)
				var got model.Snapshot
				if e := decodeSnapshot(raw, &got); e != nil {
					t.Fatal("complete view refused", e)
				}
				omit(&s)
				raw, _ = json.Marshal(s)
				if decodeSnapshot(raw, &got) == nil {
					t.Fatal("incomplete view accepted")
				}
			})
		}
	}
}

func TestSnapshotRejectsDuplicateStatesAndInvalidReferences(t *testing.T) {
	for name, change := range map[string]func(*model.Snapshot){
		"check":  func(s *model.Snapshot) { s.Checks[1] = s.Checks[0] },
		"entity": func(s *model.Snapshot) { s.Nodes[1] = s.Nodes[0] },
		"reference": func(s *model.Snapshot) {
			s.Nodes[0].Checks = []string{s.Checks[0].ID, s.Checks[0].ID}
		},
		"counter-evidence": func(s *model.Snapshot) {
			s.Incidents = []model.Incident{{ID: "one", Checks: []string{s.Checks[0].ID}, CounterEvidence: []string{"foreign"}}}
		},
	} {
		t.Run(name, func(t *testing.T) {
			s := snapshot()
			change(&s)
			raw, err := json.Marshal(s)
			if err != nil {
				t.Fatal(err)
			}
			if decodeSnapshot(raw, &model.Snapshot{}) == nil {
				t.Fatal("invalid snapshot accepted")
			}
		})
	}
}
