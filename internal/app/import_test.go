package app

import (
	"github.com/WhitenWhiten/topophany/internal/config"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestImportDoesNotOverwrite(t *testing.T) {
	dir := t.TempDir()
	input := filepath.Join(dir, "ssh_config")
	output := filepath.Join(dir, "candidate.json")
	if err := os.WriteFile(input, []byte("Host server\n HostName 192.0.2.1\n"), 0600); err != nil {
		t.Fatal(err)
	}
	if _, _, err := invoke("", "import", "--format", "ssh", "--input", input, "--output", output); err != nil {
		t.Fatal(err)
	}
	c, err := config.Load(output)
	if err != nil || len(c.Checks) != 1 || !c.Checks[0].Disabled {
		t.Fatal(c, err)
	}
	before, _ := os.ReadFile(output)
	if _, _, err := invoke("", "import", "--format", "ssh", "--input", input, "--output", output); err == nil {
		t.Fatal("overwrite allowed")
	}
	after, _ := os.ReadFile(output)
	if string(before) != string(after) {
		t.Fatal("existing candidate changed")
	}
}

func TestImportSSHIncludeAndMergeCLI(t *testing.T) {
	dir := t.TempDir()
	input := filepath.Join(dir, "config")
	included := filepath.Join(dir, "hosts.conf")
	output := filepath.Join(dir, "topology.json")
	if err := os.WriteFile(input, []byte("Include *.conf\nHost bare\nHost *\n Port 2222\n"), 0600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(included, []byte("Host included\n HostName 192.0.2.1\n"), 0600); err != nil {
		t.Fatal(err)
	}
	if _, _, err := invoke("", "import", "--format", "ssh", "--input", input, "--output", output); err != nil {
		t.Fatal(err)
	}
	for i := 0; i < 2; i++ {
		if _, _, err := invoke("", "import", "--format", "ssh", "--input", input, "--into", output); err != nil {
			t.Fatal(err)
		}
	}
	c, err := config.Load(output)
	if err != nil {
		t.Fatal(err)
	}
	if len(c.Nodes) != 2 || len(c.Checks) != 2 {
		t.Fatal(c)
	}
	for _, check := range c.Checks {
		if !check.Disabled {
			t.Fatal("import unpaused a check")
		}
	}
}
func TestImportComposeRenderedStdinAndStaticEnvironmentCLI(t *testing.T) {
	out := filepath.Join(t.TempDir(), "rendered.json")
	if _, _, err := invoke(`{"services":{"web":{"ports":[{"published":"8080","target":80,"protocol":"tcp"}]}}}`, "import", "--format", "compose", "--input", "-", "--host", "192.0.2.1", "--output", out); err != nil {
		t.Fatal(err)
	}
	c, err := config.Load(out)
	if err != nil || len(c.Checks) != 1 || c.Checks[0].Target != "192.0.2.1:8080" {
		t.Fatal(c, err)
	}
	t.Setenv("TOPO_IMPORT_PORT", "9000")
	file := filepath.Join(t.TempDir(), "compose.yml")
	if err := os.WriteFile(file, []byte("x-base: &base\n  ports: ['${TOPO_IMPORT_PORT}:80']\nservices:\n  web:\n    <<: *base\n"), 0600); err != nil {
		t.Fatal(err)
	}
	result, _, err := invoke("", "import", "--format", "compose", "--input", file, "--host", "192.0.2.1")
	if err != nil || !strings.Contains(result, "192.0.2.1:9000") {
		t.Fatal(result, err)
	}
	if _, _, err := invoke(strings.Repeat("x", (4<<20)+1), "import", "--format", "compose", "--input", "-", "--host", "host"); err == nil {
		t.Fatal("unbounded stdin accepted")
	}
}
