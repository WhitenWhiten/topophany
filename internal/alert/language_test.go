package alert

import (
	"strings"
	"testing"

	"github.com/WhitenWhiten/topophany/internal/view"
)

func TestLocalizedAlertsKeepIncidentIdentity(t *testing.T) {
	snap, changes := failing(t)
	v := view.View{Snapshot: snap}
	r := changes[0].Record
	original := groupedEvent(incidentEvent(v, "incident.opened", r, snap.GeneratedAt), "node/service", []string{"home", "cloud"})
	for _, tc := range []struct{ lang, title, since string }{
		{"zh", "事件", "开始时间"},
		{"ja", "インシデント", "開始時刻"},
	} {
		e := original.localized(v, tc.lang)
		if !strings.Contains(e.Title, tc.title) || !strings.Contains(e.Text, tc.since) ||
			!strings.Contains(e.Text, r.Scope) || !strings.Contains(e.Text, "home, cloud") ||
			EventKey(e, "lab") != EventKey(original, "lab") {
			t.Fatalf("notification did not preserve event and scope in %s", tc.lang)
		}
	}
}

func TestLocalizedSummaryDoesNotMutateEvidence(t *testing.T) {
	snap, changes := failing(t)
	v := view.View{Snapshot: snap}
	r := changes[0].Record
	r.Summary = "confirmed failure of the listed checks from this observer"
	original := incidentEvent(v, "incident.opened", r, snap.GeneratedAt)
	for _, lang := range []string{"zh", "ja"} {
		translated := original.localized(v, lang)
		if strings.Contains(translated.Text, r.Summary) || translated.Incident.Summary != r.Summary {
			t.Fatalf("summary or raw evidence changed incorrectly: %s", lang)
		}
	}
	r.Summary = "external controller says: unreachable"
	original = incidentEvent(v, "incident.opened", r, snap.GeneratedAt)
	if !strings.Contains(original.localized(v, "zh").Text, r.Summary) {
		t.Fatal("external evidence translated")
	}
}
