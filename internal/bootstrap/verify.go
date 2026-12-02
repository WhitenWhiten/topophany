package bootstrap

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"github.com/WhitenWhiten/topophany/internal/client"
	"github.com/WhitenWhiten/topophany/internal/secure"
	"io"
	"net/http"
	"path/filepath"
	"strings"
)

// Verify proves TLS trust and role/project binding without writing observations.
func Verify(ctx context.Context, dir string) error {
	m, bundle, e := loadBundle(dir)
	if e != nil {
		return e
	}
	return verifyEnrollment(ctx, m, bundle)
}

func verifyEnrollment(ctx context.Context, m Manifest, bundle verified) error {
	if m.Role == "server" {
		return errors.New("start server first; verify worker/client enrollment against it")
	}
	name := "credentials.json"
	endpoint := "/v1/snapshot"
	if m.Role == "worker" {
		name = "worker-credentials.json"
		endpoint = "/v1/worker"
	}
	var c client.Credentials
	if err := secure.Decode(bytes.NewReader(bundle.files[name]), &c, secure.MaxPrivateFileBytes); err != nil {
		return err
	}
	if err := c.Validate(); err != nil {
		return err
	}
	profile := c.Profiles[c.Active]
	if profile.Project != m.Project {
		return errors.New("enrollment credential project differs from manifest")
	}
	readCA := func(path string) ([]byte, error) {
		name := filepath.Base(path)
		pem, found := bundle.files[name]
		if !found || name != "ca.pem" && !clientCAFile(name) {
			return nil, errors.New("collector CA is missing from the verified bundle")
		}
		return pem, nil
	}
	for _, ep := range profile.Servers {
		h, e := client.HTTPWithCAReader(ep, readCA)
		if e != nil {
			return e
		}
		token := ep.Token
		if ep.TokenEnv != "" {
			token, e = secure.SecretEnv(ep.TokenEnv)
			if e != nil {
				return e
			}
		}
		req, e := http.NewRequestWithContext(ctx, "GET", strings.TrimRight(ep.URL, "/")+endpoint, nil)
		if e != nil {
			return e
		}
		req.Header.Set("Authorization", "Bearer "+token)
		response, e := h.Do(req)
		h.CloseIdleConnections()
		if e != nil {
			return errors.New("collector TLS or connection verification failed")
		}
		if response.StatusCode != http.StatusOK {
			response.Body.Close()
			return fmt.Errorf("collector enrollment verification failed (HTTP %d)", response.StatusCode)
		}
		b, e := io.ReadAll(io.LimitReader(response.Body, 8<<20+1))
		response.Body.Close()
		if e != nil || len(b) > 8<<20 {
			return errors.New("collector enrollment verification failed")
		}
		var result struct {
			Project  string `json:"project"`
			Observer string `json:"observer"`
		}
		if e = json.Unmarshal(b, &result); e != nil || result.Project != m.Project || m.Role == "worker" && result.Observer != m.Observer {
			return errors.New("collector project or worker observer mismatch")
		}
	}
	return nil
}
