package tui

import (
	"testing"

	"github.com/WhitenWhiten/topophany/internal/engine"
	"github.com/WhitenWhiten/topophany/internal/model"
	"github.com/WhitenWhiten/topophany/internal/testkit"
)

func TestTerminalIncidentCanJumpToItsCheckServiceAndServer(t *testing.T) {
	for i, want := range []struct {
		tab int
		id  string
	}{{tabChecks, "home-http"}, {tabServices, "web"}, {tabServers, "dmit"}} {
		m := previewModel(t)
		m.nativeTerminal = true
		m.Snapshot = engine.Build(testkit.Config(), "fixture", "", nil, nil, m.Now)
		m.Snapshot.Incidents = []model.Incident{{ID: "incident/home/path/direct", Scope: "home/path/direct", Checks: []string{"home-http"}, Since: m.Now}}
		m.Snapshot.Ledger = nil
		m.setTab(tabIncidents)
		m.Detail = true
		m.Key("g")
		if m.modal == nil || len(m.modal.items) != 3 {
			t.Fatalf("missing incident destinations: %v", m.modal)
		}
		for range i {
			m.Key("down")
		}
		m.Key("enter")
		row, ok := m.selectedRow()
		if m.Tab != want.tab || !m.Detail || !ok || row.ID != want.id {
			t.Fatalf("jump landed at %d/%s, want %d/%s", m.Tab, row.ID, want.tab, want.id)
		}
	}
}
