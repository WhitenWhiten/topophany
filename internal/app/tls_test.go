package app

import (
	"os"
	"path/filepath"
	"testing"
)

func TestServerTLSReloadKeepsLastValidPair(t *testing.T) {
	first, _ := deploymentBundle(t)
	second, _ := deploymentBundle(t)
	dir := t.TempDir()
	cert, key := filepath.Join(dir, "server.pem"), filepath.Join(dir, "server-key.pem")
	copyPair := func(src, name string) {
		t.Helper()
		data, err := os.ReadFile(filepath.Join(src, "payload", name))
		if err != nil {
			t.Fatal(err)
		}
		if err = os.WriteFile(filepath.Join(dir, name), data, 0600); err != nil {
			t.Fatal(err)
		}
	}
	copyPair(first, "server.pem")
	copyPair(first, "server-key.pem")
	tc, reload, err := serverTLS(cert, key, dir)
	if err != nil {
		t.Fatal(err)
	}
	initial, _ := tc.GetCertificate(nil)
	copyPair(second, "server.pem")
	if err = reload(); err == nil {
		t.Fatal("accepted mismatched certificate and key")
	}
	if current, _ := tc.GetCertificate(nil); current != initial {
		t.Fatal("failed reload replaced the live pair")
	}
	copyPair(second, "server-key.pem")
	if err = reload(); err != nil {
		t.Fatal(err)
	}
	if current, _ := tc.GetCertificate(nil); current == initial {
		t.Fatal("successful reload kept the original pair")
	}
	link := filepath.Join(dir, "linked-key.pem")
	if err = os.Symlink("server-key.pem", link); err == nil {
		if _, _, err = serverTLS(cert, link, dir); err != nil {
			t.Fatalf("confined symlink refused: %v", err)
		}
		if _, _, err = serverTLS(cert, link, ""); err == nil {
			t.Fatal("key symlink accepted without confinement")
		}
	}
}
