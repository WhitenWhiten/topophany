package tui

import (
	"path/filepath"
	"slices"

	"github.com/WhitenWhiten/topophany/internal/model"
	"github.com/WhitenWhiten/topophany/internal/preferences"
)

func (m *Model) savedViews() {
	base := m.PreferencesPath
	if base == "" {
		path, err := preferences.DefaultPath()
		if err != nil {
			m.say("Saved views directory is unavailable", true)
			return
		}
		base = path
	}
	saved, err := preferences.LoadViews(filepath.Join(filepath.Dir(base), "views.json"))
	if err != nil {
		m.say("Saved views could not be opened", true)
		return
	}
	if len(saved.Items) == 0 {
		m.info("Saved views", "Create one with topo views save NAME.")
		return
	}
	items := make([]menuItem, 0, len(saved.Items))
	for _, entry := range saved.Items {
		items = append(items, menuItem{label: entry.Name})
	}
	m.modal = &modal{kind: "menu", title: m.terminalText("Saved views"), items: items, pick: func(i int) string {
		return m.applyNamedView(saved.Items[i])
	}}
}

func (m *Model) applyNamedView(entry preferences.NamedView) string {
	if entry.Observer != "" && !slices.ContainsFunc(m.Snapshot.Topology.Observers, func(o model.Observer) bool { return o.ID == entry.Observer }) {
		m.say("The saved view's observer is unavailable", true)
		return ""
	}
	newObserver := entry.Observer != m.Observer
	m.applyPreferences(entry.Settings)
	m.Search, m.RelatedIncidents = entry.Search, entry.Related
	m.Observer = entry.Observer
	m.Application, m.Environment, m.ServiceFilter, m.AttentionOnly = "", "", "", false
	if entry.Language != "" {
		m.Language = entry.Language
	}
	if newObserver {
		if m.Edit != nil {
			m.rebuild()
		} else {
			return "observe"
		}
	}
	return ""
}
