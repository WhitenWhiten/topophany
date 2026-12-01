package app

import (
	"context"
	"errors"
	"slices"
	"strings"
	"time"

	"github.com/WhitenWhiten/topophany/internal/client"
	"github.com/WhitenWhiten/topophany/internal/config"
	"github.com/WhitenWhiten/topophany/internal/local"
	"github.com/WhitenWhiten/topophany/internal/model"
	"github.com/WhitenWhiten/topophany/internal/tui"
)

func openLocal(ctx context.Context, root, observer string) (*local.Session, error) {
	if observer != "" && observer != local.Observer {
		return nil, errors.New("unknown local observer")
	}
	st, err := local.NewStore(root)
	if err != nil {
		return nil, err
	}
	p, secrets, err := st.Snapshot(ctx, "")
	if err != nil {
		return nil, err
	}
	return local.NewSession(ctx, p, secrets)
}

func waitLocal(ctx context.Context, s *local.Session, timeout time.Duration) {
	wait, cancel := context.WithTimeout(ctx, timeout)
	defer cancel()
	s.Wait(wait)
}

func (a *App) localReader(s *local.Session) reader {
	return reader{
		snapshot: func(ctx context.Context, _ string) (model.Snapshot, string, error) {
			if err := ctx.Err(); err != nil {
				return model.Snapshot{}, "", err
			}
			return s.Snapshot(a.now()), "local", nil
		},
		history: func(ctx context.Context, check string, limit int) (client.History, string, error) {
			if err := ctx.Err(); err != nil {
				return client.History{}, "", err
			}
			snap := s.Snapshot(a.now())
			for _, x := range snap.Checks {
				if x.ID == check {
					entries := s.Samples(check)
					entries = entries[max(0, len(entries)-limit):]
					slices.Reverse(entries)
					return client.History{Project: snap.Project, Revision: snap.Revision, Check: check, Contract: x.Contract, Entries: entries}, "local", nil
				}
			}
			return client.History{}, "", errors.New("unknown local check")
		},
		rollups: func(context.Context, string, string, string) (client.Rollups, string, error) {
			return client.Rollups{}, "", errors.New("local checks keep samples only for the current session")
		},
	}
}

func (a *App) viewLocal(ctx context.Context, mode directFlags, observer string, jsonOut, noColor bool, device string, panel monitorFlags, preference *preferenceFlags) error {
	if *panel.name != "" {
		return errors.New("local checks open directly in the terminal viewer")
	}
	s, err := openLocal(ctx, *mode.localRoot, observer)
	if err != nil {
		return err
	}
	defer s.Close()
	if jsonOut {
		waitLocal(ctx, s, *mode.wait)
		return printJSON(a.Out, s.Snapshot(a.now()))
	}
	if a.TerminalIn == nil || a.TerminalOut == nil {
		return errors.New("interactive terminal unavailable; use --json")
	}
	startup, err := preference.startup()
	if err != nil {
		return err
	}
	startup, err = withDevice(startup, device)
	if err != nil {
		return err
	}
	return tui.RunWithFetch(ctx, a.localReader(s).snapshot, observer, noColor, a.TerminalIn, a.TerminalOut, startup)
}

func (a *App) editLocalChecks(ctx context.Context, cmd string, args []string) error {
	f := a.flags("local " + cmd)
	root := f.String("local-root", "", "absolute private local check configuration root")
	var x local.Check
	var dns model.DNSOptions
	var peer, device string
	if cmd == "add" {
		f.StringVar(&x.ID, "id", "", "optional new check ID")
		f.StringVar(&x.Name, "name", "", "check display name")
		f.StringVar(&x.Adapter, "kind", "http", "probe type: http, tcp, tls, icmp, host, dns, tailscale, wireguard or cloudflared")
		f.IntVar(&x.Interval, "interval", 30, "check interval in seconds")
		f.IntVar(&x.Timeout, "timeout", 5, "timeout in seconds")
		f.IntVar(&x.ExpectedStatus, "status", 0, "expected HTTP status")
		f.StringVar(&dns.Name, "dns-name", "", "record name for a DNS check")
		f.StringVar(&dns.Type, "dns-type", "", "DNS record type (defaults to A)")
		f.StringVar(&dns.Transport, "dns-transport", "", "udp, tcp, dot or doh")
		f.StringVar(&peer, "peer", "", "peer name for Tailscale or public key for WireGuard")
		f.StringVar(&device, "interface", "", "WireGuard interface")
		f.StringVar(&x.CAFile, "ca-file", "", "absolute path to a private CA for a TLS check")
	}
	pos, err := parseMixed(f, args)
	if err != nil {
		return err
	}
	s, err := local.NewStore(*root)
	if err != nil {
		return err
	}
	ctx, cancel := context.WithTimeout(ctx, 30*time.Second)
	defer cancel()
	p, err := s.Load(ctx)
	if err != nil {
		return err
	}
	if cmd == "remove" {
		if len(pos) != 1 || !config.ID(pos[0]) {
			return errors.New("usage: topo local remove ID")
		}
		if _, err = s.Remove(ctx, p.Revision, pos[0]); err != nil {
			return err
		}
		return printJSON(a.Out, map[string]string{"removed": pos[0]})
	}
	noTarget := x.Adapter == "host" || x.Adapter == "wireguard" || x.Adapter == "tailscale"
	if noTarget && len(pos) != 0 || !noTarget && len(pos) != 1 {
		return errors.New("usage: topo local add --kind KIND --name NAME [TARGET]")
	}
	if x.Adapter != "dns" && (dns.Name != "" || dns.Type != "" || dns.Transport != "") ||
		x.Adapter != "wireguard" && device != "" || x.Adapter != "wireguard" && x.Adapter != "tailscale" && peer != "" {
		return errors.New("the supplied probe options do not belong to this kind")
	}
	if _, exists := p.Find(x.ID); exists {
		return errors.New("local check ID already exists")
	}
	if x.ID == "" {
		x.ID = local.NewCheckID()
	}
	if x.Name == "" {
		x.Name = x.ID
	}
	if len(pos) == 1 {
		if x.Adapter == "http" || x.Adapter == "cloudflared" {
			x.URL = pos[0]
		} else {
			x.Target = pos[0]
		}
	}
	switch x.Adapter {
	case "dns":
		dns.Type = strings.ToUpper(dns.Type)
		x.DNS = &dns
	case "tailscale":
		x.Tailscale = &model.TailscaleOptions{Peer: peer}
	case "wireguard":
		x.WireGuard = &model.WireGuardOptions{Interface: device, Peer: peer}
	}
	x.Stale = 3 * x.Interval
	saved, err := s.Save(ctx, p.Revision, x.Normalized(), local.Auth{Mode: "none"})
	if err != nil {
		return err
	}
	return printJSON(a.Out, map[string]string{"check_id": x.ID, "profile_revision": saved.Revision})
}
