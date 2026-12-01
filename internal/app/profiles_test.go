package app

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"github.com/WhitenWhiten/topophany/internal/client"
)

func TestProfileLifecycleDoesNotPrintCredentials(t *testing.T) {
	path := filepath.Join(t.TempDir(), "credentials.json")
	token := strings.Repeat("b", 64)
	p := client.Profile{Project: "lab", Servers: []client.Endpoint{{URL: "https://collector.example", Token: token}}}
	c := client.Credentials{Schema: 1, Active: "first", Profiles: map[string]client.Profile{"first": p, "second": p}}
	if err := client.Save(path, c); err != nil {
		t.Fatal(err)
	}
	for _, step := range [][]string{{"use", "second"}, {"show", "second"}, {"remove", "first"}, {"list"}} {
		args := append(append([]string{"profiles"}, step...), "--credentials", path)
		out, _, err := invoke("", args...)
		if err != nil || strings.Contains(out, token) {
			t.Fatal("profile action could not complete privately", step, err)
		}
	}
	got, err := client.Load(path)
	if err != nil || len(got.Profiles) != 1 || got.Active != "second" {
		t.Fatal("profile actions lost the active profile", err)
	}
	if _, _, err = invoke("", "profiles", "remove", "second", "--credentials", path); err != nil {
		t.Fatal(err)
	}
	if profiles, err := client.ListProfiles(path); err != nil || len(profiles) != 0 {
		t.Fatal("empty profile library did not survive removing its final entry", err)
	}
}

func TestShellCompletionUsesOfflineCommandSuggestions(t *testing.T) {
	for _, shell := range []string{"bash", "zsh", "fish", "powershell"} {
		out, _, err := invoke("", "completion", shell)
		if err != nil || !strings.Contains(out, "completion _list") {
			t.Fatal(shell, err)
		}
		if binary, err := exec.LookPath(shell); err == nil && shell != "powershell" {
			file := filepath.Join(t.TempDir(), "topo-completion")
			if err = os.WriteFile(file, []byte(out), 0600); err != nil {
				t.Fatal(err)
			}
			if out, err := exec.Command(binary, "-n", file).CombinedOutput(); err != nil {
				t.Fatalf("%s completion syntax: %v\n%s", shell, err, out)
			}
		}
	}
	out, _, err := invoke("", "completion", "_list", "management", "deployment")
	if err != nil || !strings.Contains(out, "quiesce\n") {
		t.Fatal("nested completion", err, out)
	}
}
