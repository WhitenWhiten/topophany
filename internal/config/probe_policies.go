package config

import (
	"errors"
	"github.com/WhitenWhiten/topophany/internal/model"
	"net/url"
	"strings"

	"github.com/WhitenWhiten/topophany/internal/secure"
)

func ValidateProbePolicies(c model.Config, x model.Check) error {
	if x.GRPCService != "" && x.Kind != "grpc-health" {
		return errors.New("grpc_service requires a grpc-health check")
	}
	if x.Adapter.Prometheus != nil && x.Kind != "prometheus" {
		return errors.New("adapter.prometheus requires a prometheus check")
	}
	if x.Adapter.ProxyStats != nil && x.Kind != "xray" && x.Kind != "v2ray" {
		return errors.New("adapter.proxy_stats requires an xray or v2ray check")
	}
	if x.HTTP.FollowRedirects < 0 || x.HTTP.FollowRedirects > 5 {
		return errors.New("follow_redirects must be 0..5")
	}
	if x.Kind != "http" && (x.HTTP.HTTP2 || x.HTTP.FollowRedirects > 0) {
		return errors.New("http2 and follow_redirects require an HTTP check")
	}
	if err := validateHTTPExtras(c, x); err != nil {
		return err
	}
	if x.TLSMinDays < 0 || x.TLSMinDays > 3650 {
		return errors.New("tls_min_days must be 0..3650")
	}
	if x.TLSMinDays > 0 && x.Kind != "tls" {
		u, err := url.Parse(Target(c, x))
		if x.Kind != "http" || err != nil || u.Scheme != "https" {
			return errors.New("tls_min_days requires a TLS or HTTPS application check")
		}
	}
	if x.MaxDurationMS < 0 || x.MaxDurationMS > 300000 {
		return errors.New("max_duration_ms must be 0..300000")
	}
	if x.MaxDurationMS > 0 {
		switch x.Kind {
		case "http", "tcp", "tls", "ssh-banner", "dns", "udp-echo", "icmp":
		default:
			return errors.New("max_duration_ms requires a measured network check")
		}
	}
	return ValidateJSONAssertions(x)
}

func validateHTTPExtras(c model.Config, x model.Check) error {
	h := x.HTTP
	basic := h.BasicAuthUserEnv != "" || h.BasicAuthPasswordEnv != ""
	clientCert := h.ClientCertFile != "" || h.ClientKeyFile != ""
	if x.Kind != "http" && (basic || clientCert || h.WebSocket) {
		return errors.New("Basic Auth, client certificates and websocket require an HTTP check")
	}
	if basic {
		if !SecretEnvName(h.BasicAuthUserEnv) || !SecretEnvName(h.BasicAuthPasswordEnv) || h.BearerEnv != "" {
			return errors.New("Basic Auth requires both environment variables and cannot be combined with bearer_env")
		}
		for k := range h.RequestHeaders {
			if strings.EqualFold(k, "Authorization") {
				return errors.New("Basic Auth supplies the Authorization header")
			}
		}
		for k := range h.RequestHeaderEnvs {
			if strings.EqualFold(k, "Authorization") {
				return errors.New("Basic Auth supplies the Authorization header")
			}
		}
	}
	if clientCert {
		u, err := url.Parse(Target(c, x))
		if err != nil || u.Scheme != "https" || h.ClientCertFile == "" || h.ClientKeyFile == "" {
			return errors.New("client certificates need both a certificate and a private key on an HTTPS check")
		}
		for _, path := range []string{h.ClientCertFile, h.ClientKeyFile} {
			if len(path) > 1024 || secure.Text(path) != path {
				return errors.New("invalid client TLS file path")
			}
		}
	}
	if h.WebSocket {
		if h.Method != "GET" || h.HTTP2 || h.FollowRedirects != 0 || h.Contains != "" || h.BodyRegex != "" || len(h.JSONEquals) != 0 || len(h.Headers) != 0 || len(h.ExpectedExit) != 0 || len(h.ExpectedPops) != 0 || h.ExitFormat != "" || h.ExpectedTrace != nil {
			return errors.New("websocket requires GET over HTTP/1.1 without redirects or HTTP response assertions")
		}
		for _, status := range h.Status {
			if status != 101 {
				return errors.New("websocket status may only be 101")
			}
		}
	}
	return nil
}
