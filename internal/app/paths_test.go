package app

import (
	"path/filepath"
	"strings"
	"testing"

	"github.com/WhitenWhiten/topophany/internal/client"
	"github.com/WhitenWhiten/topophany/internal/testkit"
)

func TestConfigAndCredentialsEnvironmentDefaults(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "env-topology.json")
	c := testkit.Config()
	saveConfig(t, path, c)
	t.Setenv("TOPO_CONFIG", path)
	t.Setenv("TOPO_CREDENTIALS", filepath.Join(dir, "client.json"))
	t.Setenv("TOPO_LANG", "ja")
	t.Setenv("TOPO_PROFILE", "work")
	if out, _, err := invoke("", "validate"); err != nil || !strings.Contains(out, c.Project) {
		t.Fatal("topology environment default was ignored", err)
	}
	if got, err := client.DefaultPath(); err != nil || got != filepath.Join(dir, "client.json") || defaultProfile("default") != "work" || localeLanguage() != "ja" {
		t.Fatal("credential, profile or locale environment default was ignored", err)
	}
	other := filepath.Join(dir, "explicit-topology.json")
	c.Project = "different-project"
	saveConfig(t, other, c)
	if out, _, err := invoke("", "validate", "--config", other); err != nil || !strings.Contains(out, c.Project) {
		t.Fatal("explicit topology flag should override the environment", err)
	}
}
