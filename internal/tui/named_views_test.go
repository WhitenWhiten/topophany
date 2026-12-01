package tui

import (
	"encoding/json"
	"os"
	"path/filepath"
	"testing"

	"github.com/WhitenWhiten/topophany/internal/preferences"
)

func TestTerminalNamedViewRestoresTheSavedObserverAndFilters(t *testing.T) {
	m := previewModel(t)
	m.nativeTerminal = true
	m.PreferencesPath = filepath.Join(t.TempDir(), "preferences.json")
	observer := m.Snapshot.Topology.Observers[0].ID
	m.Observer = ""
	view := preferences.NamedView{Name: "incidents", Settings: preferences.Defaults(), Observer: observer, Language: "zh", Search: "test", Related: true}
	view.Settings.Page = "incidents"
	b, err := json.Marshal(preferences.Views{Schema: 1, Items: []preferences.NamedView{view}})
	if err != nil {
		t.Fatal(err)
	}
	if err = os.WriteFile(filepath.Join(filepath.Dir(m.PreferencesPath), "views.json"), b, 0600); err != nil {
		t.Fatal(err)
	}
	m.Key("V")
	if got := m.Key("enter"); got != "observe" || m.Tab != tabIncidents || m.Observer != observer || m.Search != "test" || !m.RelatedIncidents || m.Language != "zh" {
		t.Fatalf("saved view was not applied: command=%q, observer=%q, tab=%d, search=%q", got, m.Observer, m.Tab, m.Search)
	}
}
