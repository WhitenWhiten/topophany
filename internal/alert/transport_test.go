package alert

import (
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"encoding/pem"
	"io"
	"net/http"
	"net/http/httptest"
	"net/netip"
	"os"
	"path/filepath"
	"testing"
)

func TestWebhookPrivateCAAndReferencedCredentials(t *testing.T) {
	const key = "synthetic-signing-key"
	s := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		body, err := io.ReadAll(r.Body)
		mac := hmac.New(sha256.New, []byte(key))
		mac.Write(body)
		if err != nil || r.Header.Get("Authorization") != "Bearer synthetic-token" || r.Header.Get("X-Test") != "fixture" || r.Header.Get("X-Topophany-Signature") != "sha256="+hex.EncodeToString(mac.Sum(nil)) {
			t.Error("notification lost its configured headers or signature")
		}
		w.WriteHeader(http.StatusNoContent)
	}))
	defer s.Close()
	ca := filepath.Join(t.TempDir(), "alert-ca.pem")
	if err := os.WriteFile(ca, pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE", Bytes: s.Certificate().Raw}), 0600); err != nil {
		t.Fatal(err)
	}
	t.Setenv("TEST_ALERT_URL", s.URL)
	t.Setenv("TEST_ALERT_BEARER", "synthetic-token")
	t.Setenv("TEST_ALERT_HMAC", key)
	w := Webhook{ID: "ops", Format: "json", URLEnv: "TEST_ALERT_URL", BearerEnv: "TEST_ALERT_BEARER", SigningSecretEnv: "TEST_ALERT_HMAC", CAFile: ca, Headers: map[string]string{"X-Test": "fixture"}}
	if err := validateDelivery(w); err != nil {
		t.Fatal(err)
	}
	if state, err := TestDelivery(t.Context(), w, "test"); err != nil || state.HTTPStatus != 204 {
		t.Fatal(state, err)
	}
}

func TestWebhookDialFiltersNonpublicAddresses(t *testing.T) {
	for _, value := range []string{"127.0.0.1", "::1", "::ffff:127.0.0.1", "10.0.0.1", "100.64.0.2", "169.254.1.1", "fd00::1", "fe80::1"} {
		if allowedWebhookIP(netip.MustParseAddr(value), netip.Addr{}) {
			t.Fatalf("unresolved hostname could dial %s", value)
		}
	}
	loop := netip.MustParseAddr("::1")
	if !allowedWebhookIP(loop, loop) || !allowedWebhookIP(netip.MustParseAddr("203.0.113.1"), netip.Addr{}) {
		t.Fatal("declared loopback or public destination refused")
	}
}
