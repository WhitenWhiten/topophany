package client

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/WhitenWhiten/topophany/internal/engine"
	"github.com/WhitenWhiten/topophany/internal/model"
	"github.com/WhitenWhiten/topophany/internal/testkit"
)

func TestOmittedTopologyRequiresMatchingEndpointRevision(t *testing.T) {
	full := snapshot()
	for _, tc := range []string{"uncached", "wrong-revision", "embedded-topology"} {
		t.Run(tc, func(t *testing.T) {
			slim := full
			slim.TopologyOmitted = true
			slim.Topology = model.Config{}
			if tc == "wrong-revision" {
				slim.Revision = "aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa"
			}
			if tc == "embedded-topology" {
				slim.Topology = full.Topology
			}
			srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { json.NewEncoder(w).Encode(slim) }))
			defer srv.Close()
			cl := newClient(t, srv.URL)
			if tc != "uncached" {
				cl.rememberTopology(srv.URL, full)
			} else {
				cl.rememberTopology("another collector", full)
			}
			if _, _, err := cl.Snapshot(context.Background(), ""); err == nil {
				t.Fatal("unbound topology accepted")
			}
		})
	}
}

func TestOmittedTopologyRejectsExplicitNull(t *testing.T) {
	s := snapshot()
	known := cachedTopology{s.Revision, s.Topology}
	s.TopologyOmitted, s.Topology = true, model.Config{}
	raw, err := json.Marshal(s)
	if err != nil {
		t.Fatal(err)
	}
	var got model.Snapshot
	if err := decodeSnapshot(raw, &got, known); err != nil {
		t.Fatal(err)
	}
	raw = bytes.Replace(raw, []byte("{"), []byte(`{"topology":null,`), 1)
	if err := decodeSnapshot(raw, &model.Snapshot{}, known); err == nil {
		t.Fatal("explicit null treated as an omitted topology")
	}
}

// Include the wire checks, topology ownership and evidence validation of a
// real refresh. Keep transport, fixture construction and encoding out of time.
func BenchmarkDecodeSnapshot(b *testing.B) {
	c := testkit.Config()
	base := c.Checks[0]
	c.Checks = nil
	now := time.Now().UTC()
	var rows []model.Observation
	for i := range 128 {
		check := base
		check.ID = fmt.Sprintf("http-%d", i)
		c.Checks = append(c.Checks, check)
		rows = append(rows, testkit.Observation(c, check.ID, uint64(i+1), now, "ok"))
	}
	full := engine.Build(c, "fixture", "", rows, nil, now)
	known := cachedTopology{full.Revision, full.Topology}
	for _, mode := range []string{"full", "cached-topology"} {
		b.Run(mode, func(b *testing.B) {
			s := full
			if mode == "cached-topology" {
				s.TopologyOmitted, s.Topology = true, model.Config{}
			}
			raw, err := json.Marshal(s)
			if err != nil {
				b.Fatal(err)
			}
			b.SetBytes(int64(len(raw)))
			b.ReportAllocs()
			for b.Loop() {
				var got model.Snapshot
				if err := decodeSnapshot(raw, &got, known); err != nil {
					b.Fatal(err)
				}
			}
		})
	}
}
