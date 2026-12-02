package probe

import (
	"context"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"syscall"
	"testing"

	"github.com/WhitenWhiten/topophany/internal/model"
	"github.com/WhitenWhiten/topophany/internal/source"
)

type interruptedSourceBody struct{}

func (interruptedSourceBody) Read([]byte) (int, error) { return 0, syscall.ECONNRESET }
func (interruptedSourceBody) Close() error             { return nil }

type interruptedSourceTransport struct{ status int }

func (tr interruptedSourceTransport) RoundTrip(*http.Request) (*http.Response, error) {
	return &http.Response{StatusCode: tr.status, Body: interruptedSourceBody{}, Header: http.Header{"Retry-After": {"25"}}}, nil
}

func TestSourceBodyReadFailureIsTransportError(t *testing.T) {
	src := model.Source{ID: "source", Target: "https://probe.invalid/", MaxResponseBytes: 16, MaxPages: 1}
	sio, err := newSourceIO(model.Config{}, src)
	if err != nil {
		t.Fatal(err)
	}
	sio.(*sourceIO).client.Transport = interruptedSourceTransport{200}
	if _, err = sio.Get(context.Background(), src, "", nil, 16); source.Code(err) != "transport_error" {
		t.Fatalf("body read failure = %v", err)
	}
	if _, err = readAtMost(io.LimitReader(strings.NewReader("too long"), 8), 4); err != errBodyTooLarge {
		t.Fatalf("oversized body = %v", err)
	}
}

func TestSourceRejectionsPreserveStatusWithoutReadingErrorPages(t *testing.T) {
	src := model.Source{ID: "source", Target: "https://probe.invalid/", MaxResponseBytes: 16, MaxPages: 4}
	sio, err := newSourceIO(model.Config{}, src)
	if err != nil {
		t.Fatal(err)
	}
	defer sio.Close()
	for _, status := range []int{401, 403, 429, 503} {
		sio.(*sourceIO).client.Transport = interruptedSourceTransport{status}
		resp, err := sio.Get(t.Context(), src, "", nil, 16)
		if err != nil || resp.Status != status || resp.RetryAfter != "25" || len(resp.Body) != 0 {
			t.Fatalf("status %d: %+v, %v", status, resp, err)
		}
	}
}

func TestSourceIOStaysOnOriginBoundsBodiesAndDoesNotRedirect(t *testing.T) {
	var next int32
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/data":
			w.Header().Set("Content-Type", "application/json")
			_, _ = w.Write([]byte("hello"))
		case "/big":
			_, _ = w.Write([]byte(strings.Repeat("x", 32)))
		case "/redirect":
			http.Redirect(w, r, "/next", http.StatusFound)
		case "/next":
			atomic.AddInt32(&next, 1)
			_, _ = w.Write([]byte("followed"))
		default:
			http.NotFound(w, r)
		}
	}))
	defer srv.Close()
	t.Setenv("HTTP_PROXY", "http://127.0.0.1:1")
	src := model.Source{ID: "source", Adapter: "synthetic-list", Observer: "home", Target: srv.URL + "/api", CredentialEnv: "TOPO_SOURCE_TOKEN", MaxResponseBytes: 16, MaxPages: 2}
	t.Setenv("TOPO_SOURCE_TOKEN", "synthetic-token")
	c := model.Config{}
	sio, err := newSourceIO(c, src)
	if err != nil {
		t.Fatal(err)
	}
	ctx := context.Background()
	cred, err := sio.Credential(ctx, src)
	if err != nil || cred != "synthetic-token" {
		t.Fatalf("credential = %q, %v", cred, err)
	}
	resp, err := sio.Get(ctx, src, "/data", map[string]string{"Authorization": "Bearer token"}, 5)
	if err != nil || resp.Status != 200 || string(resp.Body) != "hello" || resp.ContentType != "application/json" {
		t.Fatalf("response = %+v, %v", resp, err)
	}
	if _, err := sio.Get(ctx, src, "/big", nil, 5); err == nil {
		t.Fatal("oversized body accepted")
	}
	if _, err := sio.Get(ctx, src, "http://example.invalid/data", nil, 5); err == nil {
		t.Fatal("cross-origin page accepted")
	}
	if _, err := sio.Get(ctx, src, "/data", map[string]string{"X-Test": "a\r\nInjected: x"}, 5); err == nil {
		t.Fatal("header injection accepted")
	}
	if _, err := sio.Get(ctx, src, "/data", map[string]string{"Host": "other.invalid"}, 5); err == nil {
		t.Fatal("transport-owned header accepted")
	}
	redirectSource := src
	redirectSource.MaxResponseBytes = 1024
	sioRedirect, err := newSourceIO(c, redirectSource)
	if err != nil {
		t.Fatal(err)
	}
	resp, err = sioRedirect.Get(ctx, redirectSource, "/redirect", nil, 1024)
	if err != nil || resp.Status != http.StatusFound || atomic.LoadInt32(&next) != 0 {
		t.Fatalf("redirect = %+v, next=%d, err=%v", resp, atomic.LoadInt32(&next), err)
	}
	// Two successful/page-budget calls were already spent above; a fresh IO
	// proves the page limit itself.
	sio2, err := newSourceIO(c, src)
	if err != nil {
		t.Fatal(err)
	}
	for i := 0; i < 2; i++ {
		if _, err := sio2.Get(ctx, src, "/data", nil, 16); err != nil {
			t.Fatal(err)
		}
	}
	if _, err := sio2.Get(ctx, src, "/data", nil, 16); err == nil {
		t.Fatal("page budget not enforced")
	}
}

