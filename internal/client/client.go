// Package client is independent of the TUI. Read failover never becomes write
// failover, and every successful response is checked against a pinned project.
package client

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"

	"github.com/WhitenWhiten/topophany/internal/config"
	"github.com/WhitenWhiten/topophany/internal/model"
	"github.com/WhitenWhiten/topophany/internal/secure"
)

type Endpoint struct {
	CollectorID   string   `json:"collector_id,omitempty"`
	AlternateURLs []string `json:"alternate_urls,omitempty"`
	URL           string   `json:"url"`
	Token         string   `json:"token,omitempty"`
	TokenEnv      string   `json:"token_env,omitempty"`
	CAFile        string   `json:"ca_file,omitempty"`
	AllowInsecure bool     `json:"allow_insecure,omitempty"`
}
type Profile struct {
	Project string     `json:"project"`
	Servers []Endpoint `json:"servers"`
}
type Credentials struct {
	Schema   int                `json:"schema"`
	Active   string             `json:"active"`
	Profiles map[string]Profile `json:"profiles"`
}

func HTTP(ep Endpoint) (*http.Client, error) {
	return HTTPWithCAReader(ep, func(path string) ([]byte, error) {
		b, err := secure.ReadBounded(path, 1<<20)
		if err != nil {
			return nil, errors.New("collector CA file unreadable")
		}
		return b, nil
	})
}

func DefaultPath() (string, error) {
	if path := os.Getenv("TOPO_CREDENTIALS"); path != "" {
		return path, nil
	}
	d, e := os.UserConfigDir()
	if e != nil {
		return "", e
	}
	return filepath.Join(d, "topophany", "credentials.json"), nil
}
func Load(path string) (Credentials, error) {
	c, e := readCredentials(path)
	if e != nil {
		return c, e
	}
	return c, c.Validate()
}

func (c Credentials) Validate() error {
	if c.Schema != 1 || len(c.Profiles) == 0 || !config.ID(c.Active) {
		return errors.New("invalid credential schema or active profile")
	}
	if _, ok := c.Profiles[c.Active]; !ok {
		return errors.New("active profile missing")
	}
	for k, p := range c.Profiles {
		if !config.ID(k) {
			return errors.New("invalid profile name")
		}
		if e := p.Validate(); e != nil {
			return e
		}
	}
	return nil
}

func readCredentials(path string) (Credentials, error) {
	var c Credentials
	b, e := secure.PrivateRead(path)
	if e != nil {
		return c, e
	}
	if e = secure.Decode(strings.NewReader(string(b)), &c, 1<<20); e != nil {
		return c, e
	}
	return c, nil
}
func Save(path string, c Credentials) error {
	b, e := secure.MarshalJSONFile(c, "  ", secure.MaxPrivateFileBytes)
	if e != nil {
		return e
	}
	return secure.AtomicWrite(path, b, 0600)
}
func (p Profile) Validate() error {
	if !config.ID(p.Project) || len(p.Servers) == 0 || len(p.Servers) > 8 {
		return errors.New("profile needs project and 1..8 collector URLs")
	}
	seen := map[string]bool{}
	total := 0
	for _, s := range p.Servers {
		total += 1 + len(s.AlternateURLs)
		if total > 8 {
			return errors.New("profile allows at most 8 collector addresses in total")
		}
		if e := secure.URL(s.URL, s.AllowInsecure); e != nil {
			return e
		}
		if s.CollectorID != "" && (len(s.CollectorID) != 64 || strings.Trim(s.CollectorID, "0123456789abcdef") != "") {
			return errors.New("collector_id must be an authenticated 64-character collector identity")
		}
		if len(s.AlternateURLs) > 7 {
			return errors.New("at most 8 addresses per collector")
		}
		for _, address := range s.AlternateURLs {
			if err := secure.URL(address, s.AllowInsecure); err != nil {
				return err
			}
			if seen[address] || address == s.URL {
				return errors.New("duplicate alternate collector URL")
			}
			seen[address] = true
		}
		if seen[s.URL] {
			return errors.New("duplicate collector URL")
		}
		seen[s.URL] = true
		if s.Token != "" && s.TokenEnv != "" {
			return errors.New("choose token or token_env, not both")
		}
		if s.TokenEnv == "" {
			if e := secure.CheckToken(s.Token); e != nil {
				return e
			}
		}
	}
	return nil
}

