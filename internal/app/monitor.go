package app

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"os"
	"path/filepath"
	"time"

	"github.com/WhitenWhiten/topophany/internal/client"
	"github.com/WhitenWhiten/topophany/internal/direct"
	"github.com/WhitenWhiten/topophany/internal/model"
	"github.com/WhitenWhiten/topophany/internal/monitor"
	"github.com/WhitenWhiten/topophany/internal/secure"
)

func (a *App) monitor(ctx context.Context, args []string) error {
	if len(args) > 0 && args[0] == "stream" {
		return a.monitorStream(ctx, args[1:])
	}
	if len(args) > 0 && (args[0] == "list" || args[0] == "remove") {
		return a.monitorRegistry(args[0], args[1:])
	}
	if len(args) == 0 || len(args) == 1 && (args[0] == "--help" || args[0] == "help" || args[0] == "-h") {
		_, e := fmt.Fprintln(a.Out, localizedSyntax("topo monitor configure|run|show|path|preview|export|remove NAME [--monitor-dir DIR]\ntopo monitor list [--monitor-dir DIR]\ntopo monitor metrics\ntopo monitor stream [--capabilities | --profiles [--credentials PATH]]\nStream accepts requests on stdin and writes frames on stdout; client, direct or credential-free preview.\nConfigure imports a template; run starts a client or direct panel; preview reads the current output. Changes apply after restart."))
		return e
	}
	if len(args) == 1 && args[0] == "metrics" {
		return printJSON(a.Out, monitor.Catalog())
	}
	if len(args) < 2 {
		return errors.New("usage: topo monitor configure|run|show|path|preview|export NAME [options]; topo monitor metrics")
	}
	action, name := args[0], args[1]
	options := args[2:]
	if helpFlag(name) {
		name, options = "", args[1:]
	}
	if action == "configure" {
		return a.configureMonitor(name, options)
	}
	f := a.flags("monitor " + action + " NAME")
	root := f.String("monitor-dir", "", "explicit monitor configuration root (also for service accounts)")
	directRoot := f.String("direct-root", "", "absolute private direct configuration root")
	if e := parsed(f, options); e != nil {
		return e
	}
	path, e := monitor.ConfigPath(*root, name)
	if e != nil {
		return e
	}
	c, e := monitor.Load(path)
	if e != nil {
		return e
	}
	switch action {
	case "path":
		_, e = fmt.Fprintln(a.Out, c.Output)
		return e
	case "export":
		return printJSON(a.Out, c.Template)
	case "show", "preview":
		var p monitor.Panel
		b, e := secure.ReadBounded(c.Output, 1<<20)
		state := "unavailable"
		if e == nil {
			e = secure.DecodeBytes(b, &p, 1<<20)
		}
		if e == nil && p.Name == c.Name {
			p = monitor.Current(p, a.now())
			state = p.Lifecycle
		} else {
			p = monitor.Build(c, monitor.Input{Unavailable: true}, a.now())
		}
		if action == "preview" {
			p.Lifecycle = state
			return printJSON(a.Out, p)
		}
		runningRevision := ""
		if state == "running" {
			runningRevision = p.ConfigRevision
		}
		return printJSON(a.Out, struct {
			Config          monitor.Config `json:"config"`
			ConfigPath      string         `json:"config_path"`
			RunningRevision string         `json:"running_revision"`
			State           string         `json:"state"`
			RequiresRestart bool           `json:"requires_restart"`
		}{c, path, runningRevision, state, state == "running" && p.ConfigRevision != c.Revision})
	case "run":
		if c.Source != "client" && c.Source != "direct" {
			return errors.New("monitor run requires source client or direct; attach collector/worker panels to their process")
		}
		if !c.Enabled {
			return errors.New("monitor disabled; enable it before starting")
		}
		if c.Source == "direct" {
			if *directRoot != "" {
				c.DirectRoot = *directRoot
			}
			return a.runDirectMonitor(ctx, c, path)
		}
		cl, e := monitorClient(c)
		if e != nil {
			return e
		}
		defer cl.Close()
		out, e := monitor.OpenOutput(c.Output, c.Name, filepath.Dir(path), c.Credentials)
		if e != nil {
			return e
		}
		defer out.Close()
		samples := monitor.NewSampleBook(c.Template)
		monitor.Run(ctx, c, func(ctx context.Context) (monitor.Input, error) {
			s, server, e := cl.Snapshot(ctx, c.Observer)
			in := monitor.Input{Snapshot: s}
			if e == nil {
				in.Samples = samples.Fill(ctx, s, server+" "+s.Revision, monitor.HistoryReads, func(ctx context.Context, id string) ([]model.Observation, error) {
					h, _, err := cl.HistoryAt(ctx, client.SnapshotHistory(s, server, id), monitor.CardSamples)
					return h.Entries, err
				})
			}
			return in, e
		}, out, nil, func(s string) { fmt.Fprintln(a.Err, s) })
		return nil
	default:
		return errors.New("unknown monitor command")
	}
}
func monitorClient(c monitor.Config) (*client.Client, error) {
	creds, e := client.Load(c.Credentials)
	if e != nil {
		return nil, e
	}
	p, ok := creds.Profiles[c.Profile]
	if !ok {
		return nil, errors.New("monitor credential profile not found")
	}
	if c.Project != "" && p.Project != c.Project {
		return nil, errors.New("monitor profile project changed; reconfigure explicitly")
	}
	return client.New(p)
}

