package tui

import (
	"strings"

	"github.com/WhitenWhiten/topophany/internal/model"
)

func (m *Model) incidentCheckIDs(row Row) []string {
	if row.Kind == "problem" {
		for _, p := range m.view().Problems() {
			if p.ID == row.ID {
				ids := make([]string, 0, len(p.Checks))
				for _, check := range p.Checks {
					ids = append(ids, check.ID)
				}
				return ids
			}
		}
		return nil
	}
	if row.Kind == "incident" {
		for _, inc := range m.Snapshot.Incidents {
			if inc.ID == row.ID {
				return inc.Checks
			}
		}
		id, number, closed := strings.Cut(row.ID, "#")
		for _, r := range m.Snapshot.Ledger {
			if r.ID == id && (closed && r.State == "closed" && itoa(r.Previous+1) == number || !closed && r.State != "closed") {
				return r.Checks
			}
		}
	}
	return nil
}

func (m *Model) incidentDestinations() {
	row, _ := m.selectedRow()
	ids := m.incidentCheckIDs(row)
	c := m.Snapshot.Topology
	checks := make(map[string]model.Check, len(c.Checks))
	for _, x := range c.Checks {
		checks[x.ID] = x
	}
	services := make(map[string]model.Service, len(c.Services))
	for _, service := range c.Services {
		services[service.ID] = service
	}
	endpoints, observers, nodes := map[string]string{}, map[string]string{}, map[string]string{}
	for _, endpoint := range c.Endpoints {
		endpoints[endpoint.ID] = endpoint.Node
	}
	for _, observer := range c.Observers {
		observers[observer.ID] = observer.Node
	}
	for _, node := range c.Nodes {
		nodes[node.ID] = node.Name
	}
	seen, items := map[string]bool{}, []menuItem{}
	add := func(kind, id, name string) {
		key := kind + ":" + id
		if id == "" || seen[key] {
			return
		}
		seen[key] = true
		if name == "" {
			name = id
		}
		items = append(items, menuItem{label: name, kind: key, hint: kind + " · " + id})
	}
	for _, id := range ids {
		check, exists := checks[id]
		if !exists {
			continue
		}
		add("check", check.ID, check.Name)
		service := services[check.Service]
		add("service", service.ID, service.Name)
		node := endpoints[check.Endpoint]
		if node == "" {
			node = service.Node
		}
		if check.External != nil {
			node = check.External.Node
		} else if check.Kind == "host" {
			node = observers[check.Observer]
		}
		add("server", node, nodes[node])
	}
	if len(items) == 0 {
		m.say("There are no matching entities in this topology", true)
		return
	}
	pick := func(i int) string {
		m.AttentionOnly = false
		m.Key("goto:" + items[i].kind)
		m.Detail = true
		m.Offset = 0
		return ""
	}
	if len(items) == 1 {
		pick(0)
		return
	}
	m.modal = &modal{kind: "menu", title: "Related entities", items: items, pick: pick}
}
