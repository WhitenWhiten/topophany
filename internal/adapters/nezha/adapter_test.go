package nezha

import (
	"encoding/json"
	"testing"

	"github.com/WhitenWhiten/topophany/internal/model"
)

func TestNezhaOptionalResourceMetrics(t *testing.T) {
	for _, tc := range []struct {
		name, sample string
		check        func(*testing.T, *model.ExternalReport)
	}{
		{
			name: "agent units and explicit zero",
			sample: `{"last_active":"2026-12-01T12:00:00Z",
				"host":{"swap_total":9007199254740993},
				"state":{"net_in_speed":5120,"net_out_speed":0,"swap_used":128,"load_1":0.75,"load_5":0.5,"load_15":0}}`,
			check: func(t *testing.T, r *model.ExternalReport) {
				m := r.Resource.ResourceMetrics
				if m.Network.RXBytesPerSecond == nil || *m.Network.RXBytesPerSecond != 5120 ||
					m.Network.TXBytesPerSecond == nil || *m.Network.TXBytesPerSecond != 0 ||
					m.Swap.TotalBytes == nil || *m.Swap.TotalBytes != 9007199254740993 ||
					m.Swap.UsedBytes == nil || *m.Swap.UsedBytes != 128 ||
					m.Load.Avg1m == nil || *m.Load.Avg1m != .75 || m.Load.Avg5m == nil || *m.Load.Avg5m != .5 ||
					m.Load.Avg15m == nil || *m.Load.Avg15m != 0 {
					t.Fatalf("incorrect resource mapping: %+v", m)
				}
			},
		},
		{
			name: "missing and invalid optional metrics",
			sample: `{"last_active":"2026-12-01T12:00:00Z","host":{"swap_total":0},
				"state":{"net_in_speed":0.5,"swap_used":1,"load_1":-1,"load_5":null,"load_15":"2.0"}}`,
			check: func(t *testing.T, r *model.ExternalReport) {
				m := r.Resource.ResourceMetrics
				if m.Network != (model.NetworkReport{}) || m.Load != (model.LoadReport{}) ||
					m.Swap.TotalBytes == nil || *m.Swap.TotalBytes != 0 || m.Swap.UsedBytes != nil {
					t.Fatalf("incorrect resource mapping: %+v", m)
				}
				for field, state := range map[string]string{
					"network.rx_bytes_per_second": model.FieldInvalid,
					"network.tx_bytes_per_second": model.FieldMissing,
					"swap.used_bytes":             model.FieldInvalid,
					"load.avg_1m":                 model.FieldInvalid,
					"load.avg_5m":                 model.FieldMissing,
					"load.avg_15m":                model.FieldInvalid,
				} {
					if r.Fields[field] != state {
						t.Errorf("%s availability = %q, want %q", field, r.Fields[field], state)
					}
				}
			},
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			var record object
			if err := json.Unmarshal([]byte(tc.sample), &record); err != nil {
				t.Fatal(err)
			}
			got, err := resource(record, "42")
			if err != nil || got == nil {
				t.Fatal(got, err)
			}
			tc.check(t, got)
		})
	}
}