type Client struct {
	diagnostics *diagnosticLog
	topologyMu  sync.Mutex
	topologies  map[string]cachedTopology
	profile     Profile
	transports  []*http.Client
	Now         func() time.Time
}

func New(p Profile) (*Client, error) {
	if e := p.Validate(); e != nil {
		return nil, e
	}
	// Reads try replicas and their alternate addresses in configured order.
	expanded := Profile{Project: p.Project}
	for _, ep := range p.Servers {
		addresses := append([]string{ep.URL}, ep.AlternateURLs...)
		ep.AlternateURLs = nil
		for _, address := range addresses {
			copy := ep
			copy.URL = address
			expanded.Servers = append(expanded.Servers, copy)
		}
	}
	p = expanded
	c := &Client{diagnostics: &diagnosticLog{}, profile: p, Now: time.Now}
	for _, ep := range p.Servers {
		h, e := HTTP(ep)
		if e != nil {
			c.Close()
			return nil, e
		}
		h.Transport = diagnosticTransport{inner: h.Transport, log: c.diagnostics}
		c.transports = append(c.transports, h)
	}
	return c, nil
}

// URLs are the collectors the client asks, in the order it asks them.
func (c *Client) URLs() []string {
	out := []string{}
	for _, ep := range c.profile.Servers {
		out = append(out, ep.URL)
	}
	return out
}

// Project is the project every answer must be of.
func (c *Client) Project() string { return c.profile.Project }

func (c *Client) Close() {
	for _, h := range c.transports {
		h.CloseIdleConnections()
	}
}
func endpointURL(ep Endpoint, path string, q url.Values) string {
	u, _ := url.Parse(ep.URL)
	u.Path = strings.TrimRight(u.Path, "/") + path
	u.RawQuery = q.Encode()
	return u.String()
}
func authorize(req *http.Request, ep Endpoint) error {
	token := ep.Token
	if ep.TokenEnv != "" {
		v, e := secure.SecretEnv(ep.TokenEnv)
		if e != nil {
			return e
		}
		token = v
	}
	if e := secure.CheckToken(token); e != nil {
		return e
	}
	req.Header.Set("Authorization", "Bearer "+token)
	req.Header.Set("User-Agent", "Topophany/"+model.Version)
	return nil
}

// ErrProjectMismatch means the peer returned evidence for another project.
var ErrProjectMismatch = errors.New("project identity mismatch; response rejected")

func (c *Client) Snapshot(ctx context.Context, observer string) (model.Snapshot, string, error) {
	return c.snapshot(ctx, observer, true)
}

