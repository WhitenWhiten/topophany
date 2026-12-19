package app

import (
	"context"
	"errors"
	"fmt"
	"io"
	"log"
	"net"
	"net/http"
	"net/netip"
	"path/filepath"
	"strings"
	"sync"
	"time"

	"github.com/WhitenWhiten/topophany/internal/alert"
	"github.com/WhitenWhiten/topophany/internal/api"
	"github.com/WhitenWhiten/topophany/internal/config"
	"github.com/WhitenWhiten/topophany/internal/ioaccount"
	"github.com/WhitenWhiten/topophany/internal/ledger"
	"github.com/WhitenWhiten/topophany/internal/logging"
	"github.com/WhitenWhiten/topophany/internal/management"
	"github.com/WhitenWhiten/topophany/internal/model"
	"github.com/WhitenWhiten/topophany/internal/monitor"
	"github.com/WhitenWhiten/topophany/internal/rollup"
	"github.com/WhitenWhiten/topophany/internal/runner"
	"github.com/WhitenWhiten/topophany/internal/store"
	"github.com/WhitenWhiten/topophany/internal/update"
)

func (a *App) serve(parent context.Context, args []string) (retErr error) {
	f := a.flags("serve")
	panelFlags := addMonitorFlags(f)
	logs := addLogFlags(f)
	memory := addMemoryFlags(f)
	managementPath := f.String("management-policy", "", "local default-off management acceptance policy")
	controlPath := f.String("control-plane-policy", "", "local default-off controller policy")
	path := f.String("config", defaultTopologyPath(), "reviewed local topology JSON")
	authPath := f.String("auth", "auth.json", "0600 collector token-hash configuration")
	alertsPath := f.String("alerts", "", "0600 webhook configuration; no alerts when empty")
	dir := f.String("data", "./collector-data", "exclusive local journal directory")
	backupDir := f.String("backup-dir", "", "write live collector backups to this directory")
	backupEvery := f.Duration("backup-every", 24*time.Hour, "live backup interval (at least 1m)")
	listen := f.String("listen", "127.0.0.1:7447", "collector listen address")
	trustedProxy := f.String("trusted-proxy", "", "comma-separated reverse proxy socket IPs for a larger pending quota")
	proxyPending := f.Int("proxy-pending", 64, "pending connections per configured proxy IP (16..64)")
	webOrigin := f.String("web-origin", "", "exact origin allowed to read viewer APIs in a browser (disabled by default)")
	metrics := f.Bool("metrics", false, "expose aggregate collector metrics at /metrics")
	exposeIngress := f.Bool("expose-ingress-sources", false, "include raw TLS handshake source addresses in viewer snapshots (privacy-sensitive)")
	instance := f.String("instance", "collector", "visible collector instance ID")
	observer := f.String("observer", "", "optional local observer ID; otherwise collect only")
	workers := f.Int("concurrency", 4, "bounded local probe concurrency (1..32)")
	cert := f.String("tls-cert", "", "PEM server certificate")
	key := f.String("tls-key", "", "PEM server private key")
	tlsRoot := f.String("tls-file-root", "", "allow TLS file symlinks confined to this directory")
	insecure := f.Bool("allow-insecure", false, "explicitly allow plaintext non-loopback HTTP (unsafe without a secure tunnel)")
	retention := f.Duration("retention", 24*time.Hour, "raw history/receipt retention and maximum accepted sample age")
	stateBytes := f.Int64("state-bytes", 128<<20, "bounded state budget, at most 128 MiB")
	checkpointBytes := f.Int64("checkpoint-bytes", 16<<20, "minimum journal bytes before checkpoint (1 KiB..128 MiB)")
	maxJournalBytes := f.Int64("max-journal-bytes", 128<<20, "adaptive checkpoint ceiling (checkpoint-bytes..128 MiB)")
	maxReceipts := f.Int("max-receipts", 500000, "maximum deduplication receipts")
	maxHistory := f.Int("max-history", 20000, "maximum retained raw history rows; per-check state tails retained separately")
	rollupBytes := f.Int64("rollup-bytes", 32<<20, "hard cap on long-term rollups, in encoded bytes (64 KiB..64 MiB)")
	if e := parsed(f, args); e != nil {
		return e
	}
	if *backupDir != "" && *backupEvery < time.Minute {
		return errors.New("backup-every must be at least one minute")
	}
	proxies, e := collectorProxies(*trustedProxy)
	if e != nil {
		return e
	}
	if *proxyPending < 16 || *proxyPending > 64 {
		return errors.New("proxy-pending must be 16..64")
	}
	stopMemory, e := memory.apply()
	if e != nil {
		return e
	}
	defer stopMemory()
	if e := api.ValidateWebOrigin(*webOrigin); e != nil {
		return e
	}
	finishLog, logErr := a.serviceLog(logs)
	if logErr != nil {
		return logErr
	}
	defer func() { finishLog(retErr) }()
	if !config.ID(*instance) {
		return errors.New("invalid instance ID")
	}
	if (*cert == "") != (*key == "") {
		return errors.New("both tls-cert and tls-key required")
	}
	tc, reloadTLS, e := serverTLS(*cert, *key, *tlsRoot)
	if e != nil {
		return e
	}
	host, _, e := net.SplitHostPort(*listen)
	if e != nil {
		return errors.New("listen must be host:port")
	}
	ip := net.ParseIP(host)
	if tc == nil && !*insecure && (ip == nil || !ip.IsLoopback()) {
		return errors.New("non-loopback collectors require TLS, or explicit --allow-insecure")
	}
	if *retention < time.Minute || *retention > 30*24*time.Hour {
		return errors.New("retention must be 1m..720h")
	}
	if *rollupBytes < rollup.MinLimit || *rollupBytes > rollup.MaxLimit {
		return errors.New("rollup-bytes must be 64 KiB..64 MiB")
	}
	c, e := config.Load(*path)
	if e != nil {
		return e
	}
	managementDir, e := filepath.Abs(*dir)
	if e != nil {
		return e
	}
	agent, c, e := management.NewAgent(*managementPath, managementDir, c, "collector", *observer, *workers)
	if e != nil {
		return e
	}
	defer agent.Close()
	var managedChanges <-chan management.ApplyRequest
	if agent != nil {
		agent.Update = update.HelperCall
		managedChanges = agent.Changes
	}
	panel, panelPath, e := panelFlags.load("collector", c.Project, "")
	if e != nil {
		return e
	}
	auth, e := api.LoadAuth(*authPath, c)
	if e != nil {
		return e
	}
	alerts, e := loadAlerts(*alertsPath, c)
	if e != nil {
		return e
	}
	storeOptions := store.Options{CheckpointBytes: *checkpointBytes, MaxJournalBytes: *maxJournalBytes, Observers: observerIDs(c), ObserverWeights: config.StorageWeights(c), MaxStateBytes: *stateBytes, MaxReceipts: *maxReceipts, Retention: *retention, MaxHistory: *maxHistory, RollupBytes: *rollupBytes}.WithTopology(c)
	st, e := store.Open(*dir, storeOptions)
	if e != nil {
		return e
	}
	defer st.Close()
	if agent != nil {
		agent.CollectorID = st.CollectorID()
	}
	book, e := ledger.Open(filepath.Join(*dir, "incidents.json"))
	if e != nil {
		return e
	}
	ctx, cancel := context.WithCancel(parent)
	var wg sync.WaitGroup
	defer func() { cancel(); wg.Wait() }()
	failures := make(chan error, 2)
	runtimeState := newRuntimePublisher(*dir, "collector", *observer, c, func(message string) { fmt.Fprintln(a.Err, message) })
	defer runtimeState.Close()
	backend := api.New(c, *instance, st, auth)
	backend.WebOrigin = *webOrigin
	backend.ExposeMetrics = *metrics
	backend.ExposeIngressSources = *exposeIngress
	backend.MaxSampleAge = *retention
	backend.Ledger = book
	ingress := api.NewIngressCounter(api.DefaultIngressWindow)
	backend.Ingress = ingress
	var notifier *alert.Notifier
	if *alertsPath != "" {
		notifier = &alert.Notifier{Project: c.Project, Instance: *instance, Path: filepath.Join(*dir, "alert-queue.json"), Log: func(format string, args ...any) { fmt.Fprintf(a.Err, format+"\n", args...) }}
		if e = notifier.Load(); e != nil {
			return e
		}
		notifier.Configure(alerts)
		backend.AlertHealth = notifier.Health
		defer notifier.Close()
	}
	var samples *monitor.SampleBook
	if panel != nil {
		samples = monitor.NewSampleBook(panel.Template)
	}
	stopPanel, e := a.attachMonitor(ctx, panel, panelPath, func(ctx context.Context) (monitor.Input, error) {
		s := backend.MonitorSnapshot(time.Now())
		in := monitor.Input{IO: ioaccount.Read(), Snapshot: s}
		in.Samples = samples.Fill(ctx, s, s.Revision, -1, func(_ context.Context, id string) ([]model.Observation, error) {
			return backend.MonitorHistory(id, monitor.CardSamples)
		})
		return in, nil
	}, *dir, *path, *authPath, *alertsPath, *cert, *key)
	if e != nil {
		return e
	}
	defer stopPanel()

	wg.Add(1)
	go func(settle time.Duration) {
		defer wg.Done()
		a.watch(ctx, backend, settle, notifier, runtimeState)
	}(ledger.Settle(c))
	wg.Go(func() { a.watchStorage(ctx, st, time.Minute) })
	wg.Go(func() {
		apply := func(stage string, req replicaRequest) (result historySyncResult, err error) {
			err = backend.WithHistoryConfig(func(current model.Config) error {
				var importErr error
				result, importErr = importReplica(ctx, stage, req, current, st, book, a.now().UTC(), *retention)
				return importErr
			})
			return result, err
		}
		tick := time.NewTicker(time.Second)
		defer tick.Stop()
		for {
			select {
			case <-ctx.Done():
				return
			case <-tick.C:
				if err := consumeReplica(ctx, *dir, apply); err != nil && ctx.Err() == nil {
					fmt.Fprintf(a.Err, "local replica sync: %v\n", err)
				}
			}
		}
	})
	if *backupDir != "" {
		var capture func() ([]byte, error)
		if notifier != nil {
			capture = notifier.BackupData
		}
		wg.Go(func() { a.runCollectorBackups(ctx, backend, capture, *backupDir, *dir, *backupEvery) })
	}
	// A handshake error is diagnostic. Do not make the connection goroutine
	// wait for a slow stderr, journald or rotating log file: forward through
	// a bounded queue and drop lines when the sink cannot keep up. The
	// counter has already recorded the failure before the line reaches here.
	ingressLog := make(chan string, 128)
	logIngress := func(line string) {
		select {
		case ingressLog <- line:
		default:
		}
	}
	backend.AuditDenial = func(status int, code string) {
		logIngress(fmt.Sprintf("collector auth denied status=%d code=%s at=%s", status, code, time.Now().UTC().Format(time.RFC3339Nano)))
	}
	go func() {
		for {
			select {
			case <-ctx.Done():
				return
			case line := <-ingressLog:
				fmt.Fprintln(a.Err, line)
			}
		}
	}()
	srv := &http.Server{Addr: *listen, Handler: backend.Handler(), TLSConfig: tc, ConnContext: api.ConnectionContext, ReadHeaderTimeout: 5 * time.Second, ReadTimeout: 15 * time.Second, WriteTimeout: 15 * time.Second, IdleTimeout: 60 * time.Second, MaxHeaderBytes: 16384,
		ErrorLog: log.New(io.Discard, "", 0),
		ConnState: func(conn net.Conn, state http.ConnState) {
			if kind := ingress.ConnectionState(conn, state); kind != "" {
				logIngress("collector ingress stage=tls code=" + kind)
			}
		}}
	// Local checks, if any, under a topology; reloads replace them.
	local := func(c model.Config) (*runner.Scheduler, error) {
		if *observer == "" {
			return nil, nil
		}
		revision := config.Revision(c)
		batch := func(vs []model.Observation) error {
			return st.Put(model.Batch{Schema: model.BatchSchema, Project: c.Project, Revision: revision, Observations: vs})
		}
		return prepareScheduler(c, *observer, *workers, batch, agent)
	}
	scheduler, e := local(c)
	if e != nil {
		return e
	}
	ln, e := net.Listen("tcp", *listen)
	if e != nil {
		return e
	}
	defer ln.Close()
	wg.Add(1)
	go func() {
		defer wg.Done()
		bounded := api.LimitListenerForProxies(ln, 128, proxies, *proxyPending)
		var e error
		if tc != nil {
			e = srv.ServeTLS(bounded, "", "")
		} else {
			e = srv.Serve(bounded)
		}
		if e != nil && !errors.Is(e, http.ErrServerClosed) {
			select {
			case failures <- e:
			default:
			}
		}
	}()
	managedPaused := false
	var running *probing
	if scheduler != nil {
		running = background(ctx, &wg, scheduler, failures)
	}
	hup, stopHup := a.hangups()
	defer stopHup()
	fmt.Fprintf(a.Err, "Topophany %s collector %s listening on %s; project=%s revision=%s\n", model.Version, *instance, ln.Addr(), c.Project, config.Revision(c)[:12])
	a.logMemory()
	if *insecure && *cert == "" {
		fmt.Fprintln(a.Err, "WARNING: plaintext HTTP explicitly enabled; use only inside a trusted encrypted tunnel")
	}
	// reload reads the topology, tokens and alerts again; on any error the
	// collector keeps what it runs.
	apply := func(next model.Config) error {
		if next.Project != c.Project || (*observer != "" && !declares(next, *observer)) {
			return fmt.Errorf("managed configuration identity mismatch")
		}
		auth, e := api.LoadAuth(*authPath, next)
		if e != nil {
			return fmt.Errorf("%s: %w", *authPath, e)
		}
		alerts, e := loadAlerts(*alertsPath, next)
		if e != nil {
			return e
		}
		scheduler, e := local(next)
		if e != nil {
			return e
		}
		if e := st.ValidateTopology(next); e != nil {
			return e
		}
		var previous *runner.Scheduler
		if running != nil {
			previous = running.Scheduler
		}
		running.stop()
		if e := backend.ReloadWith(next, auth, func() {
			if notifier != nil {
				notifier.Configure(alerts)
			}
		}); e != nil {
			if previous != nil {
				running = background(ctx, &wg, previous, failures)
			}
			return e
		}
		if scheduler != nil {
			scheduler.Continue(previous)
			running = background(ctx, &wg, scheduler, failures)
		}
		also := " and tokens"
		if notifier != nil {
			also = ", tokens and alerts"
		}
		fmt.Fprintf(a.Err, "reloaded topology revision %s → %s%s; %s\n", config.Revision(c)[:12], config.Revision(next)[:12], also, changes(c, next))
		managedPaused = false
		c = next
		runtimeState.Set(c)
		return nil
	}
	reload := func() error {
		if agent.Managed() || managedPaused || agent.Paused() || agent.Updating() {
			// The control plane owns topology. Auth and notification policy
			// still belong to the operator of this collector.
			auth, authErr := api.LoadAuth(*authPath, c)
			if authErr == nil {
				authErr = backend.Reload(c, auth)
			}
			alerts, alertErr := loadAlerts(*alertsPath, c)
			if alertErr == nil && notifier != nil {
				notifier.Configure(alerts)
			}
			return errors.Join(authErr, alertErr)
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
	if agent != nil {
		wg.Go(func() { agent.Run(ctx, func(code string) { fmt.Fprintln(a.Err, "management:", code) }) })
	}
	var control *management.Controller
	if *controlPath != "" {
		policy, err := management.LoadControllerPolicy(*controlPath)
		if err != nil {
			return err
		}
		if policy.Enabled {
			control, err = management.NewController(policy)
			if err != nil {
				return err
			}
			configureUpdateController(control)
			wg.Go(func() {
				defer control.Close()
				if err := management.ServeController(ctx, control); err != nil {
					select {
					case failures <- err:
					case <-ctx.Done():
					}
				}
			})
		}
	}
	var result error
	if a.serviceReady != nil {
		a.serviceReady()
	}
wait:
	for {
		select {
		case <-ctx.Done():
			break wait
		case result = <-failures:
			break wait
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
					if managedPaused && running != nil {
						running = background(ctx, &wg, running.Scheduler, failures)
					}
					managedPaused = false
				default:
					err = apply(request.Config)
				}
			}
			request.Done <- err
		case <-hup:
			if control != nil {
				a.reloadManagementPolicy(control, *controlPath)
			}
			if e := reloadTLS(); e != nil {
				fmt.Fprintf(a.Err, "TLS reload refused: %v\n", e)
			}
			if e := reload(); e != nil {
				fmt.Fprintf(a.Err, "reload refused; still serving revision %s: %v\n", config.Revision(c)[:12], e)
			}
		}
	}
	cancel()
	shutdown, cancelShutdown := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancelShutdown()
	if e = srv.Shutdown(shutdown); e != nil {
		_ = srv.Close()
	}
	return result
}

