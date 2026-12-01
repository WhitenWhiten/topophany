package config_test

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/WhitenWhiten/topophany/internal/config"
)

func TestLocalTopologyIncludesMergeReviewedFragments(t *testing.T) {
	folder := t.TempDir()
	root := filepath.Join(folder, "topology.json")
	conf := filepath.Join(folder, "conf.d")
	if err := os.Mkdir(conf, 0700); err != nil {
		t.Fatal(err)
	}
	write := func(file, raw string) {
		t.Helper()
		if err := os.WriteFile(file, []byte(raw), 0600); err != nil {
			t.Fatal(err)
		}
	}
	document := `{"schema":1,"project":"lab","includes":["conf.d"],"observers":[{"id":"local","context":"fixture"}]}`
	write(root, document)
	write(filepath.Join(conf, "02-probe.json"), `{"checks":[{"id":"probe","observer":"local","kind":"http","target":"${fixture}","disabled":true}]}`)
	write(filepath.Join(conf, "01-address.jsonc"), `{
		// Reserved synthetic origin.
		"addresses":{"fixture":"https://example.invalid/"},
		"nodes":[{"id":"node","name":"Fixture"}]
	}`)
	c, err := config.Load(root)
	if err != nil || len(c.Checks) != 1 || len(c.Nodes) != 1 || config.Target(c, c.Checks[0]) != "https://example.invalid/" {
		t.Fatalf("could not load composed topology: %+v %v", c, err)
	}
	if _, err := config.Decode(strings.NewReader(document)); err == nil {
		t.Fatal("transferred topology attempted to follow includes")
	}
	if err := config.RequireStandaloneTopology([]byte(document)); err == nil {
		t.Fatal("single-file edit would flatten includes")
	}
	write(filepath.Join(conf, "03-duplicate.json"), `{"addresses":{"fixture":"127.0.0.1"}}`)
	if _, err := config.Load(root); err == nil {
		t.Fatal("duplicate declaration was silently overwritten")
	}
	write(root, strings.Replace(document, `"conf.d"`, `"../outside.json"`, 1))
	if _, err := config.Load(root); err == nil {
		t.Fatal("include outside the topology directory was accepted")
	}
}
