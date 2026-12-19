package api

import (
	"bytes"
	"compress/gzip"
	"encoding/json"
	"io"
	"math/rand/v2"
	"net/http"
	"net/http/httptest"
	"slices"
	"testing"
	"time"

	"github.com/WhitenWhiten/topophany/internal/client"
	"github.com/WhitenWhiten/topophany/internal/model"
	"github.com/WhitenWhiten/topophany/internal/testkit"
)

func TestSnapshotCompressionNegotiationAndCacheBudget(t *testing.T) {
	s, handler, _ := fixture(t)
	for _, tc := range []struct {
		header string
		gzip   bool
	}{
		{"", false}, {"br", false}, {"gzip", true}, {"GZip; q=0.5", true}, {"gzip;q=0, *;q=1", false},
		{"*", true}, {"gzip;q=NaN", false}, {"gzip;q=2", false}, {"gzip;q=broken", false},
	} {
		t.Run(tc.header, func(t *testing.T) {
			r := httptest.NewRequest("GET", "/v1/snapshot", nil)
			r.Header.Set("Authorization", "Bearer "+viewerToken)
			r.Header.Set("Accept-Encoding", tc.header)
			w := httptest.NewRecorder()
			handler.ServeHTTP(w, r)
			if w.Code != http.StatusOK || (w.Header().Get("Content-Encoding") == "gzip") != tc.gzip {
				t.Fatal(w.Code, w.Header())
			}
			body := w.Body.Bytes()
			if tc.gzip {
				z, err := gzip.NewReader(bytes.NewReader(body))
				if err != nil {
					t.Fatal(err)
				}
				body, err = io.ReadAll(z)
				z.Close()
				if err != nil {
					t.Fatal(err)
				}
			}
			raw, _, _ := s.cachedSnapshot(s.generation(), "", "principal")
			if !bytes.Equal(body, raw) {
				t.Fatal("compressed and identity snapshots differ")
			}
		})
	}
	held := 0
	for key, raw := range s.snapshotCache {
		held += len(raw) + len(s.snapshotGzip[key])
	}
	if held != s.snapshotCacheBytes || held > 32<<20 {
		t.Fatal("compressed cache not charged", held, s.snapshotCacheBytes)
	}
}

func TestSnapshotCompressionIsLazyAndReusesIdentityCapture(t *testing.T) {
	s, _, _ := fixture(t)
	g := s.generation()
	raw, status, code := s.cachedSnapshot(g, "", "viewer")
	if status != http.StatusOK || code != "" {
		t.Fatal(status, code)
	}
	if len(s.snapshotGzip) != 0 || s.snapshotCacheBytes != len(raw) {
		t.Fatal("identity request paid for unused compression")
	}
	builds := s.snapshotBuilds
	body, status, code := s.snapshotRepresentation(g, "", "viewer", true, "")
	if status != http.StatusOK || code != "" || body.encoding != "gzip" {
		t.Fatal(status, code, body.encoding)
	}
	if s.snapshotBuilds != builds || s.snapshotCacheBytes != len(raw)+len(body.data) {
		t.Fatal("lazy compression rebuilt state or bypassed accounting")
	}
	again, _, _ := s.snapshotRepresentation(g, "", "viewer", true, "")
	plain, _, _ := s.cachedSnapshot(g, "", "viewer")
	if &again.data[0] != &body.data[0] || !bytes.Equal(plain, raw) {
		t.Fatal("representations were rebuilt or identity changed")
	}
}

func TestLazyCompressionEvictsWithinBudgetAndRemembersNoSavings(t *testing.T) {
	s, _, _ := fixture(t)
	// Fill the byte budget, then request gzip for an existing identity entry.
	raw := bytes.Repeat([]byte("topophany"), 1024)
	s.snapshotCache = map[string][]byte{"wanted": raw, "other": make([]byte, (32<<20)-len(raw))}
	s.snapshotGzip = map[string][]byte{}
	s.snapshotCacheBytes = 32 << 20
	body := s.snapshotResponse("wanted", true)
	if body.encoding != "gzip" || !bytes.Equal(s.snapshotCache["wanted"], raw) {
		t.Fatal("requested representation lost during eviction")
	}
	if _, kept := s.snapshotCache["other"]; kept || s.snapshotCacheBytes != len(raw)+len(body.data) {
		t.Fatal("lazy gzip exceeded budget or evicted the wrong entry")
	}
	// An unhelpful result is cached too, so repeated requests need no work.
	noise := make([]byte, 2048)
	random := rand.New(rand.NewPCG(17, 91))
	for i := range noise {
		noise[i] = byte(random.Uint32())
	}
	for key, input := range map[string][]byte{"small": []byte("{}"), "incompressible": noise} {
		s.snapshotCache[key] = input
		s.snapshotCacheBytes += len(input)
		before := s.snapshotCacheBytes
		for range 3 {
			got := s.snapshotResponse(key, true)
			if zipped, tried := s.snapshotGzip[key]; !tried || zipped != nil || got.encoding != "" || !bytes.Equal(got.data, input) || s.snapshotCacheBytes != before {
				t.Fatal("unhelpful compression was not remembered", key)
			}
		}
	}
}