func collectorProxies(raw string) ([]netip.Addr, error) {
	if raw == "" {
		return nil, nil
	}
	if strings.Count(raw, ",") >= 16 {
		return nil, errors.New("trusted-proxy accepts up to 16 literal socket IPs")
	}
	var result []netip.Addr
	for value := range strings.SplitSeq(raw, ",") {
		ip, err := netip.ParseAddr(strings.TrimSpace(value))
		ip = ip.Unmap()
		if err != nil || ip.IsUnspecified() || ip.IsMulticast() || ip.IsLinkLocalUnicast() || ip.Zone() != "" {
			return nil, errors.New("trusted-proxy requires literal unicast socket IPs")
		}
		result = append(result, ip)
	}
	return result, nil
}

// loadAlerts reads a collector's alerts file, if it has one.
func loadAlerts(path string, c model.Config) (alert.Config, error) {
	if path == "" {
		return alert.Config{}, nil
	}
	a, e := alert.Load(path, c)
	if e != nil {
		return a, fmt.Errorf("%s: %w", path, e)
	}
	return a, nil
}

// watchStorage logs what a collector's store holds when it starts and then
// says, once each time it happens, when an observer's receipts are set to
// fill its share at the last hour's rate, and when they no longer are.
func (a *App) watchStorage(ctx context.Context, st *store.Store, every time.Duration) {
	fmt.Fprintln(a.Err, st.Usage())
	warned := map[string]bool{}
	tick := time.NewTicker(every)
	defer tick.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-tick.C:
		}
		a.logIO()
		for _, o := range st.Usage().Observers {
			name := o.Observer
			if name == "" {
				name = "all"
			}
			switch {
			case o.Fills && !warned[name]:
				fmt.Fprintf(a.Err, "storage: observer %s fills its share in about %s at the last hour's %d receipts, and its samples are refused from then; sample less often or shorten --retention\n", name, o.FullIn.Round(time.Minute), o.LastHour)
			case !o.Fills && warned[name]:
				fmt.Fprintf(a.Err, "storage: observer %s settles within its share again\n", name)
			}
			warned[name] = o.Fills
		}
	}
}

