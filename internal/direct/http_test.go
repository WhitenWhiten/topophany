package direct

import (
	"context"
	"encoding/json"
	"encoding/pem"
	"net"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/WhitenWhiten/topophany/internal/config"
	"github.com/WhitenWhiten/topophany/internal/model"
	"github.com/WhitenWhiten/topophany/internal/probe"
)

func TestDirectHTTPRequiresPerSourceConsent(t *testing.T) {
	for _, adapter := range []string{"beszel", "komari"} {
		for _, target := range []string{"http://192.168.31.160:8090", "http://100.86.138.20:8090", "http://monitor.example.test/prefix"} {
			t.Run(adapter+"/"+target, func(t *testing.T) {
				s := SourceConfig{ID: "test", Name: "Test", Adapter: adapter, URL: target, Interval: 30, Timeout: 8, Stale: 180, MaxAge: 180}
				if err := s.Validate(); AsError(err).Code != "invalid_request" {
					t.Fatal("non-loopback HTTP accepted without consent", err)
				}
				s.AllowInsecure = true
				if err := s.Validate(); err != nil {
					t.Fatal("explicit HTTP consent refused", err)
				}
				for _, invalid := range []string{"ftp://monitor.example.test", "http://user:secret@monitor.example.test", "http://monitor.example.test?token=secret", "http://monitor.example.test/a/../b"} {
					s.URL = invalid
					if err := s.Validate(); err == nil {
						t.Fatal("HTTP consent bypassed URL validation", invalid)
					}
				}
			})
		}
	}
	for _, value := range []string{"true", "false", "null", `"true"`, "1"} {
		var s SourceConfig
		err := json.Unmarshal([]byte(`{"allow_insecure":`+value+`}`), &s)
		valid := value == "true" || value == "false"
		if (err == nil) != valid || valid && s.AllowInsecure != (value == "true") {
			t.Fatalf("wrong boolean decoding for %s: %v", value, err)
		}
	}
}

func TestDirectHTTPConsentSurvivesSaveReloadAndResourceReads(t *testing.T) {
	for _, mode := range []string{"beszel-password", "beszel-env", "komari-token", "komari-anonymous"} {
		t.Run(mode, func(t *testing.T) {
			var r Request
			var now time.Time
			if strings.HasPrefix(mode, "beszel") {
				h := fixtureHub(t)
				r = testRequest(h)
				now = h.at
				if mode == "beszel-env" {
					t.Setenv("TOPO_HTTP_TEST_TOKEN", h.token)
					r.Auth = Auth{Mode: "env", Name: "TOPO_HTTP_TEST_TOKEN"}
				}
			} else {
				r, now, _ = komariFixture(t)
				if mode == "komari-anonymous" {
					r.Auth = Auth{Mode: "anonymous"}
				}
			}
			// A DNS hostname deliberately exercises the non-literal-loopback
			// policy while keeping every actual request on the test server.
			r.Source.URL = strings.Replace(r.Source.URL, "127.0.0.1", "localhost", 1)
			st := testStore(t)
			if _, connection, err := st.Authenticate(context.Background(), r); err == nil {
				connection.Close()
				t.Fatal("discovery allowed HTTP without consent")
			}
			r.Source.AllowInsecure = true
			p := saveFixture(t, st, r)
			reopened, err := NewStore(st.Root)
			if err != nil {
				t.Fatal(err)
			}
			p, err = reopened.Load(p.Profile)
			if err != nil || !p.Sources[0].Source.AllowInsecure {
				t.Fatal("HTTP consent was not persisted", err)
			}
			// Reusing a saved credential must retain the source's policy.
			r.Auth = Auth{Mode: "saved"}
			r.BaseRevision = p.Revision
			p = saveFixture(t, reopened, r)
			session, err := NewSession(context.Background(), reopened, p, Options{Now: func() time.Time { return now }})
			if err != nil {
				t.Fatal(err)
			}
			t.Cleanup(session.Close)
			ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
			defer cancel()
			session.Wait(ctx)
			snapshot, err := session.Snapshot("", now)
			if err != nil || snapshot.SourcesStatus.State != "ready" || len(snapshot.External) != 1 || snapshot.External[0].Report == nil {
				t.Fatal("HTTP resources unavailable after reload", err, snapshot.SourcesStatus)
			}
			// Runtime consent must not escape into collector topology JSON.
			c, err := p.Config()
			if err != nil {
				t.Fatal(err)
			}
			data, err := json.Marshal(c)
			if err != nil {
				t.Fatal(err)
			}
			var wire model.Config
			if err := json.Unmarshal(data, &wire); err != nil || wire.Sources[0].AllowInsecure {
				t.Fatal("direct HTTP consent leaked into wire topology", err)
			}
			runtime := probe.NewSourceRuntime(probe.ProductionSourceAdapters())
			if runtime.Validate(wire) == nil {
				t.Fatal("collector adapter accepted remote HTTP without direct consent")
			}
			p.Sources[0].Source.AllowInsecure = false
			if _, err := p.Config(); err == nil {
				t.Fatal("removing consent did not reject HTTP")
			}
		})
	}
}

