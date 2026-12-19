package api

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/WhitenWhiten/topophany/internal/config"
	"github.com/WhitenWhiten/topophany/internal/ledger"
	"github.com/WhitenWhiten/topophany/internal/model"
	"github.com/WhitenWhiten/topophany/internal/secure"
	"github.com/WhitenWhiten/topophany/internal/testkit"
)

func TestReloadRejectsOldAuthorityForEvidenceReads(t *testing.T) {
	s, _, _ := fixture(t)
	c := config.Clone(s.Config)
	c.Applications = []model.Application{{ID: "status-app", Name: "Current product"}}
	c.Services[0].Application = "status-app"
	viewer := s.Auth.Tokens[0]
	status := Principal{Role: "status", Products: []string{"status-app"}, TokenSHA256: secure.Hash(strings.Repeat("f", 64))}
	if err := s.Reload(c, Auth{Schema: 1, Tokens: []Principal{viewer, status}}); err != nil {
		t.Fatal(err)
	}
	admitted := s.generation()
	if err := s.Reload(c, Auth{Schema: 1, Tokens: []Principal{{Role: "viewer", TokenSHA256: secure.Hash(strings.Repeat("d", 64))}}}); err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct {
		path      string
		principal Principal
		read      func(http.ResponseWriter, *http.Request, authority)
	}{
		{"/v1/history?check=" + c.Checks[0].ID, viewer, s.history},
		{"/v1/rollups?check=" + c.Checks[0].ID, viewer, s.rollups},
		{"/v1/status", status, s.productStatus},
	} {
		w := httptest.NewRecorder()
		tc.read(w, httptest.NewRequest("GET", tc.path, nil), authority{tc.principal, admitted})
		if w.Code != http.StatusServiceUnavailable || w.Header().Get("Retry-After") != "1" || w.Body.String() != "{\"error\":\"topology_reloaded\"}\n" {
			t.Fatalf("%s returned %d %s", tc.path, w.Code, w.Body)
		}
	}
}

func TestReloadCannotExposeNewMetadataToOldViewer(t *testing.T) {
	srv, h, _ := fixture(t)
	now := srv.Now()
	srv.Ledger = ledger.New()
	if w := request(h, "GET", "/v1/snapshot", viewerToken, "", nil); w.Code != 200 {
		t.Fatal("could not warm the old generation cache", w.Code)
	}
	admitted, resume, done := make(chan struct{}), make(chan struct{}), make(chan struct{})
	var barrier, unblock sync.Once
	release := func() { unblock.Do(func() { close(resume) }) }
	t.Cleanup(func() {
		release()
		select {
		case <-done:
		case <-time.After(3 * time.Second):
			t.Error("admitted request did not finish")
		}
	})
	// allow reads the clock after admit has captured its immutable authority.
	srv.Now = func() time.Time {
		barrier.Do(func() { close(admitted); <-resume })
		return now
	}
	r := httptest.NewRequest("GET", "/v1/snapshot", nil)
	r.Header.Set("Authorization", "Bearer "+viewerToken)
	w := httptest.NewRecorder()
	go func() { defer close(done); h.ServeHTTP(w, r) }()
	select {
	case <-admitted:
	case <-time.After(3 * time.Second):
		t.Fatal("request did not reach the post-authentication barrier")
	}
	next := testkit.Config()
	o := next.Observers[0]
	o.ID = "new-private-observer"
	next.Observers = append(next.Observers, o)
	if e := config.Validate(next); e != nil {
		t.Fatal(e)
	}
	newViewer := strings.Repeat("d", 64)
	srv.Reload(next, Auth{Schema: 1, Tokens: []Principal{{TokenSHA256: secure.Hash(newViewer), Role: "viewer", Observer: ""}}})
	_, e := srv.Ledger.Observe(model.Snapshot{Incidents: []model.Incident{{ID: "new-private-incident", Scope: "new-private-observer/node/home", Summary: "new-generation metadata", Since: now}}}, now, true)
	if e != nil {
		t.Fatal(e)
	}
	release()
	select {
	case <-done:
	case <-time.After(3 * time.Second):
		t.Fatal("snapshot request did not finish")
	}
	if w.Code != 503 || !strings.Contains(w.Body.String(), "topology_reloaded") || w.Header().Get("Retry-After") != "1" || strings.Contains(w.Body.String(), "new-private") {
		t.Fatal("old authority received new metadata", w.Code, w.Body.String())
	}
	if w := request(h, "GET", "/v1/snapshot", viewerToken, "", nil); w.Code != 401 {
		t.Fatal("revoked token was accepted again", w.Code)
	}
	if w := request(h, "GET", "/v1/snapshot", newViewer, "", nil); w.Code != 200 || !strings.Contains(w.Body.String(), "new-private-observer") || !strings.Contains(w.Body.String(), "new-private-incident") {
		t.Fatal("new viewer could not read current metadata", w.Code, w.Body.String())
	}
}

func TestCollectorRetiresInactivePrincipalCounters(t *testing.T) {
	s, _, _ := fixture(t)
	clock := s.Now()
	s.Now = func() time.Time { return clock }
	key := scope(s.Auth.Tokens[0])
	if !s.allowBudget(key, 1) || !s.acquire(key, "viewer") || !s.acquire(key, "viewer") {
		t.Fatal("fixture admission")
	}
	s.release(key, "viewer")
	if err := s.Reload(s.Config, s.Auth); err != nil {
		t.Fatal(err)
	}
	if _, err := s.ObserveLedger(clock.Add(time.Hour), true); err != nil {
		t.Fatal(err)
	}
	if s.allowBudget(key, 1) || s.inflight[key] != 1 {
		t.Fatal("active limit reset by reload or evidence time")
	}
	s.release(key, "viewer")
	if len(s.inflight) != 0 {
		t.Fatal("retained inactive viewer")
	}
	for i := range 512 {
		k := secure.Hash(time.Unix(int64(i), 0).String())
		s.allow(k)
	}
	clock = clock.Add(time.Second)
	s.allow("preauth")
	if _, _, err := s.Observe(clock, true); err != nil {
		t.Fatal(err)
	}
	if len(s.limits) != 1 || s.limits["preauth"].Count != 1 {
		t.Fatal("expired keys retained or current budget lost", len(s.limits))
	}
}