func (c *Client) snapshot(ctx context.Context, observer string, retryBusy bool) (model.Snapshot, string, error) {
	var empty model.Snapshot
	var skew error // a collector of another release, passed over
	var missed misses
	busy := false
	for i, ep := range c.profile.Servers {
		known := c.knownTopology(ep.URL)
		query := url.Values{"observer": {observer}}
		if known.revision != "" {
			query.Set("topology_revision", known.revision)
		}
		req, e := http.NewRequestWithContext(ctx, "GET", endpointURL(ep, "/v1/snapshot", query), nil)
		if e != nil {
			return empty, "", errors.New("invalid request")
		}
		if e = authorize(req, ep); e != nil {
			return empty, "", e
		}
		result, miss := c.readEndpoint(req, i, false, model.MaxSnapshotBytes)
		if miss != "" {
			if ctx.Err() != nil {
				return empty, "", ctx.Err()
			}
			missed.add(ep, miss)
			continue
		}
		status, b := result.status, result.body
		if status == 401 || status == 403 {
			return empty, "", errors.New("collector authentication/authorization rejected; not falling through silently")
		}
		if status >= 500 || status == 429 {
			// Concurrent readers can meet the collector while it builds a
			// snapshot. Both LAN and overlay addresses may be that same
			// collector, so immediate failover alone cannot clear the lock.
			// Explicit snapshot contention or connection rotation earns one
			// delayed retry, after trying the other configured collectors first.
			if (status == 429 || status == 503) && len(b) <= 1024 {
				var reason struct {
					Error string `json:"error"`
				}
				if json.Unmarshal(b, &reason) == nil && (status == 429 && reason.Error == "snapshot_busy" ||
					status == 503 && reason.Error == "connection_rotating") {
					busy = true
				}
			}
			missed.add(ep, unavailable(status))
			continue
		}
		if status != 200 {
			return empty, "", fmt.Errorf("collector rejected read (HTTP %d)", status)
		}
		if result.overLimit {
			return empty, "", errors.New("snapshot budget exceeded")
		}
		var snap model.Snapshot
		if e = decodeSnapshot(b, &snap, known); e != nil {
			// During a rolling upgrade another collector may already
			// speak this client's schema; a malformed snapshot is refused.
			var schema errSchema
			if errors.As(e, &schema) {
				skew = schema
				missed.add(ep, "another release")
				continue
			}
			c.recordProtocol("response_format_invalid")
			return empty, "", errors.New("invalid collector snapshot")
		}
		if snap.Project != c.profile.Project || snap.Topology.Project != c.profile.Project {
			c.recordProtocol("response_identity_mismatch")
			return empty, "", ErrProjectMismatch
		}
		if (snap.Schema != model.BatchSchemaContracts && snap.Schema != model.SnapshotSchema) || snap.GeneratedAt.IsZero() {
			return empty, "", errors.New("unsupported snapshot contract")
		}
		if snap.ViewObserver != observer {
			c.recordProtocol("response_identity_mismatch")
			return empty, "", errors.New("observer view mismatch")
		}
		// A serving HTTP process with an old snapshot is not a healthy data source.
		if c.Now().Sub(snap.GeneratedAt) > 30*time.Second || snap.GeneratedAt.After(c.Now().Add(30*time.Second)) {
			c.recordProtocol("response_stale")
			missed.add(ep, "snapshot not current — are both clocks right?")
			continue
		}
		c.rememberTopology(ep.URL, snap)
		return snap, ep.URL, nil
	}
	if busy && retryBusy {
		// Busy snapshots and rotating connections advertise Retry-After: 1.
		// Rotation closes the connection; the retry uses a new one. Use a
		// fixed upper bound rather than trusting a response header. The viewer
		// keeps rendering while this read waits, and cancellation is prompt.
		timer := time.NewTimer(time.Second)
		defer timer.Stop()
		select {
		case <-ctx.Done():
			return empty, "", ctx.Err()
		case <-timer.C:
			return c.snapshot(ctx, observer, false)
		}
	}
	if skew != nil {
		return empty, "", fmt.Errorf("%w with a current, matching snapshot: %v%s", ErrNoCollector, skew, missed)
	}
	return empty, "", fmt.Errorf("%w with a current, matching snapshot%s", ErrNoCollector, missed)
}

// ErrNoCollector is a read that no configured collector answered: each was
// unreachable, failing or, for a snapshot, stale.
var ErrNoCollector = errors.New("no configured collector answered")

var errViewerBodyLimit = errors.New("viewer response exceeds byte limit")

// Error bodies supply optional diagnostics. Their size or a read failure must
// not turn an explicit rejection into a transport failure eligible for failover.
func readViewerBody(resp *http.Response, limit int64) ([]byte, error) {
	defer resp.Body.Close()
	if resp.StatusCode == http.StatusOK {
		if resp.ContentLength > limit {
			return nil, errViewerBodyLimit
		}
		// Length may be unknown, especially after gzip decoding.
		b, err := io.ReadAll(io.LimitReader(resp.Body, limit+1))
		if int64(len(b)) > limit {
			return nil, errViewerBodyLimit
		}
		return b, err
	}
	// The status alone decides viewer authorization. Do not wait for or
	// decompress an optional diagnostic before stopping replica selection.
	if resp.StatusCode == http.StatusUnauthorized || resp.StatusCode == http.StatusForbidden {
		return nil, nil
	}
	const maxDiagnostic = 1024
	if resp.ContentLength > maxDiagnostic {
		return nil, nil
	}
	b, err := io.ReadAll(io.LimitReader(resp.Body, maxDiagnostic+1))
	if err != nil || len(b) > maxDiagnostic {
		return nil, nil
	}
	return b, nil
}

