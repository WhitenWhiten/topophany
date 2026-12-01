package alert

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"maps"
	"net"
	"net/http"
	"os"
	"reflect"
	"slices"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/WhitenWhiten/topophany/internal/ledger"
	"github.com/WhitenWhiten/topophany/internal/model"
	"github.com/WhitenWhiten/topophany/internal/secure"
	"github.com/WhitenWhiten/topophany/internal/view"
)

// Delivery bounds: what waits per webhook, how long an alert waits for a
// webhook that will not take it, the longest pause between tries, and the
// largest queue file a collector reads.
const (
	queueSize = 64
	maxAge    = 24 * time.Hour
	maxPause  = 5 * time.Minute
	maxBytes  = 16 << 20
)

// Notifier turns what a collector concludes into alerts and delivers them
// to the webhooks that take them, in order, one at a time per webhook, at
// least once; a full queue keeps each observer's share (see room). An
// alert a webhook fails to take, or takes with 408, 429 or a 5xx status,
// is tried again with pauses growing to five minutes until it has waited
// a day; one it refuses otherwise, or answers with a redirect, which is
// never followed, is dropped. With a Path, what waits is kept there, so a
// collector that stops or reloads loses none of it. Each drop is logged,
// by webhook ID: a webhook's URL is a secret and is never logged, nor
// kept with the alerts.
type Notifier struct {
	delivery          map[string]DeliveryState
	Project, Instance string
	Log               func(format string, args ...any)
	Client            *http.Client                    // nil: no proxy, no redirects, 10s timeout
	Backoff           func(attempt int) time.Duration // nil: 2^attempt seconds, at most five minutes
	MaxAge            time.Duration                   // how long an alert waits; zero: a day
	Path              string                          // where waiting alerts are kept; empty: in memory only

	writeMu     sync.Mutex                              // snapshots are captured and persisted in this order
	writeFile   func(string, []byte, os.FileMode) error // nil: secure.AtomicWrite
	configuring sync.Mutex                              // one Configure or Close at a time
	mu          sync.Mutex
	hooks       map[string]*hook
	queues      map[string]*queue // by webhook ID
	silent      map[string]bool   // observers told of as silent
	unwritten   bool              // the last write of Path failed
}

type hook struct {
	Webhook
	wake          chan struct{}
	cancel        context.CancelFunc
	done          chan struct{}
	primaryDownAt time.Time // under Notifier.mu, as are takeover and shadow
	takeover      bool
	shadow        queue
}

// queue is what waits for a webhook, oldest first, and what came of the
// alerts it was sent.
type queue struct {
	Waiting   []queued                  `json:"waiting"`
	Inhibited map[string]bool           `json:"inhibited,omitempty"`
	Notices   map[string]incidentNotice `json:"incident_notices,omitempty"`
	Sent      int                       `json:"sent"`
	Dropped   int                       `json:"dropped"`
}

type queued struct {
	Event    Event     `json:"event"`
	Observer string    `json:"observer"`
	Queued   time.Time `json:"queued"`
	Tries    int       `json:"tries,omitempty"`
}

type saved struct {
	Schema   int               `json:"schema"`
	Webhooks map[string]*queue `json:"webhooks"`
}

