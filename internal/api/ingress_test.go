package api

import (
	"crypto/tls"
	"encoding/json"
	"net/http"
	"strings"
	"testing"
	"time"

	"github.com/WhitenWhiten/topophany/internal/model"
)

func TestViewerIngressSourcesArePseudonymousByDefault(t *testing.T) {
	srv, h, b := fixture(t)
	if w := request(h, "POST", "/v1/observations", workerToken, "application/json", payload(t, b)); w.Code != 202 {
		t.Fatalf("ingest: %d %s", w.Code, w.Body.String())
	}
	ing := NewIngressCounter(time.Minute)
	ing.now = srv.Now
	ing.recordFailure("100.74.137.62", "tls_timeout")
	ing.recordFailure("100.74.137.62", "connection_closed")
	srv.Ingress = ing

	w := request(h, "GET", "/v1/snapshot", viewerToken, "", nil)
	if w.Code != 200 {
		t.Fatalf("snapshot: %d %s", w.Code, w.Body.String())
	}
	var snap model.Snapshot
	if err := json.Unmarshal(w.Body.Bytes(), &snap); err != nil {
		t.Fatal(err)
	}
	if snap.Ingress == nil || snap.Ingress.Failures != 2 || snap.Ingress.SourceCount != 1 || len(snap.Ingress.Sources) != 1 {
		t.Fatalf("snapshot did not carry ingress: %+v", snap.Ingress)
	}
	got := snap.Ingress.Sources[0]
	if got.Address == "100.74.137.62" || !strings.HasPrefix(got.Address, "source-") {
		t.Fatalf("viewer learned the raw source address: %+v", got)
	}
	if got.Count != 2 {
		t.Fatalf("pseudonym lost the count: %+v", got)
	}
}

func TestIngressCountsOnlyClosedTLSConnections(t *testing.T) {
	now := time.Date(2026, 10, 17, 12, 0, 0, 0, time.UTC)
	c := NewIngressCounter(time.Minute)
	c.now = func() time.Time { return now }
	plain, _ := sourcePipe(t, "[2001:db8::1]:443")
	tlsConn := tls.Server(plain, &tls.Config{})
	if kind := c.ConnectionState(tlsConn, http.StateNew); kind != "" {
		t.Fatalf("new connection was counted: %s", kind)
	}
	if err := plain.Close(); err != nil {
		t.Fatal(err)
	}
	if kind := c.ConnectionState(plain, http.StateClosed); kind != "" {
		t.Fatalf("closed plaintext connection was counted: %s", kind)
	}
	if kind := c.ConnectionState(tlsConn, http.StateClosed); kind != "connection_closed" {
		t.Fatalf("uncompleted TLS handshake classified as %q", kind)
	}
	got := c.Summary(now)
	if got == nil || got.Failures != 1 || got.SourceCount != 1 || got.Sources[0].Address != "2001:db8::1" || !got.Last.Equal(now) {
		t.Fatalf("counted %+v", got)
	}
}

func TestIngressZeroValueIsSafe(t *testing.T) {
	var c IngressCounter
	c.recordFailure("192.0.2.1", "connection_closed")
	if got := c.Summary(time.Now()); got != nil {
		t.Fatalf("zero counter counted: %+v", got)
	}
}

func TestIngressShowsTheBusiestAndCountsEverySource(t *testing.T) {
	now := time.Date(2026, 10, 17, 12, 0, 0, 0, time.UTC)
	c := NewIngressCounter(time.Minute)
	c.now = func() time.Time { return now }
	for i := 0; i < 12; i++ {
		c.recordFailure("192.0.2."+itoa(i), "connection_closed")
	}
	got := c.Summary(now)
	if got == nil || got.Failures != 12 || got.SourceCount != 12 || got.Truncated {
		t.Fatalf("source count: %+v", got)
	}
	if len(got.Sources) != shownIngressSources {
		t.Fatalf("source list not bounded: %+v", got.Sources)
	}
}