// History is a check's raw samples under its current contract, newest
// first. Revision is the topology's and Contract the check's, both public.
type History struct {
	Project  string              `json:"project"`
	Revision string              `json:"revision"`
	Check    string              `json:"check"`
	Contract string              `json:"contract"`
	Entries  []model.Observation `json:"entries"`
}

// History reads up to limit (1..500) of a check's samples, failing over as
// Snapshot does: past unreachable or failing collectors, never past a
// rejection.
func (c *Client) History(ctx context.Context, check string, limit int) (History, string, error) {
	return c.history(ctx, check, limit, nil)
}

func (c *Client) history(ctx context.Context, check string, limit int, snapshot *HistoryView) (History, string, error) {
	var empty History
	if !config.ID(check) || limit < 1 || limit > 500 {
		return empty, "", errors.New("history needs a check ID and a limit of 1..500")
	}
	var missed misses
	for i, ep := range c.profile.Servers {
		if snapshot != nil && ep.URL != snapshot.Server {
			continue
		}
		req, e := http.NewRequestWithContext(ctx, "GET", endpointURL(ep, "/v1/history", url.Values{"check": {check}, "limit": {fmt.Sprint(limit)}}), nil)
		if e != nil {
			return empty, "", errors.New("invalid request")
		}
		if e = authorize(req, ep); e != nil {
			return empty, "", e
		}
		result, miss := c.readEndpoint(req, i, snapshot != nil, maxHistoryBytes)
		if miss != "" {
			if ctx.Err() != nil {
				return empty, "", ctx.Err()
			}
			missed.add(ep, miss)
			continue
		}
		status, b := result.status, result.body
		switch {
		case status == 401 || status == 403:
			return empty, "", errors.New("collector authentication/authorization rejected; not falling through silently")
		case status == 404:
			return empty, "", fmt.Errorf("collector has no check %q", check)
		case status >= 500 || status == 429:
			missed.add(ep, unavailable(status))
			continue
		case status != 200:
			return empty, "", fmt.Errorf("collector rejected read (HTTP %d)", status)
		case result.overLimit:
			return empty, "", errors.New("history budget exceeded")
		}
		var h History
		if e = secure.Decode(bytes.NewReader(b), &h, maxHistoryBytes); e != nil {
			c.recordProtocol("response_format_invalid")
			return empty, "", errors.New("invalid collector history")
		}
		if h.Project != c.profile.Project {
			c.recordProtocol("response_identity_mismatch")
			return empty, "", ErrProjectMismatch
		}
		if len(h.Revision) != 64 || len(h.Contract) != 64 || h.Check != check || len(h.Entries) > limit {
			c.recordProtocol("response_format_invalid")
			return empty, "", errors.New("invalid collector history")
		}
		// Each entry is held to what the collector held it to when a
		// worker sent it, so nothing drawn from it, such as a latency bar
		// from its duration, meets a value a sample cannot have.
		for _, v := range h.Entries {
			if v.Check != check || v.Project != h.Project || v.Contract != h.Contract || v.Revision != "" || !validEvidence(v) {
				c.recordProtocol("response_format_invalid")
				return empty, "", errors.New("invalid collector history")
			}
		}
		if snapshot != nil {
			if e = snapshot.Match(h, ep.URL); e != nil {
				return empty, "", e
			}
		}
		return h, ep.URL, nil
	}
	return empty, "", fmt.Errorf("%w with the history of %s%s", ErrNoCollector, check, missed)
}

// A collector bounds history to 1 MiB of samples; the envelope adds little.
const maxHistoryBytes = 2 << 20

// Rollups are a check's rollups under its current contract, laid out in
// slots of Step seconds, oldest first, with their Total. Since is the
// earliest moment the collector's rollups hold for the check. Revision is
// the topology's and Contract the check's, both public.
type Rollups struct {
	WindowEnd   time.Time      `json:"window_end,omitzero"`
	Project     string         `json:"project"`
	Revision    string         `json:"revision"`
	Check       string         `json:"check"`
	Contract    string         `json:"contract"`
	GeneratedAt time.Time      `json:"generated_at"`
	Step        int64          `json:"step_seconds"`
	Since       time.Time      `json:"since,omitzero"`
	Total       model.Rollup   `json:"total"`
	Slots       []model.Rollup `json:"slots"`
}