func TestSnapshotCacheRefreshesAfterClockRollback(t *testing.T) {
	s, handler, _ := fixture(t)
	clock := s.Now()
	s.Now = func() time.Time { return clock }
	first := request(handler, "GET", "/v1/snapshot", viewerToken, "", nil)
	clock = clock.Add(-time.Minute)
	second := request(handler, "GET", "/v1/snapshot", viewerToken, "", nil)
	var snap model.Snapshot
	if first.Code != http.StatusOK || second.Code != http.StatusOK || json.Unmarshal(second.Body.Bytes(), &snap) != nil || !snap.GeneratedAt.Equal(clock) {
		t.Fatal("clock rollback reused a snapshot from the future", second.Code)
	}
}

func TestHistoryAndRollupsNegotiateGzip(t *testing.T) {
	s, handler, b := fixture(t)
	s.WebOrigin = "https://viewer.example"
	b.Observations = nil
	for i := range 100 {
		at := s.Now().Add(-time.Duration(100-i) * 5 * time.Minute)
		b.Observations = append(b.Observations, testkit.Observation(s.Config, "home-http", uint64(i+1), at, "ok"))
	}
	if w := request(handler, "POST", "/v1/observations", workerToken, "application/json", payload(t, b)); w.Code != http.StatusAccepted {
		t.Fatal(w.Code, w.Body.String())
	}
	get := func(path, header string) *httptest.ResponseRecorder {
		t.Helper()
		r := httptest.NewRequest(http.MethodGet, path, nil)
		r.Header.Set("Authorization", "Bearer "+viewerToken)
		r.Header.Set("Origin", s.WebOrigin)
		if header != "" {
			r.Header.Set("Accept-Encoding", header)
		}
		w := httptest.NewRecorder()
		handler.ServeHTTP(w, r)
		if w.Code != http.StatusOK {
			t.Fatal(path, w.Code, w.Body.String())
		}
		return w
	}
	for _, path := range []string{"/v1/history?check=home-http&limit=100", "/v1/rollups?check=home-http&step=5m&span=12h"} {
		plain := get(path, "")
		zipped := get(path, "br, gzip")
		t.Logf("%s identity=%d gzip=%d bytes", path, plain.Body.Len(), zipped.Body.Len())
		vary := zipped.Header().Values("Vary")
		if zipped.Header().Get("Content-Encoding") != "gzip" || zipped.Body.Len() >= plain.Body.Len() ||
			!slices.Contains(vary, "Origin") || !slices.Contains(vary, "Accept-Encoding") || zipped.Header().Get("Cache-Control") != "no-store" {
			t.Fatal(path, zipped.Header())
		}
		z, err := gzip.NewReader(zipped.Body)
		if err != nil {
			t.Fatal(err)
		}
		body, err := io.ReadAll(z)
		z.Close()
		if err != nil || !bytes.Equal(body, plain.Body.Bytes()) {
			t.Fatal(path, "encoding changed the JSON", err)
		}
		refused := get(path, "gzip;q=0, *;q=1")
		if refused.Header().Get("Content-Encoding") != "" || !bytes.Equal(refused.Body.Bytes(), body) {
			t.Fatal(path, "explicit gzip refusal ignored")
		}
	}
	if small := get("/v1/history?check=home-http&limit=1", "gzip"); small.Header().Get("Content-Encoding") != "" {
		t.Fatal("compressed a small history")
	}
	if s.snapshotCacheBytes != 0 {
		t.Fatal("uncached reads occupied snapshot storage")
	}
	srv := httptest.NewServer(handler)
	defer srv.Close()
	cl, err := client.New(client.Profile{Project: s.Config.Project, Servers: []client.Endpoint{{URL: srv.URL, Token: viewerToken}}})
	if err != nil {
		t.Fatal(err)
	}
	defer cl.Close()
	if h, _, err := cl.History(t.Context(), "home-http", 100); err != nil || len(h.Entries) != 100 {
		t.Fatal("client history", len(h.Entries), err)
	}
	if r, _, err := cl.Rollups(t.Context(), "home-http", "5m", "12h"); err != nil || r.Total.Samples != 100 {
		t.Fatal("client rollups", r.Total.Samples, err)
	}
}

