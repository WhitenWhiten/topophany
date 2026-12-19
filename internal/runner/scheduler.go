// Package runner provides a bounded, non-overlapping, jittered scheduler. A
// storage failure stops scheduling rather than silently dropping measurements.
package runner

import (
	"context"
	"fmt"
	"math/rand/v2"
	"slices"
	"sync"
	"time"

	"github.com/WhitenWhiten/topophany/internal/config"
	"github.com/WhitenWhiten/topophany/internal/model"
	"github.com/WhitenWhiten/topophany/internal/secure"
)

type Probe func(context.Context, model.Config, model.Check) model.Observation
type Sink func(model.Observation) error
type Scheduler struct {
	Config       model.Config
	Observer     string
	Workers      int
	Boot         string
	Probe        Probe
	Sink         Sink
	sequence     uint64
	contracts    map[string]string
	next         map[string]time.Time
	resumed      bool
	sourceBoot   string
	sourceTiming map[string]sourceTiming

	sources       SourceRuntime
	sourceSink    BatchSink
	sourceWorkers int
}
type sourceTiming struct {
	due      time.Time
	failures int
}

type completed struct {
	index       int
	observation model.Observation
}

func New(c model.Config, observer string, workers int, p Probe, sink Sink) (*Scheduler, error) {
	if e := config.Validate(c); e != nil {
		return nil, e
	}
	found := false
	for _, o := range c.Observers {
		found = found || o.ID == observer
	}
	if !found {
		return nil, fmt.Errorf("unknown local observer %q", observer)
	}
	if workers < 1 || workers > 32 || p == nil || sink == nil {
		return nil, fmt.Errorf("invalid scheduler settings")
	}
	boot, e := secure.Token()
	if e != nil {
		return nil, e
	}
	return &Scheduler{Config: c, Observer: observer, Workers: workers, Boot: boot, sourceBoot: boot, Probe: p, Sink: sink, sourceWorkers: maxSourceWorkers}, nil
}

// Continue resumes sequencing and the cadence of unchanged checks after the
// previous scheduler has stopped. Newly introduced work is spread over its
// interval, up to ten seconds.
func (s *Scheduler) Continue(previous *Scheduler) {
	if previous == nil || previous.Observer != s.Observer || previous.Config.Project != s.Config.Project {
		return
	}
	s.Boot, s.sequence, s.resumed = previous.Boot, previous.sequence, true
	s.next = make(map[string]time.Time)
	oldChecks := map[string]model.Check{}
	for _, x := range previous.Config.Checks {
		if x.Observer == s.Observer && x.Scheduled() {
			oldChecks[x.ID] = x
		}
	}
	s.contracts = config.Contracts(s.Config)
	oldContracts := config.Contracts(previous.Config)
	for _, x := range s.checks() {
		if old, ok := oldChecks[x.ID]; ok && old.IntervalSeconds == x.IntervalSeconds && old.MaintenanceUntil.Equal(x.MaintenanceUntil) && oldContracts[x.ID] == s.contracts[x.ID] {
			s.next[x.ID] = previous.next[x.ID]
		}
	}
	s.sourceTiming = make(map[string]sourceTiming)
	current, bindings := s.localSources()
	_, oldBindings := previous.localSources()
	for _, src := range current {
		old, ok := config.Source(previous.Config, src.ID)
		resolved, _ := config.Source(s.Config, src.ID)
		old.Notes, old.Name = resolved.Notes, resolved.Name
		if !ok || old != resolved || len(bindings[src.ID]) != len(oldBindings[src.ID]) {
			continue
		}
		unchanged := true
		for _, check := range bindings[src.ID] {
			prior, found := oldChecks[check.ID]
			if !found || !prior.MaintenanceUntil.Equal(check.MaintenanceUntil) || oldContracts[check.ID] != s.contracts[check.ID] {
				unchanged = false
				break
			}
		}
		if unchanged {
			s.sourceTiming[src.ID] = previous.sourceTiming[src.ID]
		}
	}
}

func (s *Scheduler) initialDue(now time.Time, interval int) time.Time {
	spread := time.Second
	if s.resumed {
		spread = time.Duration(max(1, min(10, interval))) * time.Second
	}
	return now.Add(rand.N(spread))
}
func (s *Scheduler) stamp(v model.Observation) model.Observation {
	s.sequence++
	if s.contracts == nil {
		s.contracts = config.Contracts(s.Config)
	}
	v.Project = s.Config.Project
	v.Contract = s.contracts[v.Check]
	v.Revision = ""
	v.Observer = s.Observer
	v.Boot = s.Boot
	v.Sequence = s.sequence
	v.ID = fmt.Sprintf("%s.%s.%d", s.Observer, s.Boot, s.sequence)
	v.ReceivedAt = time.Time{}
	return v
}
func (s *Scheduler) checks() []model.Check {
	r := []model.Check{}
	for _, x := range s.Config.Checks {
		if x.Kind != "external" && x.Observer == s.Observer && x.Scheduled() {
			r = append(r, x)
		}
	}
	return r
}

