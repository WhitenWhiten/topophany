package alert

import (
	"context"
	"errors"
	"net"
	"net/http"
	"net/netip"
	"net/url"
	"strings"
	"time"

	"github.com/WhitenWhiten/topophany/internal/config"
	"github.com/WhitenWhiten/topophany/internal/secure"
)

func validBearer(s string) bool {
	return len(s) <= 4096 && !strings.ContainsFunc(s, func(r rune) bool { return r <= ' ' || r > '~' })
}

func validateDelivery(w Webhook) error {
	if (w.URL == "") == (w.URLEnv == "") || w.Bearer != "" && w.BearerEnv != "" {
		return errors.New("choose one of url or url_env, and at most one of bearer or bearer_env")
	}
	for _, env := range []string{w.URLEnv, w.BearerEnv, w.SigningSecretEnv} {
		if env != "" && !config.SecretEnvName(env) {
			return errors.New("invalid notification environment variable name")
		}
	}
	if w.URL != "" {
		if err := w.validateURL(); err != nil {
			return err
		}
	}
	if !validBearer(w.Bearer) {
		return errors.New("bearer must be printable ASCII without spaces")
	}
	if len(w.Headers) > 16 {
		return errors.New("at most 16 notification headers are allowed")
	}
	seen := map[string]bool{}
	for name, value := range w.Headers {
		lower := strings.ToLower(name)
		if seen[lower] || !config.HTTPHeaderValue(value) || config.HTTPHeaders(map[string]string{name: value}) != nil {
			return errors.New("invalid or repeated notification header")
		}
		seen[lower] = true
		switch lower {
		case "host", "content-type", "idempotency-key", "x-topophany-signature":
			return errors.New("notification header is reserved by the transport")
		}
	}
	if w.ProxyURL != "" {
		if _, err := webhookProxy(w.ProxyURL); err != nil {
			return err
		}
	}
	if w.CAFile != "" {
		if _, err := alertTLS(w.CAFile); err != nil {
			return err
		}
	}
	return nil
}

func webhookProxy(raw string) (*url.URL, error) {
	u, err := url.Parse(raw)
	if err != nil || len(raw) > 2048 || (u.Scheme != "http" && u.Scheme != "https") || u.Hostname() == "" || u.RawQuery != "" || u.Fragment != "" || u.User != nil || u.Opaque != "" || u.Path != "" && u.Path != "/" {
		return nil, errors.New("notification proxy must be an HTTP(S) origin")
	}
	return u, nil
}

func (w Webhook) resolvedDelivery() (Webhook, error) {
	var err error
	if w.URLEnv != "" {
		if w.URL, err = secure.SecretEnv(w.URLEnv); err != nil {
			return w, err
		}
	}
	if w.BearerEnv != "" {
		if w.Bearer, err = secure.SecretEnv(w.BearerEnv); err != nil {
			return w, err
		}
	}
	if !validBearer(w.Bearer) {
		return w, errors.New("invalid webhook bearer")
	}
	return w, w.validateURL()
}

func (w Webhook) validateURL() error {
	if w.Format == "smtp" {
		_, err := smtpURL(w.URL)
		return err
	}
	return checkURL(w.URL, w.AllowInsecure)
}

func (w Webhook) httpClient() (*http.Client, error) {
	tc, err := alertTLS(w.CAFile)
	if err != nil {
		return nil, err
	}
	t := defaultClient.Transport.(*http.Transport).Clone()
	t.TLSClientConfig = tc
	if w.ProxyURL != "" {
		proxy, err := webhookProxy(w.ProxyURL)
		if err != nil {
			return nil, err
		}
		// An explicitly configured relay supplies the addressing policy for
		// requests it forwards. With no relay, filter the actual dial IPs.
		t.Proxy = http.ProxyURL(proxy)
	} else if !w.AllowPrivate {
		u, _ := url.Parse(w.URL)
		origin, _ := netip.ParseAddr(u.Hostname())
		t.DialContext = publicWebhookDial(origin)
	}
	return &http.Client{Transport: t, Timeout: defaultClient.Timeout, CheckRedirect: defaultClient.CheckRedirect}, nil
}

var carrierNAT = netip.MustParsePrefix("100.64.0.0/10")

func allowedWebhookIP(ip, origin netip.Addr) bool {
	ip = ip.Unmap()
	return ip.IsGlobalUnicast() && !ip.IsPrivate() && !carrierNAT.Contains(ip) || origin.IsLoopback() && ip == origin.Unmap()
}

func publicWebhookDial(origin netip.Addr) func(context.Context, string, string) (net.Conn, error) {
	return func(ctx context.Context, network, address string) (net.Conn, error) {
		host, port, err := net.SplitHostPort(address)
		if err != nil {
			return nil, err
		}
		var ips []netip.Addr
		if ip, err := netip.ParseAddr(host); err == nil {
			ips = []netip.Addr{ip}
		} else {
			ips, err = net.DefaultResolver.LookupNetIP(ctx, "ip", host)
			if err != nil {
				return nil, err
			}
		}
		dialer := net.Dialer{Timeout: 10 * time.Second}
		last := errors.New("notification destination is restricted by the local network policy")
		for _, ip := range ips {
			if !allowedWebhookIP(ip, origin) {
				continue
			}
			conn, err := dialer.DialContext(ctx, network, net.JoinHostPort(ip.String(), port))
			if err == nil {
				return conn, nil
			}
			last = err
		}
		return nil, last
	}
}
