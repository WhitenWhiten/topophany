package app

import (
	"context"
	"errors"
	"fmt"
	"net/url"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/WhitenWhiten/topophany/internal/config"
	"github.com/WhitenWhiten/topophany/internal/direct"
	"github.com/WhitenWhiten/topophany/internal/secure"
	"github.com/WhitenWhiten/topophany/internal/tui"
	"github.com/WhitenWhiten/topophany/internal/view"
)

type directSetupOptions struct {
	root, secretFile, caFile string
	allowHTTP, reauth        bool
}

func (a *App) setupDirect(ctx context.Context, opts directSetupOptions, ask func(string) (string, error)) error {
	r := direct.Request{Schema: 1}
	var err error
	r.Profile, err = ask("Profile name")
	if err != nil {
		return err
	}
	if !config.ID(r.Profile) {
		return errors.New(cliText("Invalid profile name. Use letters, digits, dots, underscores or hyphens."))
	}
	id, err := ask("Source ID")
	if err != nil {
		return err
	}
	if !config.ID(id) || len(id) > 64 {
		return errors.New(cliText("Invalid source ID. Use up to 64 letters, digits, dots, underscores or hyphens."))
	}
	store, err := direct.NewStore(opts.root)
	if err != nil {
		return err
	}
	p, err := store.Load(r.Profile)
	if err != nil && direct.AsError(err).Code != "profile_not_found" {
		return err
	}
	r.BaseRevision = p.Revision
	index := slices.IndexFunc(p.Sources, func(entry direct.Entry) bool { return entry.Source.ID == id })
	switch {
	case opts.reauth && index < 0:
		return errors.New(cliText("Source not found. Check the profile and source ID."))
	case !opts.reauth && index >= 0:
		return errors.New(cliText("Source already exists. Use topo setup --task direct --reauth to replace its credentials."))
	case opts.reauth:
		r.Source, r.Selected = p.Sources[index].Source, p.Sources[index].Selected
		fmt.Fprintf(a.Err, cliText("Reauthenticating %s.")+"\n", r.Source.Name)
	default:
		r.Source, err = a.setupDirectSource(id, ask)
		if err != nil {
			return err
		}
	}
	if err := a.setupDirectTransport(&r.Source, opts, ask); err != nil {
		return err
	}
	r.Auth, err = a.setupDirectAuth(ctx, r.Source, opts.secretFile, ask)
	if err != nil {
		return err
	}
	if err := r.Auth.Validate(); err != nil {
		message := "Enter a token of 1 to 1024 printable ASCII characters without spaces."
		if r.Auth.Mode == "password" {
			message = "Enter a UTF-8 account (1 to 256 bytes) and password (1 to 4096 bytes)."
		}
		return &direct.Error{Code: "invalid_request", Message: cliText(message)}
	}

	fmt.Fprintln(a.Err, cliText("Connecting and discovering accessible objects…"))
	discoveryCtx, cancel := context.WithTimeout(ctx, 30*time.Second)
	cred, hub, err := store.Authenticate(discoveryCtx, r)
	if err != nil {
		cancel()
		return directSetupError(err)
	}
	systems, truncated, err := hub.Discover(discoveryCtx, cred)
	hub.Close()
	cancel()
	if err != nil {
		return directSetupError(err)
	}
	if truncated {
		return errors.New(cliText("Too many objects to list. Limit the objects visible to this credential."))
	}
	if len(systems) == 0 {
		return errors.New(cliText("No accessible objects. Check the credential's permissions or the items published on the status page."))
	}
	if !opts.reauth {
		r.Selected, err = a.setupDirectSelection(systems, ask)
		if err != nil {
			return err
		}
	}
	saveCtx, stop := context.WithTimeout(ctx, 30*time.Second)
	saved, _, err := store.Save(saveCtx, r, cred, systems)
	stop()
	if err != nil {
		if opts.reauth && direct.AsError(err).Code == "selection_invalid" {
			return errors.New(cliText("The new credential must have access to every object selected for this source."))
		}
		return directSetupError(err)
	}
	fmt.Fprintf(a.Out, cliText("Saved profile %s. Open it with topo --source direct --profile %s.")+"\n", saved.Profile, saved.Profile)
	if opts.root != "" {
		fmt.Fprintf(a.Out, cliText("Use --direct-root %q with this profile.")+"\n", opts.root)
	}
	a.showDirectSetupSample(ctx, store, saved, id)
	return nil
}