func TestIngressForgetsOutsideTheWindowAndBoundsSources(t *testing.T) {
	now := time.Date(2026, 10, 17, 12, 0, 0, 0, time.UTC)
	c := NewIngressCounter(time.Minute)
	c.now = func() time.Time { return now }
	c.recordFailure("10.0.0.1", "connection_closed")
	if s := c.Summary(now); s == nil || s.Failures != 1 {
		t.Fatal("failure not counted", s)
	}
	now = now.Add(2 * time.Minute)
	if s := c.Summary(now); s != nil {
		t.Fatal("failure outlived its window", s)
	}

	// More addresses than the bound must not grow the map without limit.
	// A live source already in the map must survive the flood, and failures
	// from addresses that cannot be tracked still count in the total.
	c.recordFailure("192.0.2.10", "connection_closed")
	for i := 0; i < maxIngressSources+32; i++ {
		now = now.Add(time.Millisecond)
		c.recordFailure("10.1."+itoa(i/256)+"."+itoa(i%256), "connection_closed")
	}
	if len(c.sources) > maxIngressSources {
		t.Fatalf("source map grew past its bound: %d", len(c.sources))
	}
	if _, ok := c.sources["192.0.2.10"]; !ok {
		t.Fatal("a live source was evicted to make room")
	}
	s := c.Summary(now)
	if s == nil || s.Failures != 1+maxIngressSources+32 || s.SourceCount != maxIngressSources || !s.Truncated {
		t.Fatalf("summary lost failures or sources: %+v", s)
	}
	if len(s.Sources) > shownIngressSources {
		t.Fatalf("summary not bounded: %+v", s)
	}
}

func TestIngressWindowIsRollingNotLifetime(t *testing.T) {
	base := time.Date(2026, 10, 17, 12, 0, 0, 0, time.UTC)
	now := base
	c := NewIngressCounter(10 * time.Minute)
	c.now = func() time.Time { return now }
	for i := 0; i < 30; i++ {
		now = base.Add(time.Duration(i) * time.Minute)
		c.recordFailure("192.0.2.10", "connection_closed")
	}
	got := c.Summary(base.Add(29 * time.Minute))
	if got == nil {
		t.Fatal("rolling window lost every failure")
	}
	if got.Failures >= 30 {
		t.Fatalf("window kept a lifetime count: %+v", got)
	}
	if got.Failures < 9 || got.Failures > 11 {
		t.Fatalf("window count is not the last ten minutes: %+v", got)
	}
}

func itoa(n int) string {
	if n == 0 {
		return "0"
	}
	var b [8]byte
	i := len(b)
	for n > 0 {
		i--
		b[i] = byte('0' + n%10)
		n /= 10
	}
	return string(b[i:])
}

func TestSnapshotCarriesIngressHandshakeFailures(t *testing.T) {
	srv, h, b := fixture(t)
	if w := request(h, "POST", "/v1/observations", workerToken, "application/json", payload(t, b)); w.Code != 202 {
		t.Fatalf("ingest: %d %s", w.Code, w.Body.String())
	}
	ing := NewIngressCounter(time.Minute)
	ing.now = srv.Now
	ing.recordFailure("100.74.137.62", "tls_timeout")
	ing.recordFailure("100.74.137.62", "connection_closed")
	srv.Ingress = ing
	srv.ExposeIngressSources = true

	w := request(h, "GET", "/v1/snapshot", viewerToken, "", nil)
	if w.Code != 200 {
		t.Fatalf("snapshot: %d %s", w.Code, w.Body.String())
	}
	var snap model.Snapshot
	if err := json.Unmarshal(w.Body.Bytes(), &snap); err != nil {
		t.Fatal(err)
	}
	if snap.Ingress == nil || snap.Ingress.Failures != 2 || snap.Ingress.SourceCount != 1 || len(snap.Ingress.Sources) != 1 {
		t.Fatalf("snapshot did not carry ingress: %+v", snap.Ingress)
	}
	if snap.Ingress.Sources[0].Address != "100.74.137.62" || snap.Ingress.Sources[0].Count != 2 {
		t.Fatalf("source summary: %+v", snap.Ingress.Sources)
	}
}