// watch keeps a collector's incident ledger until ctx ends, judging the
// evidence every two seconds, logging what opens and closes and, with a
// notifier, alerting on it. For settle after it starts, a record whose
// evidence lapsed stays open and no observer is called silent.
func (a *App) watch(ctx context.Context, backend *api.Server, settle time.Duration, notifier *alert.Notifier, runtimeStates ...*runtimePublisher) {
	started := time.Now()
	tick := time.NewTicker(2 * time.Second)
	defer tick.Stop()
	repeats := &logging.Repeater{Out: a.Err, Every: time.Minute}
	for {
		select {
		case <-ctx.Done():
			return
		case now := <-tick.C:
			for _, state := range runtimeStates {
				state.Tick(now)
			}
			settled := now.Sub(started) >= settle
			var changes []ledger.Change
			var e error
			if notifier == nil {
				changes, e = backend.ObserveLedger(now.UTC(), settled)
			} else {
				_, changes, e = backend.ObserveWith(now.UTC(), settled, func(snap model.Snapshot, changes []ledger.Change) {
					notifier.Observe(snap, changes, settled)
				})
			}
			for _, ch := range changes {
				fmt.Fprintln(a.Err, ch.Line())
			}
			code := ""
			if e != nil {
				code = "persist_failed"
			}
			repeats.Update("incident_ledger", backend.Instance, code, now)
		}
	}
}

func observerIDs(c model.Config) []string {
	ids := make([]string, 0, len(c.Observers))
	for _, o := range c.Observers {
		ids = append(ids, o.ID)
	}
	return ids
}
