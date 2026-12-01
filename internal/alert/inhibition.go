package alert

import (
	"github.com/WhitenWhiten/topophany/internal/engine"
	"github.com/WhitenWhiten/topophany/internal/ledger"
	"github.com/WhitenWhiten/topophany/internal/model"
	"github.com/WhitenWhiten/topophany/internal/secure"
	"github.com/WhitenWhiten/topophany/internal/view"
)

const maxInhibited = 64

type dependency struct {
	kind, id, observer string
}

type dependencyHealth struct {
	declared map[string]model.Check
	services map[string][]string
	paths    map[string][]string
	down     map[dependency]bool
	blocked  map[dependency]bool
	fresh    map[string]bool
}

func snapshotDependencies(s model.Snapshot) *dependencyHealth {
	d := &dependencyHealth{
		declared: make(map[string]model.Check, len(s.Topology.Checks)),
		services: map[string][]string{}, paths: map[string][]string{},
		down: map[dependency]bool{}, blocked: map[dependency]bool{}, fresh: map[string]bool{},
	}
	for _, check := range s.Topology.Checks {
		d.declared[check.ID] = check
	}
	for _, svc := range s.Topology.Services {
		d.services[svc.ID] = svc.DependsOn
	}
	pathStates := make(map[string]string, len(s.Paths))
	for _, state := range s.Paths {
		pathStates[state.ID] = state.Health
	}
	for _, path := range s.Topology.Paths {
		d.down[dependency{"path", path.ID, path.Observer}] = pathStates[path.ID] == "down"
		d.paths[path.ID] = path.DependsOn
	}
	states := map[dependency][]model.CheckState{}
	for _, state := range s.Checks {
		check := d.declared[state.ID]
		if check.Service != "" && check.Kind != "external" {
			ref := dependency{"service", check.Service, check.Observer}
			states[ref] = append(states[ref], state)
		}
	}
	for ref, observations := range states {
		d.down[ref] = engine.Aggregate(ref.id, observations, "").Health == "down"
	}
	for _, incident := range s.Incidents {
		d.fresh[incident.ID] = true
	}
	return d
}

func (d *dependencyHealth) parents(ref dependency) []string {
	if ref.kind == "service" {
		return d.services[ref.id]
	}
	return d.paths[ref.id]
}

func (d *dependencyHealth) hasDownAncestor(ref dependency) bool {
	if blocked, found := d.blocked[ref]; found {
		return blocked
	}
	d.blocked[ref] = false
	for _, parent := range d.parents(ref) {
		p := dependency{ref.kind, parent, ref.observer}
		if d.down[p] || d.hasDownAncestor(p) {
			d.blocked[ref] = true
			return true
		}
	}
	return false
}

func (d *dependencyHealth) inhibits(e Event) bool {
	if e.Incident == nil || e.severity() != "critical" || len(e.Incident.Checks) == 0 || len(e.Incident.Checks) >= ledger.MaxChecks {
		return false
	}
	for _, id := range e.Incident.Checks {
		x := d.declared[id]
		service := dependency{"service", x.Service, x.Observer}
		path := dependency{"path", x.Path, x.Observer}
		if !d.hasDownAncestor(service) && !d.hasDownAncestor(path) {
			return false
		}
	}
	return true
}

func (w Webhook) inhibitedEvents(v view.View, events []Event, q *queue, health *dependencyHealth) ([]Event, bool) {
	out := make([]Event, 0, len(events))
	changed := false
	for _, e := range events {
		if e.Incident == nil || !w.wantsEvent(e) {
			out = append(out, e)
			continue
		}
		key := secure.Hash(e.Incident.ID)
		if e.Kind == "incident.closed" && q.Inhibited[key] {
			delete(q.Inhibited, key)
			changed = true
			continue
		}
		if e.Kind == "incident.opened" && (q.Inhibited[key] || len(q.Inhibited) < maxInhibited) &&
			(w.MaintenanceMode != "suppress" || w.quietDeadline(e.At).IsZero()) && health.inhibits(e) {
			if q.Inhibited == nil {
				q.Inhibited = map[string]bool{}
			}
			q.Inhibited[key] = true
			changed = true
			continue
		}
		out = append(out, e)
	}
	if len(q.Inhibited) == 0 {
		return out, changed
	}
	active := make(map[string]bool, len(q.Inhibited))
	for _, r := range v.Snapshot.Ledger {
		if r.State == "closed" {
			continue
		}
		key := secure.Hash(r.ID)
		if !q.Inhibited[key] {
			continue
		}
		active[key] = true
		if !health.fresh[r.ID] {
			continue
		}
		e := incidentEvent(v, "incident.opened", r, v.Snapshot.GeneratedAt)
		if w.wantsEvent(e) && !health.inhibits(e) {
			delete(q.Inhibited, key)
			changed = true
			out = append(out, e)
		}
	}
	for key := range q.Inhibited {
		if !active[key] {
			delete(q.Inhibited, key)
			changed = true
		}
	}
	return out, changed
}