func (a *App) setupDirectSource(id string, ask func(string) (string, error)) (direct.SourceConfig, error) {
	src := direct.SourceConfig{ID: id, Interval: 60, Timeout: 8, Stale: 180, MaxAge: 180}
	var err error
	src.Name, err = ask("Source display name")
	if err != nil {
		return src, err
	}
	if src.Name == "" || len(src.Name) > 128 || secure.Text(src.Name) != src.Name {
		return src, errors.New(cliText("Enter a source display name of up to 128 bytes without control characters."))
	}
	adapters := direct.AdapterNames()
	src.Adapter, err = ask(fmt.Sprintf(cliText("Source type (%s)"), strings.Join(adapters, "/")))
	if err != nil {
		return src, err
	}
	if !slices.Contains(adapters, src.Adapter) {
		return src, errors.New(cliText("Choose a listed source type."))
	}
	hint := ""
	switch src.Adapter {
	case "beszel":
		hint = "Use the Beszel Hub base URL."
	case "komari":
		hint = "Use the Komari server base URL."
		src.Interval = 30
	case "cf-server-monitor":
		hint = "Use the CF-Server-Monitor Worker base URL."
	case "nezha":
		hint = "Use the Nezha Dashboard base URL."
	case "uptime-kuma":
		hint = "Use the published Uptime Kuma page URL ending in /status/SLUG."
	}
	fmt.Fprintln(a.Err, cliText(hint))
	src.URL, err = ask("Source URL")
	return src, err
}

func (a *App) setupDirectTransport(src *direct.SourceConfig, opts directSetupOptions, ask func(string) (string, error)) error {
	addressError := errors.New(cliText("Check the source URL. Use the panel address without credentials, a query or a fragment."))
	u, err := url.Parse(src.URL)
	if err != nil || (u.Scheme != "http" && u.Scheme != "https") {
		return addressError
	}
	caFile := opts.caFile
	if u.Scheme == "https" && caFile == "" && !opts.reauth && a.interactiveDirectSetup() {
		caFile, err = ask("Trusted CA PEM path (blank for system trust)")
		if err != nil {
			return err
		}
	}
	if caFile != "" {
		if u.Scheme != "https" {
			return errors.New(cliText("A trusted CA file requires an HTTPS source URL."))
		}
		src.CAFile, err = filepath.Abs(caFile)
		if err != nil {
			return errors.New(cliText("Check the trusted CA PEM path."))
		}
	}
	if opts.allowHTTP && u.Scheme == "http" {
		src.AllowInsecure = true
	}
	if src.Validate() == nil {
		return nil
	}
	withHTTP := *src
	withHTTP.AllowInsecure = true
	if u.Scheme != "http" || src.AllowInsecure || withHTTP.Validate() != nil {
		return addressError
	}
	answer, err := ask("Allow unencrypted HTTP for this source (y/N)")
	if err != nil {
		return err
	}
	if !strings.EqualFold(answer, "y") && !strings.EqualFold(answer, "yes") {
		return errors.New(cliText("Use an HTTPS URL or explicitly allow HTTP for this source."))
	}
	*src = withHTTP
	return nil
}

func (a *App) setupDirectAuth(ctx context.Context, src direct.SourceConfig, secretFile string, ask func(string) (string, error)) (direct.Auth, error) {
	var auth direct.Auth
	modes := []string{"token", "env"}
	hint := ""
	switch src.Adapter {
	case "beszel":
		modes = append(modes, "password")
		hint = "Use a Beszel account with access to the systems or a PocketBase token."
	case "komari":
		modes = append(modes, "anonymous")
		hint = "Use an administrator API key for Komari private nodes or anonymous access for public nodes."
	case "cf-server-monitor":
		modes = append(modes, "anonymous")
		hint = "Use a Worker-issued JWT for private CF-Server-Monitor sources or anonymous access for public ones."
	case "nezha":
		hint = "Use a Nezha token with nezha:inventory:read for the servers you want to monitor."
	case "uptime-kuma":
		modes = []string{"anonymous"}
		hint = "Uptime Kuma published status pages use anonymous access."
	}
	fmt.Fprintln(a.Err, cliText(hint))
	prompt := strings.Join(modes, "/")
	mode, err := ask(fmt.Sprintf(cliText("Authentication (%s)"), prompt))
	if err != nil {
		return auth, err
	}
	if mode == "" && len(modes) == 1 {
		mode = modes[0]
	}
	if !slices.Contains(modes, mode) {
		return auth, fmt.Errorf(cliText("Choose an authentication mode from %s."), prompt)
	}
	auth.Mode = mode
	switch mode {
	case "anonymous":
		return auth, nil
	case "env":
		auth.Name, err = ask("Credential environment variable")
		if err == nil && (auth.Name == "" || !config.SecretEnvName(auth.Name)) {
			err = errors.New(cliText("Enter the name of an environment variable containing the credential."))
		}
		return auth, err
	case "password":
		auth.Identity, err = ask("Beszel account")
		if err != nil {
			return auth, err
		}
	}

	var secret string
	if secretFile != "" {
		b, err := secure.PrivateRead(secretFile)
		if err != nil {
			return auth, errors.New(cliText("The private credential file could not be read. Check its path and permissions."))
		}
		secret = strings.TrimSpace(string(b))
	} else {
		if !a.interactiveDirectSetup() {
			return auth, errors.New(cliText("Use --credential-file outside a terminal."))
		}
		fmt.Fprintln(a.Err, localizedSyntax("Credential (not echoed):"))
		secret, err = tui.ReadSecret(ctx, a.TerminalIn, a.TerminalOut)
		if err != nil {
			return auth, err
		}
	}
	if mode == "password" {
		auth.Password = secret
	} else {
		auth.Token = secret
	}
	return auth, nil
}

