package alert

import (
	"errors"
	"slices"
	"time"

	"github.com/WhitenWhiten/topophany/internal/config"
	"github.com/WhitenWhiten/topophany/internal/model"
)

type QuietWindow struct {
	Start time.Time `json:"start"`
	End   time.Time `json:"end"`
}

type RecurringWindow struct {
	Start    string   `json:"start"`
	End      string   `json:"end"`
	Timezone string   `json:"timezone,omitempty"`
	Weekdays []string `json:"weekdays,omitempty"`
}

type quietSchedule struct {
	location   *time.Location
	start, end int
	days       [7]bool
}

func compileWindow(w RecurringWindow) (quietSchedule, error) {
	s := quietSchedule{location: time.UTC}
	start, startErr := time.Parse("15:04", w.Start)
	end, endErr := time.Parse("15:04", w.End)
	if startErr != nil || endErr != nil || len(w.Start) != 5 || len(w.End) != 5 || w.Start == w.End {
		return s, errors.New("recurring maintenance needs distinct HH:MM start and end times")
	}
	s.start, s.end = start.Hour()*60+start.Minute(), end.Hour()*60+end.Minute()
	if w.Timezone != "" {
		zone, err := time.LoadLocation(w.Timezone)
		if err != nil || w.Timezone == "Local" || len(w.Timezone) > 64 {
			return s, errors.New("invalid maintenance timezone; use an IANA name")
		}
		s.location = zone
	}
	if len(w.Weekdays) == 0 {
		for i := range s.days {
			s.days[i] = true
		}
	}
	for _, day := range w.Weekdays {
		i := slices.Index([]string{"sun", "mon", "tue", "wed", "thu", "fri", "sat"}, day)
		if i < 0 || s.days[i] {
			return s, errors.New("maintenance weekdays must be unique lowercase three-letter names")
		}
		s.days[i] = true
	}
	return s, nil
}

func (s quietSchedule) deadline(now time.Time) time.Time {
	local := now.In(s.location)
	for _, offset := range []int{0, -1} {
		day := local.AddDate(0, 0, offset)
		if !s.days[day.Weekday()] {
			continue
		}
		year, month, date := day.Date()
		start := time.Date(year, month, date, s.start/60, s.start%60, 0, 0, s.location)
		if s.end < s.start {
			date++
		}
		end := time.Date(year, month, date, s.end/60, s.end%60, 0, 0, s.location)
		if !now.Before(start) && now.Before(end) {
			return end
		}
	}
	return time.Time{}
}

func validatePolicy(w Webhook, c model.Config) error {
	if w.Language != "" && w.Language != "en" && w.Language != "zh" && w.Language != "ja" {
		return errors.New("notification language must be en, zh or ja")
	}
	if w.PrimaryInstance != "" && !config.ID(w.PrimaryInstance) {
		return errors.New("primary_instance must be a collector instance ID")
	}
	if err := validateFailover(w); err != nil {
		return err
	}
	if w.QuietUntil.After(time.Now().Add(24 * time.Hour)) {
		return errors.New("quiet_until must be within 24 hours")
	}
	if w.MaintenanceMode != "" && w.MaintenanceMode != "delay" && w.MaintenanceMode != "suppress" {
		return errors.New("maintenance_mode must be delay or suppress")
	}
	if w.RepeatSeconds != 0 && (w.RepeatSeconds < 30 || w.RepeatSeconds > 86400) {
		return errors.New("repeat_seconds must be 30..86400 or omitted")
	}
	if w.EscalationSeconds != 0 && (w.EscalationSeconds < 30 || w.EscalationSeconds > 86400) {
		return errors.New("escalation_seconds must be 30..86400 or omitted")
	}
	if w.FlapSeconds != 0 && (w.FlapSeconds < 2 || w.FlapSeconds > 3600) {
		return errors.New("flap_seconds must be 2..3600 or omitted")
	}
	if len(w.Windows)+len(w.Recurring) > 32 || len(w.Services) > 128 {
		return errors.New("notification policy exceeds its bounded window/service limit")
	}
	for _, window := range w.Recurring {
		if _, err := compileWindow(window); err != nil {
			return err
		}
	}
	windows := slices.Clone(w.Windows)
	slices.SortFunc(windows, func(a, b QuietWindow) int { return a.Start.Compare(b.Start) })
	for i, window := range windows {
		if window.Start.IsZero() || !window.End.After(window.Start) || window.End.Sub(window.Start) > 24*time.Hour || i > 0 && window.Start.Before(windows[i-1].End) {
			return errors.New("notification windows must be non-overlapping, positive and at most 24 hours")
		}
	}
	known := map[string]bool{}
	for _, service := range c.Services {
		known[service.ID] = true
	}
	for i, id := range w.Services {
		if !known[id] || slices.Contains(w.Services[:i], id) {
			return errors.New("notification services must be known and unique")
		}
	}
	return validateRouteSelectors(w, c)
}

// BindServices resolves public service references to check IDs already stored
// in incident events. Replay therefore needs no new queue schema or secret data.
func BindServices(a Config, c model.Config) Config {
	a.Webhooks = slices.Clone(a.Webhooks)
	routes := routesFor(c)
	for i := range a.Webhooks {
		w := &a.Webhooks[i]
		w.serviceChecks = nil
		if !w.hasRouteSelectors() {
			continue
		}
		for id, route := range routes {
			if route.matches(*w) {
				w.serviceChecks = append(w.serviceChecks, id)
			}
		}
		slices.Sort(w.serviceChecks)
	}
	return a
}
func (w Webhook) wantsEvent(e Event) bool {
	if !w.wants(e.group(), e.Observer) || !matches(w.Severities, e.severity()) {
		return false
	}
	if w.SkipUnconfirmed && e.Kind == "incident.closed" && e.Incident != nil && e.Incident.Ended == "unconfirmed" {
		return false
	}
	if !w.hasRouteSelectors() {
		return true
	}
	if e.Incident == nil {
		return w.IncludeUnbound || slices.Contains(w.Events, "observers")
	}
	for _, id := range e.Incident.Checks {
		if slices.Contains(w.serviceChecks, id) {
			return true
		}
	}
	return false
}

func (w Webhook) hasRouteSelectors() bool {
	return len(w.Services)+len(w.Applications)+len(w.Environments)+len(w.Nodes)+len(w.NodeGroups) > 0
}
func (w Webhook) quietDeadline(now time.Time) time.Time {
	end := w.QuietUntil
	for _, window := range w.Windows {
		if !now.Before(window.Start) && now.Before(window.End) && window.End.After(end) {
			end = window.End
		}
	}
	for _, window := range w.schedule {
		if until := window.deadline(now); until.After(end) {
			end = until
		}
	}
	if !end.After(now) {
		return time.Time{}
	}
	return end
}
