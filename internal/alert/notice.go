package alert

import (
	"maps"
	"slices"
	"strings"
	"time"

	"github.com/WhitenWhiten/topophany/internal/model"
	"github.com/WhitenWhiten/topophany/internal/secure"
	"github.com/WhitenWhiten/topophany/internal/view"
)

const maxIncidentNotices = 64

type incidentNotice struct {
	At       time.Time `json:"at"`
	Closed   bool      `json:"closed,omitempty"`
	Deferred bool      `json:"deferred,omitempty"`
}

func incidentNoticeKey(e Event) string {
	if e.TargetGroup != "" {
		return secure.Hash("group/" + e.TargetGroup)
	}
	if e.Incident == nil {
		return ""
	}
	return secure.Hash("incident/" + e.Incident.ID)
}

func (q *queue) setNotice(key string, status incidentNotice) bool {
	if old, exists := q.Notices[key]; exists {
		if old == status {
			return false
		}
	} else if len(q.Notices) >= maxIncidentNotices {
		return false
	}
	if q.Notices == nil {
		q.Notices = map[string]incidentNotice{}
	}
	q.Notices[key] = status
	return true
}

type activeNotice struct {
	record    *model.IncidentRecord
	observers []string
	group     string
	fresh     bool
}

func (w Webhook) activeNotices(v view.View, q *queue, targets map[string]string) map[string]activeNotice {
	fresh := make(map[string]bool, len(v.Snapshot.Incidents))
	for _, r := range v.Snapshot.Incidents {
		fresh[r.ID] = true
	}
	active := map[string]activeNotice{}
	for i := range v.Snapshot.Ledger {
		r := &v.Snapshot.Ledger[i]
		if r.State == "closed" || len(q.Inhibited) > 0 && q.Inhibited[secure.Hash(r.ID)] {
			continue
		}
		observer, _, _ := strings.Cut(r.Scope, "/")
		e := Event{Kind: "incident.opened", Observer: observer, Incident: r}
		if !w.wantsEvent(e) {
			continue
		}
		if w.GroupByTarget {
			e.TargetGroup = targetGroup(e, targets)
		}
		key := incidentNoticeKey(e)
		a := active[key]
		a.group = e.TargetGroup
		if a.record == nil || fresh[r.ID] && !a.fresh {
			a.record = r
		}
		a.fresh = a.fresh || fresh[r.ID]
		if len(a.observers) < 32 && !slices.Contains(a.observers, observer) {
			a.observers = append(a.observers, observer)
		}
		active[key] = a
	}
	return active
}

func (w Webhook) timedEvents(v view.View, events []Event, q *queue, targets map[string]string) ([]Event, bool) {
	now := v.Snapshot.GeneratedAt
	isQuiet := w.MaintenanceMode == "suppress" && !w.quietDeadline(now).IsZero()
	flap := time.Duration(w.FlapSeconds) * time.Second
	repeat := time.Duration(w.RepeatSeconds) * time.Second
	out := make([]Event, 0, len(events))
	dirty := false

	for _, e := range events {
		key := incidentNoticeKey(e)
		if key == "" || isQuiet || !w.wantsEvent(e) {
			out = append(out, e)
			continue
		}
		notice := q.Notices[key]
		switch e.Kind {
		case "incident.opened":
			if flap > 0 && notice.Closed && now.Sub(notice.At) < flap {
				notice.Deferred = true
				dirty = q.setNotice(key, notice) || dirty
				continue
			}
			dirty = q.setNotice(key, incidentNotice{At: now}) || dirty
		case "incident.closed":
			if notice.Deferred {
				notice.Deferred = false
				dirty = q.setNotice(key, notice) || dirty
				continue
			}
			dirty = q.setNotice(key, incidentNotice{At: now, Closed: true}) || dirty
		}
		out = append(out, e)
	}

	if len(q.Notices) == 0 && repeat == 0 {
		return out, dirty
	}
	active := w.activeNotices(v, q, targets)
	for key, status := range q.Notices {
		if active[key].record == nil && now.Sub(status.At) >= flap {
			delete(q.Notices, key)
			dirty = true
		}
	}
	if isQuiet {
		return out, dirty
	}
	for _, key := range slices.Sorted(maps.Keys(active)) {
		a := active[key]
		if !a.fresh {
			continue
		}
		status, tracked := q.Notices[key]
		if !tracked || status.Closed && !status.Deferred {
			if repeat > 0 {
				dirty = q.setNotice(key, incidentNotice{At: now}) || dirty
			}
			continue
		}
		kind := "incident.repeated"
		if status.Deferred {
			if now.Sub(status.At) < flap {
				continue
			}
			kind = "incident.opened"
		} else if repeat == 0 || now.Sub(status.At) < repeat {
			continue
		}
		if slices.ContainsFunc(q.Waiting, func(item queued) bool { return incidentNoticeKey(item.Event) == key }) {
			continue
		}
		e := incidentEvent(v, kind, *a.record, now)
		if a.group != "" {
			slices.Sort(a.observers)
			e = groupedEvent(e, a.group, a.observers)
		}
		out = append(out, e)
		dirty = q.setNotice(key, incidentNotice{At: now}) || dirty
	}
	return out, dirty
}