// Load reads what waited at Path when the collector stopped, to be sent
// once Configure names the webhooks again. A file it cannot read stops
// the collector rather than being replaced, as the incident ledger does.
func (n *Notifier) Load() error {
	n.mu.Lock()
	defer n.mu.Unlock()
	n.queues = map[string]*queue{}
	n.delivery = map[string]DeliveryState{}
	if n.Path != "" {
		if previous, err := readStatus(n.Path + ".status.json"); err == nil {
			for _, h := range previous.Webhooks {
				n.delivery[h.ID] = h.Delivery
			}
		}
	}
	if n.Path == "" {
		return nil
	}
	b, e := secure.ReadBounded(n.Path, maxBytes)
	switch {
	case errors.Is(e, os.ErrNotExist):
		return nil
	case e != nil:
		return e
	}
	var s saved
	if e = secure.Decode(strings.NewReader(string(b)), &s, maxBytes); e != nil || s.Schema != 1 {
		return fmt.Errorf("alert queue %s is invalid; move it aside to start a new one", n.Path)
	}
	for id, q := range s.Webhooks {
		if q == nil || len(q.Waiting) > queueSize || len(q.Inhibited) > maxInhibited || len(q.Notices) > maxIncidentNotices {
			return fmt.Errorf("alert queue %s is invalid; move it aside to start a new one", n.Path)
		}
		for key := range q.Inhibited {
			if len(key) != 64 || strings.Trim(key, "0123456789abcdef") != "" || !q.Inhibited[key] {
				return fmt.Errorf("alert queue %s has an invalid inhibition record", n.Path)
			}
		}
		for key, notice := range q.Notices {
			if len(key) != 64 || strings.Trim(key, "0123456789abcdef") != "" || notice.At.IsZero() || notice.Deferred && !notice.Closed {
				return fmt.Errorf("alert queue %s has an invalid incident notice", n.Path)
			}
		}
		// Older queues predate admission bounds. Normalize them before they
		// can be persisted again, keeping survivor order and observer shares.
		waiting := q.Waiting[:0]
		for _, item := range q.Waiting {
			bounded, err := item.Event.bounded()
			if err != nil {
				q.Dropped++
				n.logf("alert %s from observer %s to webhook %s dropped: %v", item.Event.Kind, item.Observer, id, err)
				continue
			}
			item.Event = bounded
			item.Event.Observer = item.Observer
			waiting = append(waiting, item)
		}
		q.Waiting = waiting
		n.queues[id] = q
		if len(q.Waiting) > 0 {
			n.logf("alerts: %d wait for webhook %s from before; %d sent and %d dropped so far", len(q.Waiting), id, q.Sent, q.Dropped)
		}
	}
	return nil
}

// Configure makes a's webhooks those alerts go to, as at start or on a
// reload. A webhook keeps what waits for it by its ID, sent as it is now
// configured; what waits for one removed is dropped.
func (n *Notifier) Configure(a Config) {
	n.configuring.Lock()
	defer n.configuring.Unlock()
	a.Webhooks = slices.Clone(a.Webhooks)
	for i := range a.Webhooks {
		w := &a.Webhooks[i]
		w.schedule = nil
		for _, window := range w.Recurring {
			if schedule, err := compileWindow(window); err == nil {
				w.schedule = append(w.schedule, schedule)
			}
		}
	}
	n.mu.Lock()
	next := map[string]*hook{}
	for _, w := range a.Webhooks {
		if h := n.hooks[w.ID]; h != nil && reflect.DeepEqual(h.Webhook, w) {
			next[w.ID] = h
		}
	}
	stopping := []*hook{}
	for id, h := range n.hooks {
		if next[id] != h {
			stopping = append(stopping, h)
		}
	}
	n.hooks = next
	n.mu.Unlock()
	// Stopped without the lock, which a delivery takes when it finishes.
	for _, h := range stopping {
		h.cancel()
		<-h.done
	}
	n.mu.Lock()
	defer n.save()
	defer n.mu.Unlock()
	if n.queues == nil {
		n.queues = map[string]*queue{}
	}
	named := map[string]bool{}
	for _, w := range a.Webhooks {
		named[w.ID] = true
		if n.queues[w.ID] == nil {
			n.queues[w.ID] = &queue{}
		}
		if !w.InhibitDependencies {
			n.queues[w.ID].Inhibited = nil
		}
		if !w.usesIncidentTimers() {
			n.queues[w.ID].Notices = nil
		}
		if n.hooks[w.ID] == nil {
			ctx, cancel := context.WithCancel(context.Background())
			h := &hook{Webhook: w, wake: make(chan struct{}, 1), cancel: cancel, done: make(chan struct{})}
			if w.Failover != nil && w.Failover.StandbyInstance == n.Instance {
				h.shadow.Inhibited = maps.Clone(n.queues[w.ID].Inhibited)
				h.shadow.Notices = maps.Clone(n.queues[w.ID].Notices)
			}
			n.hooks[w.ID] = h
			go n.deliver(ctx, h)
		}
	}
	for id, q := range n.queues {
		if !named[id] {
			if len(q.Waiting) > 0 {
				n.logf("%d alerts for webhook %s dropped: it is no longer configured", len(q.Waiting), id)
			}
			delete(n.queues, id)
		}
	}
}

// Close stops delivering and waits until it has. What waits stays at Path
// for the next start.
func (n *Notifier) Close() {
	n.configuring.Lock()
	defer n.configuring.Unlock()
	n.mu.Lock()
	hooks := n.hooks
	n.hooks = nil
	n.mu.Unlock()
	for _, h := range hooks {
		h.cancel()
		<-h.done
	}
}

