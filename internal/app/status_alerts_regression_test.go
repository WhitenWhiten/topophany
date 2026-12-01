package app

import (
	"bytes"
	"encoding/json"
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/WhitenWhiten/topophany/internal/model"
	"github.com/WhitenWhiten/topophany/internal/view"
)

func TestStatusPreservesNotificationQueueHealthInJSONAndText(t *testing.T) {
	now := time.Now().UTC()
	for _, durable := range []bool{true, false} {
		health := model.AlertHealth{QueueDurable: durable, Pending: 7, Sent: 11, Dropped: 2, FailingDestinations: 3}
		for _, lang := range []string{"en", "zh", "ja"} {
			v := view.View{Snapshot: model.Snapshot{GeneratedAt: now, Alerts: &health}, Now: now, Language: lang}
			for _, asJSON := range []bool{false, true} {
				var out bytes.Buffer
				a := App{Out: &out}
				var exit *ExitError
				if err := a.status(v, header{Project: "lab"}, asJSON); err != nil && !errors.As(err, &exit) {
					t.Fatal(err)
				}
				if asJSON {
					var status statusJSON
					if err := json.Unmarshal(out.Bytes(), &status); err != nil || status.Alerts == nil || *status.Alerts != health {
						t.Fatalf("queue JSON: %s %v", out.String(), err)
					}
				} else if !strings.Contains(out.String(), view.AlertSummary(lang, health)) {
					t.Fatalf("queue text: %s", out.String())
				}
			}
		}
	}
}
