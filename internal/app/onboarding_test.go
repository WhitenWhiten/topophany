package app

import (
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/WhitenWhiten/topophany/internal/api"
	"github.com/WhitenWhiten/topophany/internal/client"
	"github.com/WhitenWhiten/topophany/internal/config"
	"github.com/WhitenWhiten/topophany/internal/direct"
)

func TestWebsiteSetupCreatesUsablePrivateEnrollment(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "website")
	if _, _, err := invoke("", "init", "--url", "https://example.invalid/health", "--dir", dir); err != nil {
		t.Fatal(err)
	}
	c, err := config.Load(filepath.Join(dir, "topology.json"))
	if err != nil {
		t.Fatal(err)
	}
	if len(c.Checks) != 1 || c.Checks[0].AvailabilityScope != "remote" {
		t.Fatal(c.Checks)
	}
	for _, code := range []int{200, 204, 301, 302, 307, 308} {
		if !slices.Contains(c.Checks[0].HTTP.Status, code) {
			t.Fatalf("missing accepted status %d", code)
		}
	}
	if _, err := api.LoadAuth(filepath.Join(dir, "auth.json"), c); err != nil {
		t.Fatal(err)
	}
	creds, err := client.Load(filepath.Join(dir, "credentials.json"))
	if err != nil {
		t.Fatal(err)
	}
	if creds.Profiles[creds.Active].Project != c.Project {
		t.Fatal("project mismatch")
	}
	if _, _, err := invoke("", "init", "--url", "https://example.invalid", "--dir", dir); err == nil {
		t.Fatal("overwrote existing enrollment")
	}
}

func TestWebsiteSetupQueryRequiresOptInAndKeepsItPrivate(t *testing.T) {
	const query = "secret-query-value"
	dir := filepath.Join(t.TempDir(), "website")
	input := "https://example.invalid/health?key=" + query + "\n" + dir + "\n"
	out, diag, err := invoke(input, "setup", "--task", "website", "--allow-query")
	if err != nil || strings.Contains(out+diag, query) {
		t.Fatal("setup failed or disclosed the query", err)
	}
	c, err := config.Load(filepath.Join(dir, "topology.json"))
	if err != nil || !config.HasLiteralSecret(c) || strings.Contains(config.Public(c).Endpoints[0].Address, query) {
		t.Fatal("query missing from private topology or disclosed by public topology", err)
	}
	dir = filepath.Join(t.TempDir(), "plaintext")
	if _, _, err := invoke("", "init", "--dir", dir, "--allow-query", "--url", "http://example.invalid/?key="+query); err == nil {
		t.Fatal("accepted a query over plaintext HTTP")
	}
}
func TestWebsiteSetupRejectsSecretsBeforeWriting(t *testing.T) {
	for _, raw := range []string{"ftp://example.invalid", "https://user:secret@example.invalid", "https://example.invalid/?token=secret", "https://example.invalid/#secret"} {
		dir := filepath.Join(t.TempDir(), "website")
		if _, _, err := invoke("", "init", "--url", raw, "--dir", dir); err == nil {
			t.Fatal("accepted unsafe URL")
		}
		if _, err := os.Stat(dir); !os.IsNotExist(err) {
			t.Fatal("created directory on invalid input")
		}
	}
}

func TestTaskSetupWebsiteAndIncompleteInput(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "website")
	if _, _, err := invoke("website\nhttps://example.invalid/health\n"+dir+"\n", "setup"); err != nil {
		t.Fatal(err)
	}
	if _, err := config.Load(filepath.Join(dir, "topology.json")); err != nil {
		t.Fatal(err)
	}
	empty := filepath.Join(t.TempDir(), "empty")
	if _, _, err := invoke("\n"+empty+"\n", "setup", "--task", "website"); err == nil {
		t.Fatal("blank website became demo")
	}
	if _, err := os.Stat(empty); !os.IsNotExist(err) {
		t.Fatal("wrote incomplete setup")
	}
	if _, _, err := invoke("", "setup"); err == nil {
		t.Fatal("EOF accepted")
	}
	if _, _, err := invoke("", "setup", "--task", "invalid"); err == nil {
		t.Fatal("invalid task accepted")
	}
}

