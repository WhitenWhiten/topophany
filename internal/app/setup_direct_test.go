package app

import (
	"encoding/pem"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/WhitenWhiten/topophany/internal/direct"
)

func TestDirectSetupRejectsInvalidCredentialsBeforeConnecting(t *testing.T) {
	var hits atomic.Int32
	hub := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		hits.Add(1)
		w.WriteHeader(http.StatusUnauthorized)
	}))
	defer hub.Close()
	const secret = "synthetic-private-value"
	for _, tc := range []struct{ name, auth, credential string }{
		{"missing account", "password\n\n", secret},
		{"long account", "password\n" + strings.Repeat("a", 257) + "\n", secret},
		{"empty password", "password\naccount\n", "\n"},
		{"long password", "password\naccount\n", secret + strings.Repeat("a", 4096)},
		{"invalid UTF-8", "password\naccount\n", secret + "\xff"},
		{"empty token", "token\n", "\n"},
		{"malformed token", "token\n", secret + " token"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			root := filepath.Join(t.TempDir(), "direct")
			input := "desktop\nhub\nMy hub\nbeszel\n" + hub.URL + "\n" + tc.auth
			out, diag, err := invoke(input, "setup", "--task", "direct", "--direct-root", root, "--credential-file", credentialFile(t, tc.credential))
			if err == nil || direct.AsError(err).Code != "invalid_request" || strings.Contains(out+diag+err.Error(), secret) {
				t.Error("invalid credential was not rejected with a private input error")
			}
			if _, err := os.Stat(root); !os.IsNotExist(err) {
				t.Error("invalid credential created a profile")
			}
		})
	}
	if hits.Load() != 0 {
		t.Fatalf("invalid inputs reached the Hub %d times", hits.Load())
	}
}

func TestDirectSetupTransportAndFirstRead(t *testing.T) {
	sampledAt := time.Now().UTC().Truncate(time.Second)
	handler := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		switch r.URL.Path {
		case "/api/status-page/test":
			fmt.Fprint(w, `{"config":{"published":true},"publicGroupList":[{"monitorList":[{"id":42,"name":"Test monitor"}]}]}`)
		case "/api/status-page/heartbeat/test":
			fmt.Fprintf(w, `{"heartbeatList":{"42":[{"status":1,"time":%q,"ping":11}]}}`, sampledAt.Format(time.RFC3339))
		default:
			w.WriteHeader(http.StatusNotFound)
		}
	})
	plain := httptest.NewServer(handler)
	defer plain.Close()
	https := httptest.NewTLSServer(handler)
	defer https.Close()
	lanURL := strings.Replace(plain.URL, "127.0.0.1", "localhost", 1) + "/status/test"
	httpsURL := https.URL + "/status/test"
	caFile := filepath.Join(t.TempDir(), "ca.pem")
	if err := os.WriteFile(caFile, pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE", Bytes: https.Certificate().Raw}), 0600); err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct {
		name, url, answer, wantError string
		flags                        []string
	}{
		{name: "reject insecure by default", url: lanURL, answer: "\n", wantError: "explicitly allow HTTP"},
		{name: "confirm HTTP", url: lanURL, answer: "y\n"},
		{name: "HTTP flag", url: lanURL, flags: []string{"--allow-insecure"}},
		{name: "untrusted TLS", url: httpsURL, wantError: "TLS verification failed"},
		{name: "private CA", url: httpsURL, flags: []string{"--ca-file", caFile}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			root := filepath.Join(t.TempDir(), "direct")
			args := append([]string{"setup", "--task", "direct", "--direct-root", root}, tc.flags...)
			input := "desktop\nmonitors\nKuma\nuptime-kuma\n" + tc.url + "\n" + tc.answer + "anonymous\n#1\n"
			out, diag, err := invoke(input, args...)
			if tc.wantError != "" {
				if err == nil || !strings.Contains(err.Error(), tc.wantError) {
					t.Fatalf("expected %q, got %v", tc.wantError, err)
				}
				if _, err := os.Stat(root); !errors.Is(err, os.ErrNotExist) {
					t.Fatal("failed setup created a profile", err)
				}
				return
			}
			if err != nil || !strings.Contains(out, "Test monitor reported at "+sampledAt.Format(time.RFC3339)+" (up · 11 ms)") {
				t.Fatalf("setup output %q, diagnostics %q, error %v", out, diag, err)
			}
			store, err := direct.NewStore(root)
			if err != nil {
				t.Fatal(err)
			}
			profile, err := store.Load("desktop")
			if err != nil {
				t.Fatal(err)
			}
			source := profile.Sources[0].Source
			if source.AllowInsecure != (tc.url == lanURL) || (tc.url == httpsURL && source.CAFile != caFile) {
				t.Fatalf("incorrect saved transport options: %+v", source)
			}
		})
	}
}

func TestDirectSetupReportsMissingOrInaccessibleSamples(t *testing.T) {
	for _, tc := range []struct {
		name, want string
		status     int
	}{
		{name: "waiting", want: "Test monitor is waiting for its first upstream sample.", status: http.StatusOK},
		{name: "forbidden", want: "The source denied access.", status: http.StatusForbidden},
	} {
		t.Run(tc.name, func(t *testing.T) {
			h := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				w.Header().Set("Content-Type", "application/json")
				if r.URL.Path == "/api/status-page/test" {
					fmt.Fprint(w, `{"config":{"published":true},"publicGroupList":[{"monitorList":[{"id":42,"name":"Test monitor"}]}]}`)
					return
				}
				if r.URL.Path != "/api/status-page/heartbeat/test" {
					t.Error("unexpected request", r.URL.Path)
				}
				w.WriteHeader(tc.status)
				fmt.Fprint(w, `{"heartbeatList":{"42":[]}}`)
			}))
			defer h.Close()
			root := filepath.Join(t.TempDir(), "direct")
			input := "desktop\nkuma\nKuma\nuptime-kuma\n" + h.URL + "/status/test\nanonymous\n42\n"
			out, diag, err := invoke(input, "setup", "--task", "direct", "--direct-root", root)
			if err != nil || !strings.Contains(out, "Saved profile desktop") || !strings.Contains(out+diag, tc.want) ||
				strings.Contains(out, "reported at") {
				t.Fatalf("setup output %q, diagnostics %q, error %v", out, diag, err)
			}
		})
	}
}
