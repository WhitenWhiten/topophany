package importer

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestSSHFileIncludesAndConditions(t *testing.T) {
	dir := t.TempDir()
	for name, raw := range map[string]string{
		"config":       "Include conf/*.conf\nHost bare\nHost * !blocked\n Port 2200\n",
		"conf/10.conf": "Host included\n HostName = 192.0.2.1\nMatch originalhost included\n Port 2222\nHost blocked\n ProxyCommand touch NEVER_RUN\nMatch all\n",
	} {
		file := filepath.Join(dir, name)
		if err := os.MkdirAll(filepath.Dir(file), 0700); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(file, []byte(raw), 0600); err != nil {
			t.Fatal(err)
		}
	}
	r, err := BuildFile("ssh", filepath.Join(dir, "config"), "", nil)
	if err != nil {
		t.Fatal(err)
	}
	targets := map[string]string{}
	for _, c := range r.Config.Checks {
		targets[c.Name] = c.Target
		if !c.Disabled {
			t.Fatal("enabled import")
		}
	}
	if len(r.Config.Nodes) != 3 || len(targets) != 2 || targets["SSH banner included"] != "192.0.2.1:2222" || targets["SSH banner bare"] != "bare:2200" {
		t.Fatal(r)
	}
}
func TestSSHUnknownMatchDoesNotExecuteOrPoisonUnrelatedAlias(t *testing.T) {
	raw := "Host safe\n HostName 192.0.2.10\n Port 22\n ProxyCommand none\nMatch exec \"touch NEVER_RUN\"\n HostName private.invalid\nHost uncertain\n"
	r, err := Build("ssh", []byte(raw), "")
	if err != nil {
		t.Fatal(err)
	}
	if len(r.Config.Nodes) != 2 || len(r.Config.Checks) != 1 || r.Config.Checks[0].Target != "192.0.2.10:22" {
		t.Fatal(r)
	}
	if !strings.Contains(strings.Join(r.Warnings, " "), "match_condition") {
		t.Fatal("missing conditional warning")
	}
}
func TestSSHIncludeCycleAndAggregateBudget(t *testing.T) {
	dir := t.TempDir()
	file := filepath.Join(dir, "config")
	if err := os.WriteFile(file, []byte("Include config\nHost safe\n"), 0600); err != nil {
		t.Fatal(err)
	}
	if _, err := BuildFile("ssh", file, "", nil); err == nil || !strings.Contains(err.Error(), "cycle") {
		t.Fatal(err)
	}
	if err := os.WriteFile(file, []byte("Include large\nHost safe\n"), 0600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "large"), []byte(strings.Repeat("#", sourceBudget)), 0600); err != nil {
		t.Fatal(err)
	}
	if _, err := BuildFile("ssh", file, "", nil); err == nil || !strings.Contains(err.Error(), "budget") {
		t.Fatal(err)
	}
}
func TestComposeAnchorsMergesAndPortVariables(t *testing.T) {
	raw := `x-ports: &ports
  - '${WEB_PORT:-8080}:80'
x-default: &defaults
  ports: *ports
  image: ignored
services:
  inherited:
    <<: *defaults
  override:
    <<: *defaults
    ports:
      - target: 80
        published: '${OTHER_PORT:-9000}'
  sequence:
    <<: [*defaults]
  plain:
    ports: ['10000:80', '${UNSET}:80']
`
	r, err := BuildWithEnvironment("compose", []byte(raw), "192.0.2.1", map[string]string{"WEB_PORT": "8888"})
	if err != nil {
		t.Fatal(err)
	}
	if len(r.Config.Nodes) != 4 || len(r.Config.Checks) != 4 {
		t.Fatal(r)
	}
	targets := map[string]int{}
	for _, c := range r.Config.Checks {
		targets[c.Target]++
	}
	if targets["192.0.2.1:8888"] != 2 || targets["192.0.2.1:9000"] != 1 || targets["192.0.2.1:10000"] != 1 {
		t.Fatal(targets)
	}
	if !strings.Contains(strings.Join(r.Warnings, " "), "variable_requires") {
		t.Fatal("missing unresolved variable warning")
	}
}
func TestComposeUnsupportedSyntaxHasUsableRenderedRoute(t *testing.T) {
	for _, raw := range []string{
		"services:\n  web:\n    extends: base\n",
		"include: remote.yml\nservices:\n  web:\n    ports: ['80:80']\n",
		"services:\n  web:\n    ports: !override ['80:80']\n",
		"services:\n  web:\n    ports: [*missing]\n",
	} {
		if _, err := Build("compose", []byte(raw), "host"); err == nil || !strings.Contains(err.Error(), "--input -") {
			t.Fatalf("missing rendered fallback: %v", err)
		}
	}
}
func TestComposeAliasExpansionBudget(t *testing.T) {
	var raw strings.Builder
	raw.WriteString("x-0: &a0 [x,x]\n")
	for i := 1; i < 24; i++ {
		raw.WriteString("x-" + strings.Repeat("a", i) + ": &a" + strings.Repeat("a", i) + " [")
		previous := "a0"
		if i > 1 {
			previous = "a" + strings.Repeat("a", i-1)
		}
		raw.WriteString("*" + previous + ",*" + previous + "]\n")
	}
	raw.WriteString("services:\n  web:\n    ports: *a" + strings.Repeat("a", 23) + "\n")
	if _, err := Build("compose", []byte(raw.String()), "host"); err == nil {
		t.Fatal("unbounded alias expansion accepted")
	}
}
func TestComposeVariableOperators(t *testing.T) {
	for _, tt := range []struct{ in, want string }{
		{"${EMPTY:-80}", "80"}, {"${EMPTY-80}", ""}, {"${SET:+90}", "90"}, {"${MISSING:-${SET}}", "80"}, {"$$PORT", "$PORT"},
	} {
		got, err := composeExpand(tt.in, map[string]string{"EMPTY": "", "SET": "80"}, 0)
		if err != nil || got != tt.want {
			t.Fatal(tt, got, err)
		}
	}
	if _, err := composeExpand("${MISSING:?private message}", nil, 0); err == nil || strings.Contains(err.Error(), "private") {
		t.Fatal(err)
	}
}
