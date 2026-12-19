package client

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"strings"
	"time"

	"github.com/WhitenWhiten/topophany/internal/config"
	"github.com/WhitenWhiten/topophany/internal/model"
	"github.com/WhitenWhiten/topophany/internal/secure"
)

type WorkerIdentity struct {
	AcceptsGzip                 bool `json:"-"`
	Project, Observer, Instance string
	CollectorID                 string `json:"collector_id"`
}

// IdentifyWorker reads only authenticated enrollment metadata, never topology
// or samples. HTTPS authenticates the peer; plaintext needs explicit consent.
func IdentifyWorker(ctx context.Context, h *http.Client, ep Endpoint, project string) (WorkerIdentity, error) {
	var info WorkerIdentity
	req, err := http.NewRequestWithContext(ctx, "GET", endpointURL(ep, "/v1/worker", nil), nil)
	if err != nil {
		return info, err
	}
	if err = authorize(req, ep); err != nil {
		return info, err
	}
	trace := &requestTrace{}
	resp, err := h.Do(trace.attach(req))
	if err != nil {
		return info, transportFailure(err, trace.current())
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return info, &HTTPError{Status: resp.StatusCode, identity: true, RetryAfter: retryAfter(resp.Header.Get("Retry-After"), time.Now())}
	}
	const maxIdentityBytes = 4096
	invalid := &Failure{Stage: "identity", Code: "collector_identity_mismatch"}
	if resp.ContentLength > maxIdentityBytes {
		return info, invalid
	}
	b, err := io.ReadAll(io.LimitReader(resp.Body, maxIdentityBytes+1))
	if err != nil {
		return info, transportFailure(err, "response_read")
	}
	// These fields authorize the next upload. Never let a later spelling
	// overwrite an earlier value or bind an identity from a partial decode.
	var reply struct {
		Project     deliveryField[string] `json:"project"`
		Observer    deliveryField[string] `json:"observer"`
		Instance    deliveryField[string] `json:"instance"`
		CollectorID deliveryField[string] `json:"collector_id"`
	}
	if len(b) > maxIdentityBytes || !secure.ValidJSONUnicode(b) || json.Unmarshal(b, &reply) != nil {
		return info, invalid
	}
	id := reply.CollectorID.value
	if !reply.Project.present || reply.Project.value != project || !config.ID(reply.Observer.value) ||
		len(id) != 64 || strings.Trim(id, "0123456789abcdef") != "" || ep.CollectorID != "" && ep.CollectorID != id {
		return info, invalid
	}
	info = WorkerIdentity{Project: project, Observer: reply.Observer.value, Instance: reply.Instance.value, CollectorID: id}
	encodings := resp.Header.Values(model.BatchEncodingHeader)
	info.AcceptsGzip = len(encodings) == 1 && strings.EqualFold(encodings[0], "gzip")
	return info, nil
}

// ResolveDeliveryTargets groups authenticated identities before the worker
// creates queues. Servers are independent replicas; alternate_urls are ordered
// addresses of one instance and inherit the endpoint's credentials and CA.
func ResolveDeliveryTargets(ctx context.Context, p Profile) (Profile, []string, error) {
	return resolveDeliveryTargets(ctx, p, false)
}

// ResolveAvailableDeliveryTargets retains an unreachable endpoint under its
// configured URL. A worker verifies it when its independent delivery loop can
// reach it, so one replica's downtime need not stop sampling or fanout.
func ResolveAvailableDeliveryTargets(ctx context.Context, p Profile) (Profile, []string, error) {
	return resolveDeliveryTargets(ctx, p, true)
}

func resolveDeliveryTargets(ctx context.Context, p Profile, allowUnavailable bool) (Profile, []string, error) {
	if err := p.Validate(); err != nil {
		return p, nil, err
	}
	out := Profile{Project: p.Project}
	var notes []string
	groups := map[string]int{}
	for _, ep := range p.Servers {
		var identity WorkerIdentity
		addresses := append([]string{ep.URL}, ep.AlternateURLs...)
		var last error
		for _, address := range addresses {
			candidate := ep
			candidate.URL = address
			h, err := HTTP(candidate)
			if err != nil {
				return out, notes, err
			}
			info, err := IdentifyWorker(ctx, h, candidate, p.Project)
			h.CloseIdleConnections()
			if err != nil {
				last = err
				if !identityUnavailable(err) {
					return out, notes, errors.New("cannot authenticate delivery target identity: " + safeIdentityError(err))
				}
				var response *HTTPError
				if errors.As(err, &response) && response.Status == http.StatusTooManyRequests {
					break
				}
				continue
			}
			if identity.CollectorID != "" && identity.CollectorID != info.CollectorID {
				return out, notes, errors.New("alternate_urls identify independent collectors; move them to separate servers entries")
			}
			if identity.Observer != "" && identity.Observer != info.Observer {
				return out, notes, errors.New("collector aliases use different worker scopes; align their credentials")
			}
			identity = info
		}
		if identity.CollectorID == "" && ep.CollectorID != "" {
			identity.CollectorID = ep.CollectorID
		}
		if identity.CollectorID == "" {
			if allowUnavailable && identityUnavailable(last) {
				out.Servers = append(out.Servers, ep)
				notes = append(notes, "collector identity deferred until delivery; observations remain queued for this endpoint")
				continue
			}
			return out, notes, errors.New("cannot authenticate delivery target identity; check connectivity/credentials or upgrade collector: " + safeIdentityError(last))
		}
		ep.CollectorID = identity.CollectorID
		if at, ok := groups[identity.CollectorID]; ok {
			root := &out.Servers[at]
			// Fail closed when automatic aliases would change authorization/CA policy.
			if root.Token != ep.Token || root.TokenEnv != ep.TokenEnv || root.CAFile != ep.CAFile || root.AllowInsecure != ep.AllowInsecure {
				return out, notes, errors.New("duplicate authenticated collector has different credentials or CA policy; use one servers entry with alternate_urls")
			}
			root.AlternateURLs = append(root.AlternateURLs, addresses...)
			notes = append(notes, "duplicate authenticated collector addresses grouped as failover; use alternate_urls on one servers entry")
		} else {
			groups[identity.CollectorID] = len(out.Servers)
			out.Servers = append(out.Servers, ep)
		}
	}
	return out, notes, out.Validate()
}

func identityUnavailable(err error) bool {
	var transport *Failure
	if errors.As(err, &transport) {
		return transport.Stage != "identity"
	}
	var response *HTTPError
	return errors.As(err, &response) && (response.Status == http.StatusTooManyRequests || response.Status >= 500)
}

func safeIdentityError(err error) string {
	if err == nil {
		return "no authenticated identity"
	}
	return FailureCode(err)
}
