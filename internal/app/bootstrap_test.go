package app

import (
	"bytes"
	"crypto/x509"
	"encoding/json"
	"encoding/pem"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/WhitenWhiten/topophany/internal/bootstrap"
	"github.com/WhitenWhiten/topophany/internal/client"
	"github.com/WhitenWhiten/topophany/internal/testkit"
)

func deploymentBundle(t *testing.T) (string, string) {
	t.Helper()
	base := t.TempDir()
	cfg := filepath.Join(base, "topology.json")
	saveConfig(t, cfg, testkit.Config())
	dir := filepath.Join(base, "server")
	out, _, err := invoke("", "init", "--role", "server", "--config", cfg, "--dir", dir,
		"--server", "https://127.0.0.1:7447", "--observer", "home", "--user", "topophany",
		"--install-dir", filepath.Join(base, "runtime"), "--data-dir", filepath.Join(base, "data"), "--tls-hosts", "localhost,192.0.2.1")
	var m bootstrap.Manifest
	if err != nil || json.Unmarshal([]byte(out), &m) != nil || m.Role != "server" {
		t.Fatal("server setup failed", err, out)
	}
	if _, _, err := bootstrap.Review(dir); err != nil {
		t.Fatal(err)
	}
	cert, err := os.ReadFile(filepath.Join(dir, "payload", "server.pem"))
	if err != nil {
		t.Fatal(err)
	}
	block, _ := pem.Decode(cert)
	if block == nil {
		t.Fatal("missing server certificate")
	}
	leaf, err := x509.ParseCertificate(block.Bytes)
	if err != nil {
		t.Fatal(err)
	}
	for _, host := range []string{"localhost", "192.0.2.1"} {
		if err := leaf.VerifyHostname(host); err != nil {
			t.Fatal("additional TLS host missing", err)
		}
	}
	return dir, base
}

func TestDeploymentCLIClientInstallAndRollback(t *testing.T) {
	server, base := deploymentBundle(t)
	bundle, target := filepath.Join(base, "client"), filepath.Join(base, "client-runtime")
	args := []string{"init", "--role", "client", "--project", "lab", "--dir", bundle,
		"--credentials", filepath.Join(server, "payload", "credentials.json"), "--ca-file", filepath.Join(server, "payload", "ca.pem"), "--install-dir", target}
	if _, _, err := invoke("", args...); err != nil {
		t.Fatal(err)
	}
	before, err := os.ReadFile(filepath.Join(bundle, "payload", "credentials.json"))
	if err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(target, 0700); err != nil {
		t.Fatal(err)
	}
	installed := filepath.Join(target, "credentials.json")
	if err := os.WriteFile(installed, []byte("previous"), 0600); err != nil {
		t.Fatal(err)
	}
	out, _, err := invoke("", "install", "--bundle", bundle, "--dry-run")
	var review struct {
		Receipt string `json:"bundle_sha256"`
	}
	if err != nil || json.Unmarshal([]byte(out), &review) != nil || review.Receipt == "" {
		t.Fatal("review failed", err, out)
	}
	if got, err := os.ReadFile(installed); err != nil || string(got) != "previous" {
		t.Fatal("dry run mutated target", err)
	}
	out, _, err = invoke("", "install", "--bundle", bundle, "--bundle-sha256", review.Receipt)
	var result struct {
		Backup string `json:"backup"`
	}
	if err != nil || json.Unmarshal([]byte(out), &result) != nil || result.Backup == "" {
		t.Fatal("install failed", err, out)
	}
	if got, err := os.ReadFile(installed); err != nil || string(got) != string(before) {
		t.Fatal("installed credentials differ", err)
	}
	if _, _, err := invoke("", "install", "--rollback", result.Backup); err != nil {
		t.Fatal(err)
	}
	if got, err := os.ReadFile(installed); err != nil || string(got) != "previous" {
		t.Fatal("rollback failed", err)
	}
}

func TestInteractiveInitBoundsPromptReads(t *testing.T) {
	for _, line := range []string{strings.Repeat("x", 4097) + "\n", strings.Repeat("x", 16384)} {
		input := strings.NewReader(line + "private-input")
		var out, prompts bytes.Buffer
		a := App{In: input, Out: &out, Err: &prompts}
		err := a.Run(t.Context(), []string{"init", "--interactive", "--role", "client", "--dir", filepath.Join(t.TempDir(), "bundle"), "--token-stdin"})
		if err == nil || !strings.Contains(err.Error(), "4096") || strings.Contains(out.String()+prompts.String()+err.Error(), "private-input") {
			t.Fatal("oversized project ID did not produce a bounded input error")
		}
		if read := input.Size() - int64(input.Len()); read > 4098 || strings.Contains(prompts.String(), "Collector HTTPS URL") {
			t.Fatalf("read beyond the first prompt budget (%d bytes)", read)
		}
	}
}

