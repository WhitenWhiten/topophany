package api

import (
	"encoding/json"
	"errors"
	"net/http"
	"slices"
	"time"

	"github.com/WhitenWhiten/topophany/internal/config"
	"github.com/WhitenWhiten/topophany/internal/model"
	"github.com/WhitenWhiten/topophany/internal/secure"
)

func (s *Server) acquire(scope, role string) bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.inflight[scope] >= 2 {
		return false
	}
	slots := s.slots
	if role != "worker" {
		slots = s.viewerSlots
	}
	select {
	case slots <- struct{}{}:
		s.inflight[scope]++
		return true
	default:
		return false
	}
}
func (s *Server) release(scope, role string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.inflight[scope]--
	slots := s.slots
	if role != "worker" {
		slots = s.viewerSlots
	}
	<-slots
}

func (s *Server) writeSnapshot(w http.ResponseWriter, r *http.Request, g *generation, view, principal string) {
	compressed := acceptsGzip(r.Header.Get("Accept-Encoding"))
	body, status, code := s.snapshotRepresentation(g, view, principal, compressed, r.URL.Query().Get("topology_revision"))
	if status != http.StatusOK {
		if status == 429 || code == "topology_reloaded" {
			w.Header().Set("Retry-After", "1")
		}
		writeError(w, status, code)
		return
	}
	w.Header().Add("Vary", "Accept-Encoding")
	if body.encoding != "" {
		w.Header().Set("Content-Encoding", body.encoding)
	}
	// A slow reader must not retain the cache/build mutex.
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(http.StatusOK)
	_, _ = w.Write(body.data)
}

// cachedSnapshot is the snapshot of view under g, the generation its
// request was admitted under.
func (s *Server) cachedSnapshot(g *generation, view, principal string) ([]byte, int, string) {
	body, status, code := s.snapshotRepresentation(g, view, principal, false, "")
	return body.data, status, code
}

type snapshotBody struct {
	data     []byte
	encoding string
}

func (s *Server) snapshotRepresentation(g *generation, view, principal string, compressed bool, knownRevision string) (snapshotBody, int, string) {
	// Reload takes this lock before changing any snapshot dependency. Refuse
	// an old authority before reading storage or ledger metadata, even on a
	// cache hit, and keep the generation stable until capture is complete.
	s.reloadMu.RLock()
	defer s.reloadMu.RUnlock()
	if g != s.generation() {
		return snapshotBody{}, http.StatusServiceUnavailable, "topology_reloaded"
	}
	// Capture bounded store tails once per second. Cache at most eight observer
	// projections (32 MiB total) so switching views cannot amplify store reads.
	// Waiting readers never queue expensive work, and writes use a separate mutex.
	// What is cached was built under one generation and is served under no
	// other.
	if !s.snapshotMu.TryLock() {
		return snapshotBody{}, 429, "snapshot_busy"
	}
	defer s.snapshotMu.Unlock()
	now := s.Now()
	if s.snapshotCache == nil || s.snapshotGen != g || now.Before(s.snapshotAt) || now.Sub(s.snapshotAt) >= time.Second {
		s.snapshotGen = g
		s.snapshotEvidence = s.preparedEvidence(g)
		s.snapshotAt = now
		s.snapshotStorage = s.Store.Usage()
		s.snapshotAvailable = nil
		s.snapshotCache = map[string][]byte{}
		s.snapshotGzip = map[string][]byte{}
		s.snapshotCacheBytes = 0
		s.snapshotMisses = map[string]int{}
		s.snapshotBuilds = 0
	}
	key := view
	omitTopology := knownRevision == g.publicRevision
	if omitTopology {
		key += "\x00dynamic"
	}
	if _, ok := s.snapshotCache[key]; ok {
		return s.snapshotResponse(key, compressed), http.StatusOK, ""
	}
	if s.snapshotMisses[principal] >= 2 || s.snapshotBuilds >= 8 {
		return snapshotBody{}, 429, "snapshot_rate_limited"
	}
	s.snapshotMisses[principal]++
	s.snapshotBuilds++
	snap := s.buildPreparedSnapshot(s.snapshotEvidence, view, s.snapshotAt)
	usage := model.StorageUsage(s.snapshotStorage)
	usage.Observers = slices.Clone(usage.Observers)
	if view != "" {
		usage.Observers = slices.DeleteFunc(usage.Observers, func(o model.StorageObserverUsage) bool { return o.Observer != view })
	}
	snap.Storage = &usage
	if !s.ExposeIngressSources {
		snap.Ingress = pseudonymousIngress(snap.Ingress, s.ingressSalt[:])
	}
	if s.Ledger != nil {
		snap.Ledger = s.Ledger.Recent(view, s.snapshotAt)
	}
	if s.snapshotAvailable == nil {
		s.snapshotAvailable = map[string][]model.Availability{}
	}
	// Read only checks present in this view. Repeated/overlapping views share
	// each check's first rollup reading, including empty results.
	for i := range snap.Checks {
		id := snap.Checks[i].ID
		available, ok := s.snapshotAvailable[id]
		if !ok {
			available = s.Store.Availability(id, g.contracts[id], s.snapshotAt)
			s.snapshotAvailable[id] = available
		}
		snap.Checks[i].Availability = available
	}
	// The engine plan has already detached and redacted this generation's
	// topology and supplied its public revision and check contracts.
	if omitTopology {
		snap.Topology = model.Config{}
		snap.TopologyOmitted = true
	}
	raw, err := summaryPublicJSON(snap)
	if err != nil {
		return snapshotBody{}, 503, "snapshot_budget_exceeded"
	}
	for key, old := range s.snapshotCache {
		if s.snapshotCacheBytes+len(raw) <= 32<<20 && len(s.snapshotCache) < 8 {
			break
		}
		delete(s.snapshotCache, key)
		s.snapshotCacheBytes -= len(old) + len(s.snapshotGzip[key])
		delete(s.snapshotGzip, key)
	}
	s.snapshotCache[key] = raw
	s.snapshotCacheBytes += len(raw)
	return s.snapshotResponse(key, compressed), http.StatusOK, ""
}

