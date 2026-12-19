package app

import (
	"context"
	"errors"
	"fmt"
	"path/filepath"
	"sync"
	"sync/atomic"
	"time"

	"github.com/WhitenWhiten/topophany/internal/client"
	"github.com/WhitenWhiten/topophany/internal/config"
	"github.com/WhitenWhiten/topophany/internal/ioaccount"
	"github.com/WhitenWhiten/topophany/internal/logging"
	"github.com/WhitenWhiten/topophany/internal/management"
	"github.com/WhitenWhiten/topophany/internal/model"
	"github.com/WhitenWhiten/topophany/internal/monitor"
	"github.com/WhitenWhiten/topophany/internal/outbox"
	"github.com/WhitenWhiten/topophany/internal/runner"
	"github.com/WhitenWhiten/topophany/internal/update"
)

func (a *App) worker(parent context.Context, args []string) (retErr error) {
	f := a.flags("worker")
	panelFlags := addMonitorFlags(f)
	logs := addLogFlags(f)
	memory := addMemoryFlags(f)
	managementPath := f.String("management-policy", "", "local default-off management policy")
	path := f.String("config", defaultTopologyPath(), "reviewed LOCAL topology; never downloaded as executable work")
	observer := f.String("observer", "", "this executor's observer identity")
	credPath := f.String("credentials", workerCredentialPath(), "0600 worker credential file")
	profileName := f.String("profile", defaultProfile(""), "credential profile (default active)")
	dir := f.String("data", "./worker-data", "exclusive durable outbox directory")
	budget := f.Int64("outbox-bytes", 32<<20, "hard budget for pending observations; quarantine has its own, at least as large")
	maxRecords := f.Int("outbox-records", 20000, "hard pending record limit (1..1000000); bounds the in-memory index")
	heartbeatInterval := f.Duration("heartbeat-interval", 15*time.Second, "idle heartbeat interval (1s..1m), capped at one third of observer stale_seconds")
	workers := f.Int("concurrency", 4, "bounded probe concurrency (1..32)")
	if e := parsed(f, args); e != nil {
		return e
	}
	if *heartbeatInterval < time.Second || *heartbeatInterval > time.Minute {
		return errors.New("heartbeat-interval must be 1s..1m")
	}
	stopMemory, e := memory.apply()
	if e != nil {
		return e
	}
	defer stopMemory()
	finishLog, logErr := a.serviceLog(logs)
	if logErr != nil {
		return logErr
	}
	defer func() { finishLog(retErr) }()
	c, e := config.Load(*path)
	if e != nil {
		return e
	}
	managementDir, e := filepath.Abs(*dir)
	if e != nil {
		return e
	}
	agent, c, e := management.NewAgent(*managementPath, managementDir, c, "worker", *observer, *workers)
	if e != nil {
		return e
	}
	defer agent.Close()
	var managedChanges <-chan management.ApplyRequest
	if agent != nil {
		agent.Update = update.HelperCall
		managedChanges = agent.Changes
	}
	panel, panelPath, e := panelFlags.load("worker", c.Project, *observer)
	if e != nil {
		return e
	}
	var localView *monitor.Local
	if panel != nil {
		localView = monitor.NewLocal(c, *observer)
	}
	creds, e := client.Load(*credPath)
	if e != nil {
		return e
	}
	name := *profileName
	if name == "" {
		name = creds.Active
	}
	p, ok := creds.Profiles[name]
	if !ok || p.Project != c.Project {
		return errors.New("worker credentials project/profile mismatch")
	}
	// Collapse reachable aliases. Unreachable collectors get independent queues
	// and must authenticate before their delivery loop sends any samples.
	resolved := p
	var notes []string
	needsIdentity := len(p.Servers) > 1 || agent != nil
	for _, ep := range p.Servers {
		needsIdentity = needsIdentity || len(ep.AlternateURLs) > 0 || ep.CollectorID != ""
	}
	if needsIdentity {
		identifyCtx, identifyCancel := context.WithTimeout(parent, 2*time.Second)
		resolved, notes, e = client.ResolveAvailableDeliveryTargets(identifyCtx, p)
		identifyCancel()
		if e != nil {
			return e
		}
	}
	for _, note := range notes {
		fmt.Fprintln(a.Err, note)
	}
	d, e := outbox.NewDelivery(resolved, config.Revision(c))
	if e != nil {
		return e
	}
	defer d.Close()
	if needsIdentity {
		d.VerifyObserver = *observer
	}
	q, e := outbox.OpenWithOptions(*dir, c.Project, outbox.Options{MaxBytes: *budget, MaxRecords: *maxRecords})
	if e != nil {
		return e
	}
	defer q.Close()
	if agent != nil {
		agent.Pending = q.ManagementDrainStats
		agent.Collectors = d.CollectorIDs
	}
	if e = d.ConsolidateAliases(q); e != nil {
		return e
	}
	ctx, cancel := context.WithCancel(parent)
	var wg sync.WaitGroup
	defer func() { cancel(); wg.Wait() }()
	stopPanel, e := a.attachMonitor(ctx, panel, panelPath, func(context.Context) (monitor.Input, error) {
		return monitor.Input{IO: ioaccount.Read(), Snapshot: localView.Snapshot(time.Now()), Delivery: d.Statuses()}, nil
	}, *dir, *path, *credPath)
	if e != nil {
		return e
	}
	defer stopPanel()
	// Reload can rotate credentials, but the durable recipient set is fixed.
	recipients := d.Recipients()
	// The checks under a topology; a reload replaces them.
	local := func(c model.Config) (*runner.Scheduler, error) {
		revision := config.Revision(c)
		batch := func(vs []model.Observation) error {
			if panel != nil {
				for _, v := range vs {
					localView.Record(v)
				}
			}
			err := q.Add(model.Batch{Schema: model.BatchSchema, Project: c.Project, Revision: revision, Observations: vs}, recipients)
			var degraded *outbox.DegradedError
			if errors.As(err, &degraded) {
				fmt.Fprintln(a.Err, degraded)
				return nil
			}
			return err
		}
		return prepareScheduler(c, *observer, *workers, batch, agent)
	}
	s, e := local(c)
	if e != nil {
		return e
	}
	d.SetHeartbeatInterval(idleHeartbeatInterval(c, *observer, *heartbeatInterval))
	failed := make(chan error, 1)
	running := background(ctx, &wg, s, failed)
	managedPaused := false
	contractsDigest := config.ObserverContracts(c, *observer)
	runtimeState := newRuntimePublisher(*dir, "worker", *observer, c, func(message string) { fmt.Fprintln(a.Err, message) })
	defer runtimeState.Close()
	hup, stopHup := a.hangups()
	defer stopHup()
	// reload reads the topology again; samples already queued keep the
	// contracts they were taken under, and collectors judge them by those.
	apply := func(next model.Config) error {
		if next.Project != c.Project || !declares(next, *observer) {
			return fmt.Errorf("managed configuration identity mismatch")
		}
		s, e := local(next)
		if e != nil {
			return e
		}
		running.stop()
		s.Continue(running.Scheduler)
		d.SetHeartbeatInterval(idleHeartbeatInterval(next, *observer, *heartbeatInterval))
		if localView != nil {
			localView.Reload(next)
		}
		running = background(ctx, &wg, s, failed)
		d.SetRevision(config.Revision(next))
		contractsDigest = config.ObserverContracts(next, *observer)
		fmt.Fprintf(a.Err, "reloaded topology revision %s → %s; %s\n", config.Revision(c)[:12], config.Revision(next)[:12], changes(c, next))
		managedPaused = false
		c = next
		runtimeState.Set(c)
		return nil
	}
	reload := func() error {
		if agent.Managed() || managedPaused || agent.Paused() || agent.Updating() {
			return nil
		}
		next, e := reloaded(*path, c, *observer)
		if e != nil {
			return e
		}
		if e = apply(next); e != nil {
			return e
		}
		if agent != nil {
			return agent.LocalReload(next)
		}
		return nil
	}
	reloadCredentials := func() error {
		latest, err := client.Load(*credPath)
		if err != nil {
			return err
		}
		next, ok := latest.Profiles[name]
		if !ok {
			return errors.New("worker credential profile is missing")
		}
		return d.ReloadCredentials(next)
	}
	if agent != nil {
		wg.Go(func() { agent.Run(ctx, func(code string) { fmt.Fprintln(a.Err, "management:", code) }) })
	}
	fmt.Fprintf(a.Err, "Topophany worker observer=%s project=%s revision=%s; %d collectors\n", *observer, c.Project, config.Revision(c)[:12], len(resolved.Servers))
	a.logMemory()
	// Each collector is delivered to from a loop of its own, so one that is
	// slow to answer delays no other. The heartbeat they send is the one
	// this loop last made, of the topology it runs now.
	var beat atomic.Pointer[model.Heartbeat]
	heartbeat := func() {
		runtimeState.Tick(time.Now())
		beat.Store(&model.Heartbeat{Observer: *observer, Boot: running.Boot, SampledAt: time.Now().UTC(), Contracts: contractsDigest})
	}
	heartbeat()
	repeats := &logging.Repeater{Out: a.Err, Every: time.Minute}
	wg.Go(func() {
		d.Run(ctx, q, 2*time.Second, beat.Load, func(r outbox.Result) {
			code := r.Code
			if code == "" && r.Error != "" {
				code = "delivery_retry"
			}
			if r.Error == "" && r.Diagnostic.RetryOutcome == "recovered" {
				repeats.RetryRecovered("delivery", r.Recipient, r.Diagnostic, time.Now())
			} else {
				repeats.UpdateDiagnostic("delivery", r.Recipient, code, r.Diagnostic, time.Now())
			}
		})
	})
	ioTick := time.NewTicker(time.Minute)
	defer ioTick.Stop()
	tick := time.NewTicker(time.Second)
	defer tick.Stop()
	if a.serviceReady != nil {
		a.serviceReady()
	}
	for {
		select {
		case <-ctx.Done():
			return nil
		case e := <-failed:
			return e
		case request := <-managedChanges:
			err := request.Context.Err()
			if err == nil && request.Check != nil {
				err = request.Check()
			}
			if err == nil {
				switch request.Operation {
				case "pause":
					running.stop()
					managedPaused = true
				case "resume":
					if managedPaused {
						running = background(ctx, &wg, running.Scheduler, failed)
						managedPaused = false
					}
				default:
					err = apply(request.Config)
				}
			}
			request.Done <- err
			heartbeat()
		case <-hup:
			if e := reloadCredentials(); e != nil {
				fmt.Fprintf(a.Err, "worker credential reload refused: %v\n", e)
			} else {
				fmt.Fprintln(a.Err, "worker credentials reloaded")
			}
			if e := reload(); e != nil {
				fmt.Fprintf(a.Err, "reload refused; still running revision %s: %v\n", config.Revision(c)[:12], e)
			}
			heartbeat()
		case <-ioTick.C:
			a.logIO()
		case <-tick.C:
			heartbeat()
		}
	}
}

// Preserve at least three opportunities to report liveness per stale window.
// Delivery still wakes every two seconds to send new samples promptly.
func idleHeartbeatInterval(c model.Config, observer string, requested time.Duration) time.Duration {
	for _, o := range c.Observers {
		if o.ID == observer {
			return min(requested, time.Duration(o.StaleSeconds)*time.Second/3)
		}
	}
	return requested
}