// Observe tells of what changed at snap, a snapshot of all observers: the
// incidents that opened and closed among changes and, once settled, the
// observers that fell silent or report again. An observer silent when
// the collector starts is told of once it has settled; one that reports
// again is told of only if it was told of as silent.
func (n *Notifier) Observe(snap model.Snapshot, changes []ledger.Change, settled bool) {
	v := view.View{Snapshot: snap, Now: snap.GeneratedAt}
	events := []Event{}
	for _, c := range changes {
		switch c.Kind {
		case "opened":
			events = append(events, incidentEvent(v, "incident.opened", c.Record, snap.GeneratedAt))
		case "closed":
			events = append(events, incidentEvent(v, "incident.closed", c.Record, snap.GeneratedAt))
		}
	}
	n.mu.Lock()
	queuedAny := false
	defer func() {
		n.mu.Unlock()
		if queuedAny {
			n.save()
		}
	}()
	if n.silent == nil {
		n.silent = map[string]bool{}
	}
	known := map[string]bool{}
	for _, o := range snap.Observers {
		known[o.ID] = true
		switch up := o.Health == "up"; {
		case !up && !n.silent[o.ID] && settled:
			n.silent[o.ID] = true
			events = append(events, observerEvent(v, "observer.silent", o, snap.GeneratedAt))
		case up && n.silent[o.ID]:
			delete(n.silent, o.ID)
			events = append(events, observerEvent(v, "observer.back", o, snap.GeneratedAt))
		}
	}
	for id := range n.silent {
		if !known[id] {
			delete(n.silent, id)
		}
	}
	var targets map[string]string
	var dependencies *dependencyHealth
	for _, h := range n.hooks {
		sender := n.sender(h)
		q := n.queues[h.ID]
		if !sender {
			if h.Failover == nil || h.Failover.StandbyInstance != n.Instance {
				continue
			}
			q = &h.shadow
		}
		selected := events
		if h.InhibitDependencies && (len(events) > 0 || len(q.Inhibited) > 0 || h.EscalationSeconds > 0) {
			if dependencies == nil {
				dependencies = snapshotDependencies(snap)
			}
			var changed bool
			selected, changed = h.inhibitedEvents(v, selected, q, dependencies)
			queuedAny = queuedAny || sender && changed
		}
		if h.GroupByTarget && (len(selected) > 0 || h.usesIncidentTimers()) {
			if targets == nil {
				targets = declaredTargets(snap.Topology)
			}
			if len(selected) > 0 {
				selected = h.groupedEvents(v, selected, targets, q.Inhibited)
			}
		}
		if h.usesIncidentTimers() {
			var changed bool
			selected, changed = h.timedEvents(v, selected, q, targets, dependencies)
			queuedAny = queuedAny || sender && changed
		}
		for _, e := range selected {
			if !h.wantsEvent(e) || h.MaintenanceMode == "suppress" && !h.quietDeadline(e.At).IsZero() {
				continue
			}
			e = e.localized(v, h.Language)
			e, budgetErr := e.bounded()
			if budgetErr != nil {
				if sender {
					q.Dropped++
					n.logf("alert %s from observer %s to webhook %s dropped: %v", e.Kind, e.Observer, h.ID, budgetErr)
					queuedAny = true
				}
				continue
			}
			n.addWaiting(h.ID, q, queued{Event: e, Observer: e.Observer, Queued: time.Now().UTC()}, sender)
			if sender {
				queuedAny = true
				signalHook(h)
			}
		}
	}
}

func signalHook(h *hook) {
	select {
	case h.wake <- struct{}{}:
	default:
	}
}

func (n *Notifier) addWaiting(id string, q *queue, item queued, log bool) {
	if len(q.Waiting) >= queueSize {
		q.Dropped++
		gone, ok := q.room(item.Observer)
		if !ok {
			if log {
				n.logf("alert %s from observer %s to webhook %s dropped: %d alerts already wait", item.Event.Kind, item.Observer, id, queueSize)
			}
			return
		}
		if log {
			n.logf("alert %s from observer %s to webhook %s dropped for one from observer %s: %d alerts already wait", gone.Event.Kind, gone.Observer, id, item.Observer, queueSize)
		}
	}
	q.Waiting = append(q.Waiting, item)
}

