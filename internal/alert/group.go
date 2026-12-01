package alert

import (
	"slices"
	"strings"

	"github.com/WhitenWhiten/topophany/internal/ledger"
	"github.com/WhitenWhiten/topophany/internal/model"
	"github.com/WhitenWhiten/topophany/internal/secure"
	"github.com/WhitenWhiten/topophany/internal/view"
)

func declaredTargets(c model.Config) map[string]string {
	nodes := make(map[string]string, len(c.Endpoints))
	for _, endpoint := range c.Endpoints {
		nodes[endpoint.ID] = endpoint.Node
	}
	targets := make(map[string]string, len(c.Checks))
	for _, check := range c.Checks {
		if node := nodes[check.Endpoint]; node != "" {
			targets[check.ID] = node
		}
	}
	return targets
}

func targetGroup(e Event, targets map[string]string) string {
	if e.Incident == nil || len(e.Incident.Checks) == 0 || len(e.Incident.Checks) >= ledger.MaxChecks {
		return ""
	}
	node := targets[e.Incident.Checks[0]]
	if node == "" {
		return ""
	}
	for _, id := range e.Incident.Checks[1:] {
		if targets[id] != node {
			return ""
		}
	}
	return "node/" + node + "/" + e.severity()
}

// Group only same-target incidents offered to this route. The ledger retains
// each observation's incident and recovery threshold.
func (w Webhook) groupedEvents(v view.View, events []Event, targets map[string]string, inhibited map[string]bool) []Event {
	type activity struct {
		observers []string
		earlier   bool
	}
	newlyOpened := map[string]bool{}
	for _, e := range events {
		if e.Kind == "incident.opened" && e.Incident != nil {
			newlyOpened[e.Incident.ID] = true
		}
	}
	active := map[string]activity{}
	for i := range v.Snapshot.Ledger {
		record := &v.Snapshot.Ledger[i]
		if record.State == "closed" || len(inhibited) != 0 && inhibited[secure.Hash(record.ID)] {
			continue
		}
		observer, _, _ := strings.Cut(record.Scope, "/")
		e := Event{Kind: "incident.opened", Observer: observer, Incident: record}
		key := targetGroup(e, targets)
		if key == "" || !w.wantsEvent(e) {
			continue
		}
		a := active[key]
		if len(a.observers) < 32 && !slices.Contains(a.observers, observer) {
			a.observers = append(a.observers, observer)
		}
		a.earlier = a.earlier || !newlyOpened[record.ID]
		active[key] = a
	}
	for key, a := range active {
		slices.Sort(a.observers)
		active[key] = a
	}
	out := make([]Event, 0, len(events))
	positions := map[string]int{}
	for _, e := range events {
		if !w.wantsEvent(e) {
			continue
		}
		key := targetGroup(e, targets)
		if key == "" {
			out = append(out, e)
			continue
		}
		a := active[key]
		if e.Kind == "incident.opened" && a.earlier || e.Kind == "incident.closed" && len(a.observers) > 0 {
			continue
		}
		slot := e.Kind + "/" + key
		if i, ok := positions[slot]; ok {
			// Preserve an unconfirmed ending when multiple members close together.
			if e.Kind != "incident.closed" || e.Incident.Ended == "recovered" || out[i].Incident.Ended != "recovered" {
				continue
			}
			out[i] = groupedEvent(e, key, a.observers)
			continue
		}
		positions[slot] = len(out)
		out = append(out, groupedEvent(e, key, a.observers))
	}
	return out
}

func groupedEvent(e Event, key string, observers []string) Event {
	e.TargetGroup = key
	e.Observers = observers
	if len(observers) > 0 {
		e.Text = "Observers with active incidents: " + strings.Join(observers, ", ") + "\n" + e.Text
	}
	return e
}