// ValidateExecution completes local runtime preflight without starting probes.
// Reload callers must pass this before retiring a running scheduler.
func (s *Scheduler) ValidateExecution() error {
	sources, _ := s.localSources()
	if len(sources) > 0 {
		if s.sources == nil || s.sourceSink == nil || s.Probe == nil {
			return fmt.Errorf("external sources require an explicitly wired source runtime and fan-out sink")
		}
		if s.sourceWorkers < 1 || s.sourceWorkers > maxSourceWorkers {
			return fmt.Errorf("source concurrency must be 1..%d", maxSourceWorkers)
		}
		if e := s.sources.Validate(s.Config); e != nil {
			return e
		}
	}
	return nil
}

// readyWork reuses the caller's buffer, preserving topology order on ties.
// Work already running or blocked on its route is reconsidered on completion.
// A zero deadline means only completion or cancellation can make progress.
func readyWork(now time.Time, due []time.Time, active []bool, checks []model.Check, ready []int) ([]int, time.Time) {
	var next time.Time
	ready = ready[:0]
	for i, at := range due {
		if active[i] {
			continue
		}
		if checks != nil && checks[i].MaintenanceUntil.After(at) {
			at = checks[i].MaintenanceUntil
		}
		if !now.Before(at) {
			ready = append(ready, i)
		} else if next.IsZero() || at.Before(next) {
			next = at
		}
	}
	slices.SortStableFunc(ready, func(a, b int) int { return due[a].Compare(due[b]) })
	return ready, next
}

func nextDispatch(checks, sources time.Time) time.Time {
	if checks.IsZero() || !sources.IsZero() && sources.Before(checks) {
		return sources
	}
	return checks
}