// room makes room in a full q for an alert from observer. The newest
// alert of the observer with the most waiting gives way, if that is more
// than observer has, so that a worker, which can make as many incidents
// as it likes for its own observer, cannot crowd out another observer's
// alerts: a full queue holds each observer's fair share. The oldest stays
// whoever it is from, as it may be being sent.
func (q *queue) room(observer string) (queued, bool) {
	counts := map[string]int{}
	for _, w := range q.Waiting {
		counts[w.Observer]++
	}
	victim := 0
	for i := len(q.Waiting) - 1; i > 0; i-- {
		if victim == 0 || counts[q.Waiting[i].Observer] > counts[q.Waiting[victim].Observer] {
			victim = i
		}
	}
	if victim == 0 || counts[q.Waiting[victim].Observer] <= counts[observer] {
		return queued{}, false
	}
	gone := q.Waiting[victim]
	q.Waiting = slices.Delete(q.Waiting, victim, victim+1)
	return gone, true
}

// deliver sends what waits for h, oldest first, until ctx ends.
func (n *Notifier) deliver(ctx context.Context, h *hook) {
	defer close(h.done)
	if h.Failover != nil && h.Failover.StandbyInstance == n.Instance {
		done := make(chan struct{})
		go func() {
			defer close(done)
			n.watchPrimary(ctx, h)
		}()
		defer func() { <-done }()
	}
	lastFailure := ""
	for {
		n.mu.Lock()
		active := n.sender(h)
		n.mu.Unlock()
		if !active {
			select {
			case <-ctx.Done():
				return
			case <-h.wake:
				continue
			}
		}
		if until := h.quietDeadline(time.Now()); !until.IsZero() {
			timer := time.NewTimer(time.Until(until))
			select {
			case <-ctx.Done():
				timer.Stop()
				return
			case <-timer.C:
			}
			continue
		}
		n.mu.Lock()
		q := n.queues[h.ID]
		var next *queued
		if n.sender(h) && q != nil && len(q.Waiting) > 0 {
			v := q.Waiting[0]
			next = &v
		}
		n.mu.Unlock()
		if next == nil {
			lastFailure = ""
			select {
			case <-ctx.Done():
				return
			case <-h.wake:
				continue
			}
		}
		if !h.wantsEvent(next.Event) {
			n.finish(h.ID, false, "alert %s to webhook %s dropped: it no longer takes it", next.Event.Kind, h.ID)
			lastFailure = ""
			continue
		}
		if waited := time.Since(next.Queued); waited >= n.maxAge() {
			if lastFailure == "" {
				n.finish(h.ID, false, "alert %s to webhook %s dropped after waiting %s, tried %d times", next.Event.Kind, h.ID, waited.Round(time.Second), next.Tries)
			} else {
				n.finish(h.ID, false, "alert %s to webhook %s dropped after waiting %s, tried %d times, last %s", next.Event.Kind, h.ID, waited.Round(time.Second), next.Tries, lastFailure)
			}
			lastFailure = ""
			continue
		}
		status, failure := n.post(ctx, h.Webhook, next.Event)
		if ctx.Err() == nil {
			n.recordAttempt(h.ID, status, failure)
		}
		switch {
		case ctx.Err() != nil:
			return
		case failure == "" && status/100 == 2:
			n.finish(h.ID, true, "")
			lastFailure = ""
			continue
		case failure == "" && (status/100 == 3 || status/100 == 4 && status != 408 && status != 429):
			n.finish(h.ID, false, "alert %s to webhook %s refused with HTTP %d; dropped", next.Event.Kind, h.ID, status)
			lastFailure = ""
			continue
		case failure == "":
			failure = "HTTP " + strconv.Itoa(status)
		}
		lastFailure = failure
		tries := n.tried(h.ID)
		if waited := time.Since(next.Queued); waited >= n.maxAge() {
			n.finish(h.ID, false, "alert %s to webhook %s dropped after waiting %s, tried %d times, last %s", next.Event.Kind, h.ID, waited.Round(time.Second), tries, failure)
			lastFailure = ""
			continue
		}
		pause := min(time.Duration(1)<<min(tries, 30)*time.Second, maxPause)
		if n.Backoff != nil {
			pause = n.Backoff(tries)
		}
		select {
		case <-ctx.Done():
			return
		case <-time.After(pause):
		}
	}
}