func TestGzipNegotiationAcrossHeaderLines(t *testing.T) {
	_, handler, _ := fixture(t)
	for _, tc := range []struct {
		lines []string
		want  bool
	}{
		{[]string{"br", "GZip; q=0.8"}, true},
		{[]string{"*;q=1", "gzip;q=0"}, false},
		{[]string{"gzip", "gzip;q=0"}, false},
		{[]string{"gzip;q=0; q=1", "*"}, false},
		{[]string{"br", "*;q=0", "gzip"}, true},
	} {
		r := httptest.NewRequest(http.MethodGet, "/v1/snapshot", nil)
		r.Header.Set("Authorization", "Bearer "+viewerToken)
		for _, line := range tc.lines {
			r.Header.Add("Accept-Encoding", line)
		}
		w := httptest.NewRecorder()
		handler.ServeHTTP(w, r)
		if w.Code != http.StatusOK || (w.Header().Get("Content-Encoding") == "gzip") != tc.want {
			t.Errorf("headers %q: status %d, encoding %q", tc.lines, w.Code, w.Header().Get("Content-Encoding"))
		}
	}
}

func BenchmarkViewerGzipNegotiation(b *testing.B) {
	header := http.Header{"Accept-Encoding": {"br, gzip;q=0.8, *;q=0"}}
	b.ReportAllocs()
	for b.Loop() {
		if !acceptsGzip(header) {
			b.Fatal("gzip not negotiated")
		}
	}
}

func TestCollectorRetiresSnapshotAfterLastViewerAndReload(t *testing.T) {
	for _, mode := range []string{"ledger", "alerts", "reload"} {
		t.Run(mode, func(t *testing.T) {
			s, _, _ := fixture(t)
			g, now := s.generation(), s.Now()
			response, status, code := s.snapshotRepresentation(g, "", "principal", true, "")
			if status != http.StatusOK || response.encoding != "gzip" || s.snapshotCacheBytes == 0 {
				t.Fatal(status, code)
			}
			original := bytes.Clone(response.data)
			evaluation := s.evaluation
			s.expireSnapshot(now.Add(time.Second - time.Nanosecond))
			s.expireSnapshot(now.Add(-time.Second))
			if s.snapshotBuilds != 1 || s.snapshotMisses["principal"] != 1 {
				t.Fatal("early eviction reset admission")
			}
			switch mode {
			case "ledger":
				if _, err := s.ObserveLedger(now.Add(time.Second), true); err != nil {
					t.Fatal(err)
				}
			case "alerts":
				if _, _, err := s.ObserveWith(now.Add(time.Second), true, nil); err != nil {
					t.Fatal(err)
				}
			case "reload":
				if err := s.Reload(s.Config, s.Auth); err != nil {
					t.Fatal(err)
				}
			}
			if s.snapshotGen != nil || s.snapshotEvidence != nil || s.snapshotStorage.Observers != nil ||
				s.snapshotCache != nil || s.snapshotGzip != nil || s.snapshotAvailable != nil ||
				s.snapshotMisses != nil || s.snapshotBuilds != 0 || s.snapshotCacheBytes != 0 {
				t.Fatal("retained old snapshot")
			}
			if mode == "reload" && (s.evaluation != nil || s.evaluationGen != nil) || mode != "reload" && s.evaluation != evaluation {
				t.Fatal("wrong evaluation lifetime")
			}
			if !bytes.Equal(response.data, original) {
				t.Fatal("modified active writer's bytes")
			}
			if _, status, code := s.cachedSnapshot(s.generation(), "", "principal"); status != http.StatusOK || s.snapshotBuilds != 1 {
				t.Fatal(status, code)
			}
		})
	}
}
