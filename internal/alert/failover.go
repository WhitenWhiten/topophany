package alert

import (
	"context"
	"crypto/tls"
	"crypto/x509"
	"errors"
	"io"
	"maps"
	"net/http"
	"net/url"
	"time"

	"github.com/WhitenWhiten/topophany/internal/config"
	"github.com/WhitenWhiten/topophany/internal/secure"
)

type FailoverPolicy struct {
	StandbyInstance  string `json:"standby_instance"`
	PrimaryHealthURL string `json:"primary_health_url"`
	CAFile           string `json:"ca_file,omitempty"`
	AfterSeconds     int    `json:"after_seconds,omitempty"`
}

func validateFailover(w Webhook) error {
	f := w.Failover
	if f == nil {
		return nil
	}
	if w.PrimaryInstance == "" || !config.ID(f.StandbyInstance) || f.StandbyInstance == w.PrimaryInstance {
		return errors.New("notification failover requires distinct primary and standby instances")
	}
	if f.AfterSeconds != 0 && (f.AfterSeconds < 10 || f.AfterSeconds > 600) {
		return errors.New("notification failover after_seconds must be 10..600")
	}
	if err := checkURL(f.PrimaryHealthURL, false); err != nil {
		return errors.New("invalid primary health URL")
	}
	u, _ := url.Parse(f.PrimaryHealthURL)
	if u.Path != "/healthz" || u.RawQuery != "" || u.ForceQuery {
		return errors.New("primary health URL must point to /healthz without a query")
	}
	if f.CAFile != "" {
		if _, err := alertTLS(f.CAFile); err != nil {
			return err
		}
	}
	return nil
}

func alertTLS(caFile string) (*tls.Config, error) {
	tc := &tls.Config{MinVersion: tls.VersionTLS12}
	if caFile == "" {
		return tc, nil
	}
	pem, err := secure.ReadBounded(caFile, 1<<20)
	if err != nil {
		return nil, errors.New("unable to read the configured alert CA")
	}
	pool, err := x509.SystemCertPool()
	if err != nil || pool == nil {
		pool = x509.NewCertPool()
	}
	if !pool.AppendCertsFromPEM(pem) {
		return nil, errors.New("configured alert CA contains no certificates")
	}
	tc.RootCAs = pool
	return tc, nil
}

// sender is read with n.mu held.
func (n *Notifier) sender(h *hook) bool {
	return h.PrimaryInstance == "" || h.PrimaryInstance == n.Instance || h.takeover
}

func (n *Notifier) watchPrimary(ctx context.Context, h *hook) {
	tc, err := alertTLS(h.Failover.CAFile)
	if err != nil {
		n.logf("alerts webhook %s: cannot load the primary health CA", h.ID)
		return
	}
	transport := defaultClient.Transport.(*http.Transport).Clone()
	transport.TLSClientConfig = tc
	defer transport.CloseIdleConnections()
	client := http.Client{Transport: transport, Timeout: 4 * time.Second, CheckRedirect: defaultClient.CheckRedirect}
	tick := time.NewTicker(5 * time.Second)
	defer tick.Stop()
	for ctx.Err() == nil {
		req, err := http.NewRequestWithContext(ctx, http.MethodGet, h.Failover.PrimaryHealthURL, nil)
		healthy := false
		if err == nil {
			if resp, err := client.Do(req); err == nil {
				healthy = resp.StatusCode == http.StatusOK
				_, _ = io.Copy(io.Discard, io.LimitReader(resp.Body, 1024))
				resp.Body.Close()
			}
		}
		if ctx.Err() != nil {
			return
		}
		n.primaryHealth(h, time.Now().UTC(), healthy)
		select {
		case <-ctx.Done():
			return
		case <-tick.C:
		}
	}
}

func (n *Notifier) primaryHealth(h *hook, at time.Time, healthy bool) {
	n.mu.Lock()
	if n.hooks[h.ID] != h {
		n.mu.Unlock()
		return
	}
	was := h.takeover
	if healthy {
		h.primaryDownAt = time.Time{}
		if was {
			h.shadow.Inhibited = maps.Clone(n.queues[h.ID].Inhibited)
			h.shadow.Notices = maps.Clone(n.queues[h.ID].Notices)
		}
		h.shadow.Waiting = nil
		h.shadow.Dropped = 0
		h.takeover = false
	} else {
		if h.primaryDownAt.IsZero() {
			h.primaryDownAt = at
		}
		delay := h.Failover.AfterSeconds
		if delay == 0 {
			delay = 30
		}
		if !was && at.Sub(h.primaryDownAt) >= time.Duration(delay)*time.Second {
			h.takeover = true
			for _, item := range h.shadow.Waiting {
				n.addWaiting(h.ID, n.queues[h.ID], item, true)
			}
			n.queues[h.ID].Inhibited = h.shadow.Inhibited
			n.queues[h.ID].Notices = h.shadow.Notices
			h.shadow = queue{}
		}
	}
	changed := was != h.takeover
	n.mu.Unlock()
	if changed {
		n.logf("alerts webhook %s: primary failover active=%t", h.ID, !was)
		signalHook(h)
		n.save()
	}
}