func TestTaskSetupDirectReadsSelectedSampleAndReauthenticates(t *testing.T) {
	const id = "d4c8d9a1-4ec5-4c1b-9b95-4c1c8f930b0d"
	const secret = "synthetic-setup-api-key"
	const replacement = "replacement-setup-api-key"
	sampledAt := time.Now().UTC().Truncate(time.Second)
	var discoveries, reads atomic.Int32
	var rotated atomic.Bool
	h := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		wanted := secret
		if rotated.Load() {
			wanted = replacement
		}
		if r.Method != "GET" || r.Header.Get("Authorization") != "Bearer "+wanted {
			w.WriteHeader(http.StatusUnauthorized)
			return
		}
		w.Header().Set("Content-Type", "application/json")
		switch r.URL.Path {
		case "/api/admin/client/list":
			discoveries.Add(1)
			fmt.Fprintf(w, `[{"uuid":%q,"name":"Test server"}]`, id)
		case "/api/recent/" + id:
			reads.Add(1)
			fmt.Fprintf(w, `{"status":"success","data":[{"uuid":%q,"updated_at":%q,"cpu":{"usage":25}}]}`, id, sampledAt.Format(time.RFC3339))
		default:
			t.Error("unexpected source request", r.URL.Path)
			w.WriteHeader(http.StatusNotFound)
		}
	}))
	defer h.Close()
	root := filepath.Join(t.TempDir(), "direct")
	token := credentialFile(t, secret)
	input := strings.Join([]string{"desktop", "km", "Home Komari", "komari", h.URL, "token", "#1", ""}, "\n")
	args := []string{"setup", "--task", "direct", "--direct-root", root}
	out, diag, err := invoke(input, append(args, "--credential-file", token)...)
	if err != nil || !strings.Contains(out, "#1  Test server") ||
		!strings.Contains(out, "Test server reported at "+sampledAt.Format(time.RFC3339)) ||
		!strings.Contains(out, "CPU 25.0%") || strings.Contains(out+diag, secret) {
		t.Fatalf("setup output %q, diagnostics %q, error %v", out, diag, err)
	}
	if discoveries.Load() != 1 || reads.Load() != 1 {
		t.Fatalf("expected one discovery and one read, got %d and %d", discoveries.Load(), reads.Load())
	}
	store, err := direct.NewStore(root)
	if err != nil {
		t.Fatal(err)
	}
	before, err := store.Load("desktop")
	if err != nil {
		t.Fatal(err)
	}
	if _, _, err = invoke(input, args...); err == nil || !strings.Contains(err.Error(), "--reauth") {
		t.Fatal("setup did not direct an existing source to reauthentication", err)
	}
	reauth := "desktop\nkm\ntoken\n"
	rotated.Store(true)
	if _, _, err = invoke(reauth, append(args, "--reauth", "--credential-file", token)...); err == nil ||
		direct.AsError(err).Code != "auth_required" || !strings.Contains(err.Error(), "has not expired") {
		t.Fatal("expired credential was not diagnosed", err)
	}
	afterFailure, err := store.Load("desktop")
	if err != nil || afterFailure.Revision != before.Revision {
		t.Fatal("failed reauthentication changed the profile revision", err)
	}
	out, diag, err = invoke(reauth, append(args, "--reauth", "--credential-file", credentialFile(t, replacement))...)
	if err != nil || !strings.Contains(out, "CPU 25.0%") || strings.Contains(out+diag, replacement) ||
		discoveries.Load() != 2 || reads.Load() != 2 {
		t.Fatalf("reauthentication output %q, diagnostics %q, error %v", out, diag, err)
	}
	after, err := store.Load("desktop")
	if err != nil || after.Revision == before.Revision || len(after.Sources) != 1 ||
		after.Sources[0].Source != before.Sources[0].Source || !slices.Equal(after.Sources[0].Nodes, before.Sources[0].Nodes) {
		t.Fatal("reauthentication did not preserve the source and selected nodes", err)
	}

	exported := filepath.Join(t.TempDir(), "collector.json")
	exportOut, _, exportErr := invoke("", "sources", "export", "--profile", "desktop", "--direct-root", root, "--output", exported)
	if exportErr != nil || strings.Contains(exportOut, replacement) {
		t.Fatal(exportOut, exportErr)
	}
	migrated, exportErr := config.Load(exported)
	if exportErr != nil || migrated.Nodes[0].ID != "km."+id || !migrated.Checks[0].Disabled || migrated.Sources[0].CredentialEnv == "TOPO_DIRECT_RESOLVED" {
		t.Fatal(migrated, exportErr)
	}
}