func TestDeploymentCLIInputBoundariesAndInteractiveSetup(t *testing.T) {
	server, base := deploymentBundle(t)
	ca := filepath.Join(server, "payload", "ca.pem")
	for _, tc := range []struct {
		name, input string
		extra       []string
		want        string
	}{
		{"valid", strings.Repeat(" ", 4032) + strings.Repeat("a", 64), nil, ""},
		{"oversized", strings.Repeat("a", 4097), nil, "token input too large"},
		{"empty", "", nil, "token must"},
		{"invalid", "bad", nil, "token must"},
		{"conflicting", "", []string{"--credentials", filepath.Join(server, "payload", "credentials.json")}, "choose credentials"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			args := []string{"init", "--role", "client", "--dir", filepath.Join(base, tc.name), "--project", "lab", "--server", "https://127.0.0.1:7447", "--ca-file", ca, "--install-dir", filepath.Join(base, "target-"+tc.name), "--token-stdin"}
			_, _, err := invoke(tc.input, append(args, tc.extra...)...)
			if tc.want == "" && err != nil || tc.want != "" && (err == nil || !strings.Contains(err.Error(), tc.want)) {
				t.Fatalf("input boundary: %v", err)
			}
		})
	}
	project := strings.Repeat(" ", 4096-len("lab")) + "lab"
	interactive := strings.Join([]string{"client", filepath.Join(base, "interactive"), project, "https://127.0.0.1:7447", ca, strings.Repeat("b", 64)}, "\r\n")
	out, prompts, err := invoke(interactive, "init", "--interactive", "--token-stdin", "--install-dir", filepath.Join(base, "interactive-runtime"))
	if err != nil || !strings.Contains(prompts, "Role") || !strings.Contains(out, `"role": "client"`) {
		t.Fatal("interactive setup failed", err, prompts, out)
	}
	bundle := filepath.Join(base, "interactive-credentials")
	interactive = strings.Join([]string{"client", bundle, "lab", filepath.Join(server, "payload", "credentials.json"), ca}, "\n")
	out, prompts, err = invoke(interactive, "init", "--interactive", "--install-dir", filepath.Join(base, "credentials-runtime"))
	if err != nil || !strings.Contains(prompts, "Enrollment credentials JSON path") || !strings.Contains(out, `"role": "client"`) {
		t.Fatal("interactive enrollment failed", err, prompts, out)
	}
	readme, err := os.ReadFile(filepath.Join(bundle, "README.txt"))
	if err != nil || !strings.Contains(string(readme), "--dry-run") || !strings.Contains(string(readme), "--bundle-sha256 REVIEWED_SHA256") {
		t.Fatal("bundle instructions omit the review receipt", err)
	}
}

func TestInstallCLIRejectsRollbackCombinations(t *testing.T) {
	for _, args := range [][]string{
		{"--bundle", "bundle"}, {"--dry-run"}, {"--verify"}, {"--bundle-sha256", "receipt"},
	} {
		_, _, err := invoke("", append([]string{"install", "--rollback", "backup"}, args...)...)
		if err == nil || !strings.Contains(err.Error(), "rollback cannot be combined") {
			t.Fatal("conflicting rollback flags accepted", args, err)
		}
	}
}

func TestDeploymentCLIWorkerEnrollmentReview(t *testing.T) {
	server, base := deploymentBundle(t)
	dir := filepath.Join(base, "worker")
	_, _, err := invoke("", "init", "--role", "worker", "--dir", dir, "--observer", "cloud",
		"--config", filepath.Join(base, "topology.json"), "--credentials", filepath.Join(server, "enrollment", "cloud", "credentials.json"),
		"--ca-file", filepath.Join(server, "enrollment", "cloud", "ca.pem"), "--user", "topophany",
		"--install-dir", filepath.Join(base, "worker-runtime"), "--data-dir", filepath.Join(base, "worker-data"))
	if err != nil {
		t.Fatal(err)
	}
	out, _, err := invoke("", "install", "--bundle", dir, "--dry-run")
	var result struct {
		Manifest bootstrap.Manifest `json:"manifest"`
		Receipt  string             `json:"bundle_sha256"`
	}
	if err != nil || json.Unmarshal([]byte(out), &result) != nil || result.Manifest.Role != "worker" || result.Manifest.Observer != "cloud" || result.Receipt == "" {
		t.Fatal("worker enrollment review failed", err, out)
	}
}

func TestClientBundleUsesSystemTrustAndPreservesSavedProfiles(t *testing.T) {
	base := t.TempDir()
	bundle, target := filepath.Join(base, "new-bundle"), filepath.Join(base, "runtime")
	token := strings.Repeat("a", 64)
	if _, _, err := invoke(token, "init", "--role", "client", "--project", "new-project", "--dir", bundle, "--server", "https://example.invalid:443", "--token-stdin", "--install-dir", target); err != nil {
		t.Fatal(err)
	}
	_, receipt, err := bootstrap.Review(bundle)
	if err != nil {
		t.Fatal(err)
	}
	if err = os.Mkdir(target, 0700); err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(target, "credentials.json")
	old := client.Profile{Project: "old-project", Servers: []client.Endpoint{{URL: "https://existing.invalid", Token: token}}}
	if err = client.Save(path, client.Credentials{Schema: 1, Active: "primary", Profiles: map[string]client.Profile{"primary": old}}); err != nil {
		t.Fatal(err)
	}
	if _, _, err = invoke("", "install", "--bundle", bundle, "--bundle-sha256", receipt); err != nil {
		t.Fatal(err)
	}
	got, err := client.Load(path)
	if err != nil || got.Active != "new-project" || got.Profiles["primary"].Project != old.Project || got.Profiles["new-project"].Servers[0].CAFile != "" {
		t.Fatal("installation lost saved profiles or changed system trust", err)
	}
}