// finish takes the oldest alert waiting for webhook id off its queue, as
// sent or, with why, as dropped.
func (n *Notifier) finish(id string, sent bool, format string, args ...any) {
	n.mu.Lock()
	q := n.queues[id]
	if q == nil || len(q.Waiting) == 0 {
		n.mu.Unlock()
		return
	}
	q.Waiting = q.Waiting[1:]
	if sent {
		q.Sent++
	} else {
		q.Dropped++
		n.logf(format, args...)
	}
	n.mu.Unlock()
	n.save()
}

// tried counts a failed try of the oldest alert waiting for webhook id.
func (n *Notifier) tried(id string) int {
	n.mu.Lock()
	q := n.queues[id]
	if q == nil || len(q.Waiting) == 0 {
		n.mu.Unlock()
		return 0
	}
	q.Waiting[0].Tries++
	tries := q.Waiting[0].Tries
	n.mu.Unlock()
	n.save()
	return tries
}

func (n *Notifier) maxAge() time.Duration {
	if n.MaxAge > 0 {
		return n.MaxAge
	}
	return maxAge
}

// save writes what waits to Path. One it cannot write is kept in memory
// and said so, once, and again once it is written.
func (n *Notifier) save() {
	if n.Path == "" {
		return
	}
	n.writeMu.Lock()
	defer n.writeMu.Unlock()
	n.mu.Lock()
	b, e := json.Marshal(saved{Schema: 1, Webhooks: n.queues})
	status := n.statusLocked(time.Now().UTC())
	n.mu.Unlock()
	if e == nil && len(b) > maxBytes {
		e = errors.New("encoded alert queue exceeds restart read budget")
	}
	if e == nil {
		write := n.writeFile
		if write == nil {
			write = secure.AtomicWrite
		}
		e = write(n.Path, b, 0600)
	}
	status.QueueDurable = e == nil
	if data, err := json.Marshal(status); err == nil {
		if err = secure.AtomicWrite(n.Path+".status.json", data, 0600); err != nil {
			n.logf("alert status report could not be written")
		}
	}
	n.mu.Lock()
	defer n.mu.Unlock()
	switch {
	case e != nil && !n.unwritten:
		n.logf("alert queue not written; keeping it in memory: %v", e)
	case e == nil && n.unwritten:
		n.logf("alert queue written again")
	}
	n.unwritten = e != nil
}

func (n *Notifier) BackupData() ([]byte, error) {
	n.mu.Lock()
	defer n.mu.Unlock()
	data, err := json.Marshal(saved{Schema: 1, Webhooks: n.queues})
	if err == nil && len(data) > maxBytes {
		return nil, errors.New("alert queue exceeds its backup budget")
	}
	return data, err
}

// post sends e to w once: the status it answered, or why it did not.
func (n *Notifier) post(ctx context.Context, w Webhook, e Event) (int, string) {
	w, err := w.resolvedDelivery()
	if err != nil {
		return 0, "alert_destination_unavailable"
	}
	if w.Format == "smtp" {
		return w.postMail(ctx, e, n.Project)
	}
	req, err := w.request(ctx, e, n.Project, n.Instance)
	if err != nil {
		return 0, "invalid request"
	}
	client := n.Client
	if client == nil {
		client, err = w.httpClient()
		if err != nil {
			return 0, "alert_transport_unavailable"
		}
		defer client.CloseIdleConnections()
	}
	resp, err := client.Do(req)
	if err != nil {
		return 0, secure.ErrorCode(err)
	}
	defer resp.Body.Close()
	return channelResult(w.Format, resp)
}

var defaultClient = &http.Client{
	Timeout: 10 * time.Second,
	Transport: &http.Transport{
		Proxy:                  nil,
		DisableCompression:     true, // what is read of an answer is what it sent
		DialContext:            (&net.Dialer{Timeout: 10 * time.Second}).DialContext,
		TLSHandshakeTimeout:    10 * time.Second,
		ResponseHeaderTimeout:  10 * time.Second,
		MaxResponseHeaderBytes: 32768,
		MaxIdleConns:           4,
		IdleConnTimeout:        30 * time.Second,
		ForceAttemptHTTP2:      true,
	},
	CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse },
}

func (n *Notifier) logf(format string, args ...any) {
	if n.Log != nil {
		n.Log(format, args...)
	}
}