// Run is single-owner; do not call Run and Once concurrently on one scheduler.
func (s *Scheduler) Run(parent context.Context) error {
	ctx, cancel := context.WithCancel(parent)
	defer cancel()
	sources, bySource := s.localSources()
	if err := s.ValidateExecution(); err != nil {
		return err
	}
	checks := s.checks()
	// One check can occupy at most one worker. Observers that collect
	// only external sources do not need a native pool.
	nativeWorkers := min(s.Workers, len(checks))
	jobs := make(chan int)
	done := make(chan completed, nativeWorkers)
	var wg sync.WaitGroup
	for range nativeWorkers {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for {
				select {
				case <-ctx.Done():
					return
				case n, ok := <-jobs:
					if !ok {
						return
					}
					v := s.Probe(ctx, s.Config, checks[n])
					select {
					case done <- completed{n, v}:
					case <-ctx.Done():
						return
					}
				}
			}
		}()
	}
	var sourceJobs chan sourceJob
	var sourceDone chan sourceResult
	sourceIdle := 0
	sourceDue := make([]time.Time, len(sources))
	sourceActive := make([]bool, len(sources))
	sourceFailures := make([]int, len(sources))
	if len(sources) > 0 {
		sourceJobs = make(chan sourceJob)
		sourceIdle = min(s.sourceWorkers, len(sources))
		sourceDone = make(chan sourceResult, sourceIdle)
		start := time.Now()
		if s.sourceTiming == nil {
			s.sourceTiming = make(map[string]sourceTiming)
		}
		for i := range sourceDue {
			if previous := s.sourceTiming[sources[i].ID]; !previous.due.IsZero() {
				sourceDue[i], sourceFailures[i] = previous.due, previous.failures
				continue
			}
			sourceDue[i] = s.initialDue(start, sources[i].IntervalSeconds)
			var first time.Time
			for j, x := range bySource[sources[i].ID] {
				if j == 0 || x.MaintenanceUntil.Before(first) {
					first = x.MaintenanceUntil
				}
			}
			if first.After(sourceDue[i]) {
				sourceDue[i] = first
			}
			s.sourceTiming[sources[i].ID] = sourceTiming{due: sourceDue[i]}
		}
		for range sourceIdle {
			wg.Add(1)
			go func() {
				defer wg.Done()
				for {
					select {
					case <-ctx.Done():
						return
					case job, ok := <-sourceJobs:
						if !ok {
							return
						}
						src := sources[job.index]
						observations, failed := s.collectSource(ctx, src, bySource[src.ID])
						select {
						case sourceDone <- sourceResult{index: job.index, observations: observations, failed: failed}:
						case <-ctx.Done():
							return
						}
					}
				}
			}()
		}
	}
	defer func() { cancel(); wg.Wait() }()
	due := make([]time.Time, len(checks))
	active := make([]bool, len(checks))
	type routeTarget struct{ Target, Path, BindIP, ResolveIP string }
	busy := map[routeTarget]bool{}
	keys := make([]routeTarget, len(checks))
	ready := make([]int, 0, len(checks))
	now := time.Now()
	if s.next == nil {
		s.next = make(map[string]time.Time, len(checks))
	}
	for i, x := range checks {
		keys[i] = routeTarget{config.Target(s.Config, x), x.Path, x.BindIP, x.ResolveIP}
		due[i] = s.next[x.ID]
		if due[i].IsZero() {
			due[i] = s.initialDue(now, x.IntervalSeconds)
			s.next[x.ID] = due[i]
		}
	}
	idle := nativeWorkers
	// Dispatch the longest overdue checks first. A busy route wakes its
	// waiters when the current probe finishes, without a polling loop.
	hand := func(now time.Time) time.Time {
		if idle == 0 {
			return time.Time{}
		}
		var next time.Time
		ready, next = readyWork(now, due, active, checks, ready)
		for _, i := range ready {
			if busy[keys[i]] {
				continue
			}
			select {
			case jobs <- i:
			case <-ctx.Done():
				return time.Time{}
			}
			idle--
			active[i] = true
			busy[keys[i]] = true
			if idle == 0 {
				return time.Time{}
			}
		}
		return next
	}
	sourceReady := make([]int, 0, len(sources))
	handSources := func(now time.Time) time.Time {
		if sourceIdle == 0 {
			return time.Time{}
		}
		var next time.Time
		sourceReady, next = readyWork(now, sourceDue, sourceActive, nil, sourceReady)
		for _, i := range sourceReady {
			select {
			case sourceJobs <- sourceJob{index: i}:
			case <-ctx.Done():
				return time.Time{}
			}
			sourceIdle--
			sourceActive[i] = true
			if sourceIdle == 0 {
				return time.Time{}
			}
		}
		return next
	}
	if ctx.Err() != nil {
		return nil
	}
	nextCheck, nextSource := hand(time.Now()), handSources(time.Now())
	var timer *time.Timer
	var armed time.Time
	defer func() {
		if timer != nil {
			timer.Stop()
		}
	}()
	for {
		// Keep the previous 100 ms batching resolution for dense schedules,
		// but leave the timer disarmed when both pools await completions.
		next := nextDispatch(nextCheck, nextSource)
		if !next.Equal(armed) {
			if next.IsZero() {
				timer.Stop()
			} else {
				delay := max(time.Until(next), 100*time.Millisecond)
				if timer == nil {
					timer = time.NewTimer(delay)
				} else {
					timer.Reset(delay)
				}
			}
			armed = next
		}
		var wake <-chan time.Time
		if !armed.IsZero() {
			wake = timer.C
		}
		select {
		case <-ctx.Done():
			return nil
		case r := <-done:
			idle++
			active[r.index] = false
			delete(busy, keys[r.index])
			if ctx.Err() != nil {
				return nil
			}
			if e := s.Sink(s.stamp(r.observation)); e != nil {
				return e
			}
			interval := time.Duration(checks[r.index].IntervalSeconds) * time.Second
			due[r.index] = time.Now().Add(interval + time.Duration(float64(interval)*(rand.Float64()-.5)*.1))
			s.next[checks[r.index].ID] = due[r.index]
			nextCheck = hand(time.Now())
		case r := <-sourceDone:
			sourceIdle++
			sourceActive[r.index] = false
			if ctx.Err() != nil {
				return nil
			}
			source := sources[r.index]
			if e := s.sendFanout(r.observations); e != nil {
				return e
			}
			delay := time.Duration(source.IntervalSeconds) * time.Second
			if r.failed {
				sourceFailures[r.index]++
				delay = sourceBackoff(delay, sourceFailures[r.index])
			} else {
				sourceFailures[r.index] = 0
				delay = jitter(delay)
			}
			sourceDue[r.index] = time.Now().Add(delay)
			s.sourceTiming[source.ID] = sourceTiming{sourceDue[r.index], sourceFailures[r.index]}
			nextSource = handSources(time.Now())
		case <-wake:
			armed = time.Time{}
			now := time.Now()
			if !nextCheck.IsZero() && !now.Before(nextCheck) {
				nextCheck = hand(now)
			}
			if !nextSource.IsZero() && !now.Before(nextSource) {
				nextSource = handSources(now)
			}
		}
	}
}
func (s *Scheduler) Once(ctx context.Context) error {
	sources, bySource := s.localSources()
	if len(sources) > 0 {
		if err := s.ValidateExecution(); err != nil {
			return err
		}
		for _, src := range sources {
			if ctx.Err() != nil {
				return ctx.Err()
			}
			observations, _ := s.collectSource(ctx, src, bySource[src.ID])
			if ctx.Err() != nil {
				return ctx.Err()
			}
			if e := s.sendFanout(observations); e != nil {
				return e
			}
		}
	}
	for _, x := range s.checks() {
		if x.InMaintenance(time.Now()) {
			continue
		}
		if ctx.Err() != nil {
			return ctx.Err()
		}
		v := s.Probe(ctx, s.Config, x)
		if ctx.Err() != nil {
			return ctx.Err()
		}
		if e := s.Sink(s.stamp(v)); e != nil {
			return e
		}
	}
	return nil
}