func (a *App) configureMonitor(name string, args []string) error {
	f := a.flags("monitor configure")
	root := f.String("monitor-dir", "", "explicit monitor configuration root")
	template := f.String("template", "", "template JSON to import; - reads stdin")
	source := f.String("source", "client", "client, direct, collector or worker")
	directRoot := f.String("direct-root", "", "absolute private direct configuration root")
	credentials := f.String("credentials", "", "saved client credential file")
	profile := f.String("profile", "", "saved client profile (resolved once at configuration)")
	project := f.String("project", "", "expected project")
	observer := f.String("observer", "", "client view or worker observer")
	output := f.String("output", "", "absolute or relative output JSON path")
	interval := f.Duration("interval", 5*time.Second, "display interval (1s..1h); freshness changes and 10s publisher renewal may write sooner")
	enabled := f.Bool("enabled", true, "enable subsequent starts; changes require restart")
	if e := parsed(f, args); e != nil {
		return e
	}
	path, e := monitor.ConfigPath(*root, name)
	if e != nil {
		return e
	}
	if e = secure.MkdirAll(filepath.Dir(path), 0700); e != nil {
		return e
	}
	unlock, e := secure.Lock(filepath.Join(filepath.Dir(path), "configure.lock"))
	if e != nil {
		return e
	}
	defer unlock()
	c, e := monitor.Load(path)
	fresh := errors.Is(e, os.ErrNotExist)
	if e != nil && !fresh {
		return e
	}
	if fresh {
		c = monitor.Config{Schema: 1, Name: name, Enabled: true, Source: "client", Interval: "5s"}
		c.Output, e = monitor.OutputPath(name)
		if e != nil {
			return e
		}
		c.Credentials, e = client.DefaultPath()
		if e != nil {
			return e
		}
	}
	set := map[string]bool{}
	f.Visit(func(v *flag.Flag) { set[v.Name] = true })
	if set["direct-root"] {
		c.DirectRoot = *directRoot
	}
	if set["source"] {
		c.Source = *source
	}
	if set["interval"] {
		c.Interval = interval.String()
	}
	if set["enabled"] {
		c.Enabled = *enabled
	}
	if set["credentials"] {
		c.Credentials, e = filepath.Abs(*credentials)
		if e != nil {
			return e
		}
	}
	if set["profile"] {
		c.Profile = *profile
	}
	if set["project"] {
		c.Project = *project
	}
	if set["observer"] {
		c.Observer = *observer
	}
	if set["output"] {
		c.Output = *output
	}
	if *template != "" {
		if *template == "-" {
			e = secure.Decode(a.In, &c.Template, monitor.MaxConfigBytes)
		} else {
			b, err := secure.ReadBounded(*template, monitor.MaxConfigBytes)
			if err != nil {
				return err
			}
			e = secure.DecodeBytes(b, &c.Template, monitor.MaxConfigBytes)
		}
		if e != nil {
			return e
		}
	} else if fresh && c.Source == "direct" {
		c.Template = monitor.DefaultDirectTemplate()
	} else if fresh {
		return errors.New("first configuration requires --template FILE or --template -")
	}
	if c.Source == "client" {
		c.Credentials, e = filepath.Abs(c.Credentials)
		if e != nil {
			return e
		}
		creds, err := client.Load(c.Credentials)
		if err != nil && !errors.Is(err, os.ErrNotExist) {
			return err
		}
		if c.Profile == "" {
			c.Profile = creds.Active
			if c.Profile == "" {
				c.Profile = "default"
			}
		}
		if p, ok := creds.Profiles[c.Profile]; ok {
			if c.Project == "" || set["profile"] || set["credentials"] {
				if !set["project"] {
					c.Project = p.Project
				}
			}
			if c.Project != p.Project {
				return errors.New("monitor profile project mismatch")
			}
		}
	} else if c.Source == "direct" {
		if set["credentials"] && *credentials != "" {
			return errors.New("direct monitor does not accept client credentials")
		}
		c.Credentials = ""
		st, err := direct.NewStore(c.DirectRoot)
		if err != nil {
			return err
		}
		p, err := st.Load(c.Profile)
		if err != nil {
			return err
		}
		if c.Project != "" && set["project"] && c.Project != p.Project {
			return errors.New("direct monitor profile project mismatch")
		}
		c.Project = p.Project
	} else {
		c.Credentials = ""
		c.Profile = ""
		c.DirectRoot = ""
	}
	protectedRoot := ""
	if c.Source == "direct" {
		st, err := direct.NewStore(c.DirectRoot)
		if err != nil {
			return err
		}
		protectedRoot = st.Root
	}
	c.Output, e = monitor.PrepareOutput(c.Output, c.Name, filepath.Dir(path), c.Credentials, protectedRoot)
	if e != nil {
		return e
	}
	if e = c.Validate(); e != nil {
		return e
	}
	// Lock before creating a new output. Existing output belongs to its running
	// writer and is never reset by a configuration update.
	var out *monitor.Output
	if _, e = os.Lstat(c.Output); errors.Is(e, os.ErrNotExist) {
		out, e = monitor.OpenOutput(c.Output, c.Name, filepath.Dir(path), c.Credentials, protectedRoot)
		if e != nil {
			return e
		}
		defer out.Close()
	} else if e != nil {
		return e
	}
	c, e = monitor.Save(path, c)
	if e != nil {
		return e
	}
	if out != nil {
		p := monitor.Build(c, monitor.Input{Unavailable: true}, a.now())
		p.Lifecycle = "not_started"
		if e = out.Write(p, c.Every(), true); e != nil {
			return fmt.Errorf("configuration saved, initial output unavailable: %w", e)
		}
	}
	return printJSON(a.Out, struct {
		ConfigPath string `json:"config_path"`
		Template   string `json:"template"`
		Output     string `json:"output"`
		Interval   string `json:"interval"`
		State      string `json:"state"`
	}{path, "embedded; topo monitor export " + name, c.Output, c.Interval, "saved; restart required for running instances"})
}

