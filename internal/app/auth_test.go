package app

import (
	"encoding/json"
	"path/filepath"
	"strings"
	"testing"

	"github.com/WhitenWhiten/topophany/internal/api"
)

func TestAuthCLIAddsListsAndRevokesByName(t *testing.T) {
	dir, c, _, _ := initialized(t)
	path := filepath.Join(dir, "auth.json")
	flags := []string{"--auth", path, "--config", filepath.Join(dir, "topology.json")}
	out, _, err := invoke("", append([]string{"auth", "add", "--role", "viewer", "--name", "on-call"}, flags...)...)
	var added struct{ Token, Name string }
	if err != nil || json.Unmarshal([]byte(out), &added) != nil || len(added.Token) != 64 || added.Name != "on-call" {
		t.Fatal("token creation failed", err)
	}
	out, _, err = invoke("", append([]string{"auth", "list"}, flags...)...)
	if err != nil || !strings.Contains(out, "on-call") || strings.Contains(out, added.Token) {
		t.Fatal("token list lost metadata or exposed bearer", err)
	}
	if _, _, err = invoke("", append([]string{"auth", "revoke", "on-call"}, flags...)...); err != nil {
		t.Fatal(err)
	}
	auth, err := api.LoadAuth(path, c)
	if err != nil || len(auth.Tokens) != 2 {
		t.Fatal("revocation changed other tokens", err)
	}
}