func TestSourceIOCredentialMissingAndInvalidTarget(t *testing.T) {
	src := model.Source{ID: "source", Adapter: "synthetic-list", Observer: "home", Target: "https://probe.invalid/api", CredentialEnv: "TOPO_MISSING_SOURCE_TOKEN", MaxResponseBytes: 1024, MaxPages: 1}
	t.Setenv("TOPO_MISSING_SOURCE_TOKEN", "")
	sio, err := newSourceIO(model.Config{}, src)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := sio.Credential(context.Background(), src); err == nil {
		t.Fatal("missing credential accepted")
	}
	if _, err := newSourceIO(model.Config{}, model.Source{ID: "bad", Adapter: "synthetic-list", Observer: "home", Target: "ftp://probe.invalid/file"}); err == nil {
		t.Fatal("non-HTTP source target accepted")
	}
}

func TestSourceIOUsesBoundCredentialAndResponseBudget(t *testing.T) {
	src := model.Source{ID: "inventory", Target: "https://inventory.invalid", CredentialEnv: "TOPO_INVENTORY_TEST", MaxResponseBytes: 16, MaxPages: 1}
	t.Setenv(src.CredentialEnv, "fixture-token")
	for _, custom := range []bool{false, true} {
		var sio source.IO
		var err error
		calls := 0
		if custom {
			sio, err = SourceIO(model.Config{}, src, func(_ context.Context, actual model.Source) (string, error) {
				calls++
				if actual != src {
					t.Fatal("resolver received a different source")
				}
				return "fixture-token", nil
			})
		} else {
			sio, err = newSourceIO(model.Config{}, src)
		}
		if err != nil {
			t.Fatal(err)
		}
		t.Cleanup(sio.Close)
		page := src
		page.CredentialEnv = ""
		page.MaxResponseBytes++
		if token, err := sio.Credential(t.Context(), page); err != nil || token != "fixture-token" {
			t.Fatal("credential selection changed", err)
		}
		if _, err := sio.Get(t.Context(), page, "", nil, page.MaxResponseBytes); source.Code(err) != "response_budget" || sio.Pages() != 0 {
			t.Fatal("request escaped the configured byte limit", err)
		}
		page.ID = "different"
		if _, err := sio.Credential(t.Context(), page); source.Code(err) != "wrong_source" || custom && calls != 1 {
			t.Fatal("unexpected resolver access for a different source", err)
		}
	}
}

func TestSourcePagesReuseConnectionsOnlyWithinOneCollection(t *testing.T) {
	var connections atomic.Int32
	server := httptest.NewUnstartedServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		_, _ = io.WriteString(w, "page")
	}))
	server.Config.ConnState = func(_ net.Conn, state http.ConnState) {
		if state == http.StateNew {
			connections.Add(1)
		}
	}
	server.Start()
	defer server.Close()
	src := model.Source{ID: "inventory", Target: server.URL, MaxResponseBytes: 16, MaxPages: 2, TimeoutSeconds: 5}
	for round := int32(1); round <= 2; round++ {
		sio, err := newSourceIO(model.Config{}, src)
		if err != nil {
			t.Fatal(err)
		}
		for _, page := range []string{"/one", "/two"} {
			resp, err := sio.Get(t.Context(), src, page, nil, 16)
			if err != nil || string(resp.Body) != "page" {
				sio.Close()
				t.Fatal(resp, err)
			}
		}
		sio.Close()
		if connections.Load() != round {
			t.Fatalf("%d collections opened %d connections", round, connections.Load())
		}
	}
}