// Called with snapshotMu held. Generate gzip only when requested, including
// after an identity cache hit. A present nil entry remembers that compression
// was unhelpful, so later requests do not repeat that work.
func (s *Server) snapshotResponse(key string, compressed bool) snapshotBody {
	raw := s.snapshotCache[key]
	if !compressed {
		return snapshotBody{data: raw}
	}
	zipped, tried := s.snapshotGzip[key]
	if !tried {
		zipped = compressSnapshot(raw)
		for other, old := range s.snapshotCache {
			if s.snapshotCacheBytes+len(zipped) <= 32<<20 {
				break
			}
			if other == key {
				continue
			}
			s.snapshotCacheBytes -= len(old) + len(s.snapshotGzip[other])
			delete(s.snapshotCache, other)
			delete(s.snapshotGzip, other)
		}
		// Each raw response is at most 8 MiB and gzip is retained only if
		// smaller, so keeping this entry always fits the 32 MiB budget.
		s.snapshotGzip[key] = zipped
		s.snapshotCacheBytes += len(zipped)
	}
	if zipped != nil {
		return snapshotBody{zipped, "gzip"}
	}
	return snapshotBody{data: raw}
}

var errSnapshotBudget = errors.New("snapshot budget exceeded")

func summaryJSON(s model.Snapshot) ([]byte, error) {
	// Redact before deriving the viewer's identity, including nested last
	// observations. Keep the execution snapshot and stored evidence unchanged.
	s.Topology = config.Public(s.Topology)
	s.Revision = config.Revision(s.Topology)
	return summaryPublicJSON(s)
}

func summaryPublicJSON(s model.Snapshot) ([]byte, error) {
	s.Checks = slices.Clone(s.Checks)
	// History remains the source of full diagnostic evidence.
	s.DetailsOmitted = true
	for i := range s.Checks {
		c := &s.Checks[i]
		c.Reason = model.SummaryText(c.Reason)
		if c.Last != nil {
			v := model.SummaryObservation(*c.Last)
			v.Contract, v.Revision = c.Contract, ""
			c.Last = &v
		}
	}
	references := 8192
	trim := func(ids []string) []string {
		n := min(len(ids), 32, references)
		references -= n
		return ids[:n]
	}
	for i := range s.Incidents {
		s.Incidents[i].Checks = trim(s.Incidents[i].Checks)
		s.Incidents[i].CounterEvidence = trim(s.Incidents[i].CounterEvidence)
	}
	s.Ledger = slices.Clone(s.Ledger)
	for i := range s.Ledger {
		s.Ledger[i].Checks = trim(s.Ledger[i].Checks)
	}
	for _, states := range [][]model.EntityState{s.Nodes, s.Endpoints, s.Services, s.Paths, s.Links} {
		for i := range states {
			states[i].Reason = model.SummaryText(states[i].Reason)
			states[i].Checks = trim(states[i].Checks)
		}
	}
	raw, err := json.Marshal(s)
	within := func() bool { return err == nil && len(raw) <= model.MaxSnapshotBytes && secure.JSONBudget(raw) == nil }
	if err != nil {
		return nil, err
	}
	if within() {
		return raw, nil
	}
	for i := range s.Checks {
		s.Checks[i].Availability = nil
	}
	raw, err = json.Marshal(s)
	if err != nil {
		return nil, err
	}
	if within() {
		return raw, nil
	}
	for i := range s.Checks {
		s.Checks[i].Last = nil
		s.Checks[i].Reason = "summary budget reached; consult check history"
	}
	raw, err = json.Marshal(s)
	if err != nil {
		return nil, err
	}
	if !within() {
		return nil, errSnapshotBudget
	}
	return raw, nil
}