func (a *App) runDirectMonitor(ctx context.Context, c monitor.Config, path string) error {
	st, e := direct.NewStore(c.DirectRoot)
	if e != nil {
		return e
	}
	p, e := st.Load(c.Profile)
	if e != nil {
		return e
	}
	if c.Project != "" && c.Project != p.Project {
		return errors.New("direct monitor profile project changed")
	}
	if c.Observer != "" && c.Observer != direct.Observer {
		return errors.New("unknown direct observer")
	}
	s, e := direct.NewSession(ctx, st, p, direct.Options{Now: a.now})
	if e != nil {
		return e
	}
	defer s.Close()
	out, e := monitor.OpenOutput(c.Output, c.Name, filepath.Dir(path), st.Root)
	if e != nil {
		return e
	}
	defer out.Close()
	fetch := func(ctx context.Context) (monitor.Input, error) {
		if e := ctx.Err(); e != nil {
			return monitor.Input{}, e
		}
		snap, e := s.Snapshot(c.Observer, a.now())
		return monitor.Input{Snapshot: snap}, e
	}
	initial := monitor.Input{Snapshot: direct.LoadingSnapshot(p, c.Observer, a.now())}
	monitor.RunClock(ctx, c, fetch, out, nil, func(s string) { fmt.Fprintln(a.Err, s) }, a.now, initial)
	return nil
}