func (a *App) interactiveDirectSetup() bool {
	if a.TerminalIn == nil || a.TerminalOut == nil || a.In != a.TerminalIn {
		return false
	}
	info, err := a.TerminalIn.Stat()
	return err == nil && info.Mode()&os.ModeCharDevice != 0
}

func (a *App) setupDirectSelection(systems []direct.System, ask func(string) (string, error)) ([]string, error) {
	for i, system := range systems {
		fmt.Fprintf(a.Out, "#%d  %s  (%s)\n", i+1, secure.Text(system.Name), secure.Text(system.ID))
	}
	answer, err := ask("Objects to save (for example #1,#3 or object IDs, at most 20)")
	if err != nil {
		return nil, err
	}
	selected := strings.Split(answer, ",")
	for i, object := range selected {
		object = strings.TrimSpace(object)
		if number, ok := strings.CutPrefix(object, "#"); ok {
			n, err := strconv.Atoi(number)
			if err != nil || n < 1 || n > len(systems) {
				return nil, errors.New(cliText("Choose an object number shown in the list."))
			}
			object = systems[n-1].ID
		}
		selected[i] = object
	}
	return selected, nil
}

func (a *App) showDirectSetupSample(ctx context.Context, store *direct.Store, p direct.Profile, id string) {
	index := slices.IndexFunc(p.Sources, func(entry direct.Entry) bool { return entry.Source.ID == id })
	entry := p.Sources[index]
	p.Sources = []direct.Entry{entry}
	wait, cancel := context.WithTimeout(ctx, 15*time.Second)
	defer cancel()
	fmt.Fprintln(a.Err, cliText("Reading the first upstream samples…"))
	session, err := direct.NewSession(wait, store, p, direct.Options{Now: a.now})
	if err != nil {
		fmt.Fprintln(a.Err, directSetupError(err))
		return
	}
	defer session.Close()
	session.Wait(wait)
	now := a.now()
	snap, err := session.Snapshot("", now)
	if err != nil {
		fmt.Fprintln(a.Err, directSetupError(err))
		return
	}
	src := snap.Direct.Sources[0]
	if src.Code != nil {
		fmt.Fprintln(a.Err, directSetupError(&direct.Error{Code: *src.Code, Message: cliText("The first read failed. Open the saved profile to retry.")}))
		return
	}
	if src.State == "loading" {
		fmt.Fprintln(a.Err, cliText("The first read timed out. Open the saved profile to retry."))
		return
	}
	names := make(map[string]string, len(entry.Nodes))
	for _, node := range entry.Nodes {
		names[node.ID] = node.Name
	}
	resources := (view.View{Snapshot: snap, Now: now}).SelectResources()
	for _, sample := range snap.External {
		name := names[sample.Node]
		switch sample.Freshness {
		case "fresh":
			var values []string
			if sample.Report.Status != nil {
				values = append(values, cliText(sample.Report.Status.Status))
				if latency := sample.Report.Status.UpstreamLatencyMS; latency != nil {
					values = append(values, fmt.Sprintf("%d ms", *latency))
				}
			} else {
				for _, value := range view.ResourceValues(resources[sample.Node].Selected) {
					values = append(values, cliText(value[0])+" "+cliText(value[1]))
				}
			}
			fmt.Fprintf(a.Out, cliText("%s reported at %s (%s)")+"\n", name, sample.SampledAt.UTC().Format(time.RFC3339), strings.Join(values, " · "))
		case "stale":
			fmt.Fprintf(a.Out, cliText("%s last reported at %s. Check whether the upstream agent is still reporting.")+"\n", name, sample.SampledAt.UTC().Format(time.RFC3339))
		default:
			fmt.Fprintf(a.Out, cliText("%s is waiting for its first upstream sample.")+"\n", name)
		}
	}
}

func directSetupError(err error) error {
	failure := *direct.AsError(err)
	message := ""
	switch failure.Code {
	case "auth_required":
		message = "Check that the credential is valid and has not expired."
	case "forbidden":
		message = "The source denied access. Check that the credential can read these objects."
	case "tls_error":
		message = "TLS verification failed. Check the URL hostname or supply a trusted CA PEM file."
	case "connection_failed":
		message = "Could not reach the source. Check the URL, port and network connection."
	case "upstream_incompatible":
		message = "Check that the URL points to the expected panel or published status page and that the upstream version is supported."
	case "rate_limited":
		message = "The source is rate limiting reads. Wait and try again."
	case "selection_invalid":
		message = "Choose accessible objects from the numbered list."
	case "selection_limit":
		message = "Select at most 20 objects per source and 256 per profile."
	case "profile_conflict":
		message = "The profile changed during setup. Run setup again with the current profile."
	}
	if message == "" {
		return err
	}
	failure.Message = cliText(message)
	return &failure
}