func TestDirectHTTPConsentDoesNotDisableTLSVerification(t *testing.T) {
	server := httptest.NewTLSServer(http.NotFoundHandler())
	defer server.Close()
	for _, adapter := range []string{"beszel", "komari"} {
		t.Run(adapter, func(t *testing.T) {
			r := Request{Profile: "test", Source: SourceConfig{ID: "test", Name: "Test", Adapter: adapter, URL: server.URL, AllowInsecure: true, Interval: 30, Timeout: 8, Stale: 180, MaxAge: 180}, Auth: Auth{Mode: "token", Token: komariKey}}
			credential, connection, err := testStore(t).Authenticate(context.Background(), r)
			if err == nil {
				defer connection.Close()
				_, _, err = connection.Discover(context.Background(), credential)
			}
			if err == nil || AsError(err).Code != "tls_error" {
				t.Fatal("untrusted HTTPS accepted with HTTP consent", err)
			}
		})
	}
}

func TestSavedAuthBindsTrustedCAPath(t *testing.T) {
	h := fixtureHub(t)
	server := httptest.NewTLSServer(h.server.Config.Handler)
	t.Cleanup(server.Close)
	dir := t.TempDir()
	ca := filepath.Join(dir, "source.pem")
	if err := os.WriteFile(ca, pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE", Bytes: server.Certificate().Raw}), 0600); err != nil {
		t.Fatal(err)
	}
	for _, adapter := range []string{"beszel", "komari"} {
		t.Run(adapter, func(t *testing.T) {
			store := testStore(t)
			r := testRequest(h)
			r.Source.Adapter, r.Source.URL, r.Source.CAFile = adapter, server.URL, ca
			if adapter == "komari" {
				r.Auth = Auth{Mode: "token", Token: komariKey}
				r.Selected = []string{"d4c8d9a1-4ec5-4c1b-9b95-4c1b9b950000"}
			}
			cred, connection, err := store.Authenticate(t.Context(), r)
			if err != nil {
				t.Fatal(err)
			}
			connection.Close()
			if _, _, err := store.Save(t.Context(), r, cred, []System{{r.Selected[0], "Synthetic"}}); err != nil {
				t.Fatal(err)
			}
			r.Auth = Auth{Mode: "saved"}
			_, connection, err = store.Authenticate(t.Context(), r)
			if err != nil {
				t.Fatal("original trust configuration", err)
			}
			connection.Close()
			for _, changed := range []string{"", filepath.Join(dir, "different.pem")} {
				r.Source.CAFile = changed
				if _, conn, err := store.Authenticate(t.Context(), r); err == nil {
					conn.Close()
					t.Fatal("reused a saved credential with changed trust")
				} else if AsError(err).Code != "invalid_request" {
					t.Fatal("expected the stored trust check before opening a connection", err)
				}
			}
		})
	}
}

func TestBeszelDiscoveryReusesAndClosesHubConnection(t *testing.T) {
	h := fixtureHub(t)
	h.systems = 201
	var opened atomic.Int32
	closed := make(chan struct{}, 4)
	server := httptest.NewUnstartedServer(h.server.Config.Handler)
	server.Config.ConnState = func(_ net.Conn, state http.ConnState) {
		switch state {
		case http.StateNew:
			opened.Add(1)
		case http.StateClosed:
			closed <- struct{}{}
		}
	}
	server.Start()
	defer server.Close()
	r := testRequest(h)
	r.Source.URL = server.URL
	c, conn, err := testStore(t).Authenticate(t.Context(), r)
	if err != nil {
		t.Fatal(err)
	}
	systems, truncated, err := conn.Discover(t.Context(), c)
	conn.Close()
	if err != nil || truncated || len(systems) != 201 || opened.Load() != 1 {
		t.Fatalf("discovered %d systems over %d connections: %v", len(systems), opened.Load(), err)
	}
	select {
	case <-closed:
	case <-time.After(time.Second):
		t.Fatal("closing discovery retained its idle connection")
	}
}

func TestTopologyJSONCannotEnableDirectHTTPConsent(t *testing.T) {
	var s model.Source
	if err := json.Unmarshal([]byte(`{"target":"http://100.86.138.20:8090","allow_insecure":true}`), &s); err != nil || s.AllowInsecure {
		t.Fatal("topology JSON enabled runtime HTTP consent", err)
	}
	// The generic configuration gate must agree with the adapter gate.
	h := fixtureHub(t)
	r := testRequest(h)
	r.Source.URL = "http://100.86.138.20:8090"
	r.Source.AllowInsecure = true
	p := Profile{Profile: "test", Project: "test", Sources: []Entry{{Source: r.Source, Selected: []string{testObject}, Nodes: []Node{{ID: r.Source.ID + "." + testObject, ObjectID: testObject, Name: "Test"}}}}}
	c, err := p.Config()
	if err != nil {
		t.Fatal(err)
	}
	c.Sources[0].AllowInsecure = false
	if config.Validate(c) == nil {
		t.Fatal("collector topology allowed credentialed HTTP")
	}
}
