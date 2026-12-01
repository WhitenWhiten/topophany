package bootstrap

import (
	"crypto/tls"
	"crypto/x509"
	"os"
	"path/filepath"
	"testing"
	"time"
)

func TestBundleRenewPreservesCAAndCertificateNames(t *testing.T) {
	o := options(t, "server")
	o.TLSHosts = []string{"collector.example.invalid", "2001:db8::7"}
	root := t.TempDir()
	bundle := filepath.Join(root, "bundle")
	if _, err := Generate(bundle, o); err != nil {
		t.Fatal(err)
	}
	read := func(name string) []byte {
		t.Helper()
		raw, err := os.ReadFile(filepath.Join(bundle, "payload", name))
		if err != nil {
			t.Fatal(err)
		}
		return raw
	}
	original := read("server.pem")
	now := expires(original).Add(time.Second)
	output := filepath.Join(root, "replacement")
	got, err := Renew(t.Context(), bundle, output, 120, now)
	if err != nil {
		t.Fatal(err)
	}
	pair, err := tls.LoadX509KeyPair(got.Certificate, got.Key)
	if err != nil {
		t.Fatal(err)
	}
	roots := x509.NewCertPool()
	if !roots.AppendCertsFromPEM(read("ca.pem")) {
		t.Fatal("could not load the original CA")
	}
	for _, name := range []string{"127.0.0.1", "collector.example.invalid", "2001:db8::7"} {
		if _, err := pair.Leaf.Verify(x509.VerifyOptions{Roots: roots, DNSName: name, CurrentTime: now}); err != nil {
			t.Fatal(name, err)
		}
	}
	if !got.NotAfter.After(now) || string(read("server.pem")) != string(original) {
		t.Fatal("renewal is invalid or the original bundle was rewritten")
	}
	if _, err := Renew(t.Context(), bundle, output, 120, now); err == nil {
		t.Fatal("renewal overwrote an existing output directory")
	}
}
