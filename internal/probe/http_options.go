package probe

import (
	"crypto/rand"
	"crypto/sha1"
	"crypto/tls"
	"encoding/base64"
	"net/http"
	"strings"

	"github.com/WhitenWhiten/topophany/internal/config"
	"github.com/WhitenWhiten/topophany/internal/model"
	"github.com/WhitenWhiten/topophany/internal/secure"
)

func addHTTPClientCertificate(tc *tls.Config, h model.HTTPOptions) error {
	if h.ClientCertFile == "" {
		return nil
	}
	cert, err := secure.ReadBounded(h.ClientCertFile, 1<<20)
	if err != nil {
		return local("setup", "client_cert_file_unreadable")
	}
	key, err := secure.PrivateRead(h.ClientKeyFile)
	if err != nil {
		return local("setup", "client_key_file_unavailable")
	}
	pair, err := tls.X509KeyPair(cert, key)
	if err != nil {
		return local("setup", "client_tls_pair_invalid")
	}
	tc.Certificates = []tls.Certificate{pair}
	return nil
}

func setBasicAuth(r *http.Request, h model.HTTPOptions) error {
	if h.BasicAuthUserEnv == "" {
		return nil
	}
	user, userErr := secure.SecretEnv(h.BasicAuthUserEnv)
	password, passwordErr := secure.SecretEnv(h.BasicAuthPasswordEnv)
	if userErr != nil || passwordErr != nil {
		return local("setup", "http_secret_missing")
	}
	if strings.Contains(user, ":") || !config.HTTPHeaderValue(user) || !config.HTTPHeaderValue(password) {
		return local("setup", "invalid_http_credentials")
	}
	r.SetBasicAuth(user, password)
	return nil
}

func prepareWebSocket(r *http.Request) (string, error) {
	var random [16]byte
	if _, err := rand.Read(random[:]); err != nil {
		return "", local("setup", "entropy_failure")
	}
	key := base64.StdEncoding.EncodeToString(random[:])
	r.Header.Set("Connection", "Upgrade")
	r.Header.Set("Upgrade", "websocket")
	r.Header.Set("Sec-WebSocket-Version", "13")
	r.Header.Set("Sec-WebSocket-Key", key)
	return webSocketAccept(key), nil
}

func webSocketAccept(key string) string {
	// The WebSocket wire handshake uses SHA-1 over the challenge and GUID.
	sum := sha1.Sum([]byte(key + "258EAFA5-E914-47DA-95CA-C5AB0DC85B11"))
	return base64.StdEncoding.EncodeToString(sum[:])
}

func verifyWebSocket(resp *http.Response, accept string, o *model.Observation) error {
	if resp.StatusCode != 101 {
		return &failure{Stage: "websocket", Code: "upgrade_refused"}
	}
	upgrade := false
	for _, header := range resp.Header.Values("Connection") {
		for token := range strings.SplitSeq(header, ",") {
			upgrade = upgrade || strings.EqualFold(strings.TrimSpace(token), "upgrade")
		}
	}
	if !upgrade || !strings.EqualFold(resp.Header.Get("Upgrade"), "websocket") || resp.Header.Get("Sec-WebSocket-Accept") != accept {
		return &failure{Stage: "websocket", Code: "invalid_upgrade_reply"}
	}
	o.Outcome, o.Stage = "ok", "websocket"
	o.Detail = "WebSocket upgrade response matched the request challenge"
	o.Facts["websocket_upgrade"] = "verified"
	return nil
}