// Rollups reads a check's rollups in slots of step (5m, 1h or 1d) over the
// span before now, failing over as History does.
func (c *Client) Rollups(ctx context.Context, check, step, span string) (Rollups, string, error) {
	return c.rollups(ctx, check, step, span, time.Time{}, nil)
}

func (c *Client) RollupsAt(ctx context.Context, v HistoryView, step, span string, until time.Time) (Rollups, string, error) {
	if v.Server == "" || v.Project != c.profile.Project || len(v.Revision) != 64 || len(v.Contract) != 64 || until.IsZero() {
		return Rollups{}, "", errors.New("comparison needs a snapshot source, contract and fixed end time")
	}
	return c.rollups(ctx, v.Check, step, span, until, &v)
}

func (c *Client) rollups(ctx context.Context, check, step, span string, until time.Time, binding *HistoryView) (Rollups, string, error) {
	var empty Rollups
	if !config.ID(check) || len(step) > 8 || len(span) > 8 {
		return empty, "", errors.New("rollups need a check ID, a step and a span")
	}
	var missed misses
	for i, ep := range c.profile.Servers {
		if binding != nil && binding.Server != ep.URL {
			continue
		}
		query := url.Values{"check": {check}, "step": {step}, "span": {span}}
		if !until.IsZero() {
			query.Set("until", until.UTC().Format(time.RFC3339Nano))
		}
		req, e := http.NewRequestWithContext(ctx, "GET", endpointURL(ep, "/v1/rollups", query), nil)
		if e != nil {
			return empty, "", errors.New("invalid request")
		}
		if e = authorize(req, ep); e != nil {
			return empty, "", e
		}
		result, miss := c.readEndpoint(req, i, binding != nil, maxRollupBytes)
		if miss != "" {
			if ctx.Err() != nil {
				return empty, "", ctx.Err()
			}
			missed.add(ep, miss)
			continue
		}
		status, b := result.status, result.body
		switch {
		case status == 401 || status == 403:
			return empty, "", errors.New("collector authentication/authorization rejected; not falling through silently")
		case status == 404:
			return empty, "", fmt.Errorf("collector has no check %q", check)
		case status == 400:
			return empty, "", errors.New("collector refused the step or span; steps are 5m, 1h and 1d, spans up to 800d and 999 steps")
		case status >= 500 || status == 429:
			missed.add(ep, unavailable(status))
			continue
		case status != 200:
			return empty, "", fmt.Errorf("collector rejected read (HTTP %d)", status)
		case result.overLimit:
			return empty, "", errors.New("rollups budget exceeded")
		}
		// Like a snapshot, and unlike history, rollups may gain fields in
		// later releases; this client ignores those it does not know.
		var r Rollups
		if secure.JSONBudget(b) != nil || json.Unmarshal(b, &r) != nil {
			return empty, "", errors.New("invalid collector rollups")
		}
		if r.Project != c.profile.Project {
			c.recordProtocol("response_identity_mismatch")
			return empty, "", ErrProjectMismatch
		}
		if len(r.Revision) != 64 || len(r.Contract) != 64 || r.Check != check || r.Step <= 0 || len(r.Slots) > 1000 || !validRollup(r.Total) {
			return empty, "", errors.New("invalid collector rollups")
		}
		for i, slot := range r.Slots {
			if !validRollup(slot) || i > 0 && slot.Start.Before(r.Slots[i-1].Start.Add(time.Duration(r.Slots[i-1].Seconds)*time.Second)) {
				return empty, "", errors.New("invalid collector rollups")
			}
		}
		if binding != nil {
			if r.Revision != binding.Revision || r.Contract != binding.Contract {
				return empty, "", errors.New("comparison source contract changed; refresh and retry")
			}
			if !r.WindowEnd.Equal(until) {
				return empty, "", errors.New("collector did not honor the fixed history window; upgrade collector before comparing")
			}
		}
		return r, ep.URL, nil
	}
	return empty, "", fmt.Errorf("%w with the rollups of %s%s", ErrNoCollector, check, missed)
}

// A response of a thousand slots stays well under this.
const maxRollupBytes = 1 << 20
