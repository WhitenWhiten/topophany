package app

import (
	"bufio"
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"github.com/WhitenWhiten/topophany/internal/bootstrap"
	"github.com/WhitenWhiten/topophany/internal/client"
	"github.com/WhitenWhiten/topophany/internal/config"
	"github.com/WhitenWhiten/topophany/internal/model"
	"github.com/WhitenWhiten/topophany/internal/secure"
	"io"
	"os"
	"os/user"
	"path/filepath"
	"runtime"
	"strings"
)

func (a *App) setup(args []string) error {
	f := a.flags("init --role")
	role := f.String("role", "", "server, worker or client")
	dir := f.String("dir", "", "NEW private deployment bundle directory")
	platform := f.String("platform", runtime.GOOS, "target platform; cross-platform bundles need --binary and absolute target paths")
	cfg := f.String("config", "", "reviewed topology (server/worker)")
	server := f.String("server", "", "collector HTTPS origin URL")
	project := f.String("project", "", "project ID (client)")
	observer := f.String("observer", "", "worker or optional server observer ID")
	creds := f.String("credentials", "", "existing enrollment credentials instead of --token-stdin")
	ca := f.String("ca-file", "", "optional private CA PEM (worker/client; otherwise system trust or saved CA)")
	target := f.String("install-dir", "", "absolute runtime directory; client defaults to OS config/topophany")
	data := f.String("data-dir", "", "absolute collector/outbox directory")
	namedWorker := f.Bool("named-worker", false, "use a separate service and default directories for this project and observer")
	identity := f.String("user", "", "unprivileged service user (Unix)")
	binary := f.String("binary", "", "matching target binary; defaults to this executable on native platform")
	hosts := f.String("tls-hosts", "", "additional comma-separated server certificate names/IPs")
	tokenStdin := f.Bool("token-stdin", false, "read a private enrollment/viewer token from stdin")
	interactive := f.Bool("interactive", false, "prompt for missing non-secret setup values")
	if e := parsed(f, args); e != nil {
		return e
	}
	// Keep the same reader for the token, including anything buffered while
	// reading the last answer. Leave room for a CRLF after a full-size field.
	const maxAnswer = 4096
	input := bufio.NewReaderSize(a.In, maxAnswer+2)
	prompt := func(label string, value *string) error {
		if *value != "" {
			return nil
		}
		fmt.Fprint(a.Err, label+": ")
		line, e := input.ReadSlice('\n')
		line = bytes.TrimSuffix(bytes.TrimSuffix(line, []byte("\n")), []byte("\r"))
		if e == bufio.ErrBufferFull || len(line) > maxAnswer {
			return errors.New(cliText("Each setup answer must fit in 4096 bytes."))
		}
		if e != nil && e != io.EOF {
			return e
		}
		*value = string(bytes.TrimSpace(line))
		return nil
	}
	if *interactive {
		if e := prompt("Role (server/worker/client)", role); e != nil {
			return e
		}
		for _, item := range []struct {
			name  string
			value *string
		}{{"New bundle directory", dir}, {"Reviewed topology JSON", cfg}} {
			if *role == "client" && item.value == cfg {
				continue
			}
			if e := prompt(item.name, item.value); e != nil {
				return e
			}
		}
		if *role == "client" {
			if e := prompt("Project ID", project); e != nil {
				return e
			}
		}
		if *role == "worker" {
			if e := prompt("Observer ID", observer); e != nil {
				return e
			}
		}
		if *role != "server" && !*tokenStdin {
			if e := prompt("Enrollment credentials JSON path", creds); e != nil {
				return e
			}
		}
		if *creds == "" {
			if e := prompt("Collector HTTPS URL", server); e != nil {
				return e
			}
		}
		if *role != "server" {
			if e := prompt("Trusted CA PEM path (blank for system trust or saved CA)", ca); e != nil {
				return e
			}
		}
	}
	if *dir == "" {
		return errors.New("choose a new --dir for the deployment bundle")
	}
	var c model.Config
	if *role != "client" {
		var e error
		c, e = config.Load(*cfg)
		if e != nil {
			return e
		}
	} else {
		c.Project = *project
	}
	workerDir := ""
	if *namedWorker {
		if *role != "worker" || !config.ID(c.Project) || !config.ID(*observer) {
			return errors.New("--named-worker requires a valid worker project and observer")
		}
		workerDir = bootstrap.NamedWorkerDir(c.Project, *observer)
	}
	if *target == "" {
		if *platform != runtime.GOOS {
			return errors.New("cross-platform bundles require --install-dir")
		}
		if *role != "client" && runtime.GOOS == "linux" {
			if workerDir != "" {
				*target = filepath.Join("/etc", workerDir)
			} else {
				*target = "/etc/topophany"
			}
		} else {
			base, e := os.UserConfigDir()
			if *platform == "windows" && *role != "client" {
				base = os.Getenv("ProgramData")
				if base == "" {
					return errors.New("set --install-dir for the Windows service")
				}
				e = nil
			}
			if e != nil {
				return e
			}
			if workerDir != "" {
				*target = filepath.Join(base, workerDir)
			} else {
				*target = filepath.Join(base, "topophany")
			}
		}
	}
	if *data == "" {
		if workerDir != "" && *platform == "linux" {
			*data = filepath.Join("/var/lib", workerDir)
		} else if *role != "client" && *platform == "linux" {
			*data = "/var/lib/topophany-" + *role
		} else {
			*data = strings.TrimRight(*target, "/\\") + "/" + *role + "-data"
		}
	}
	if *identity == "" {
		if *platform == "linux" {
			*identity = "topophany"
		} else if *platform == "darwin" && runtime.GOOS == "darwin" {
			u, e := user.Current()
			if e != nil {
				return e
			}
			*identity = u.Username
		}
	}
	if *binary == "" {
		if *platform != runtime.GOOS {
			return errors.New("cross-platform bundles require --binary")
		}
		var e error
		*binary, e = os.Executable()
		if e != nil {
			return e
		}
	}
	o := bootstrap.Options{Role: *role, Platform: *platform, User: *identity, InstallDir: *target, DataDir: *data, Server: *server, Observer: *observer, Binary: *binary, Config: c, NamedWorker: *namedWorker}
	if *hosts != "" {
		o.TLSHosts = strings.Split(*hosts, ",")
	}
	if *role != "server" {
		var e error
		if *creds != "" {
			if *tokenStdin {
				return errors.New("choose credentials or token-stdin")
			}
			saved, e := client.Load(*creds)
			if e != nil {
				return e
			}
			o.Profile = saved.Profiles[saved.Active]
			if *ca == "" {
				shared := o.Profile.Servers[0].CAFile
				for _, ep := range o.Profile.Servers {
					if ep.CAFile != shared {
						return errors.New("saved endpoints use different CA policies; supply a shared --ca-file for this bundle")
					}
				}
				if shared != "" && !filepath.IsAbs(shared) {
					shared = filepath.Join(filepath.Dir(*creds), shared)
				}
				*ca = shared
			}
			if *role == "client" && c.Project == "" {
				c.Project = o.Profile.Project
				o.Config.Project = c.Project
			}
		} else {
			if !*tokenStdin {
				return errors.New("supply --credentials or --token-stdin; tokens are never command-line arguments")
			}
			b, e := io.ReadAll(io.LimitReader(input, 4097))
			if e != nil {
				return e
			}
			if len(b) > 4096 {
				return errors.New("token input too large")
			}
			token := strings.TrimSpace(string(b))
			if e = secure.CheckToken(token); e != nil {
				return e
			}
			o.Profile = client.Profile{Project: c.Project, Servers: []client.Endpoint{{URL: *server, Token: token}}}
		}
		if *ca != "" {
			o.CA, e = secure.ReadBounded(*ca, 1<<20)
			if e != nil {
				return e
			}
		}
	}
	m, e := bootstrap.Generate(*dir, o)
	if e != nil {
		return e
	}
	enc := json.NewEncoder(a.Out)
	enc.SetIndent("", "  ")
	return enc.Encode(m)
}

func (a *App) renew(ctx context.Context, args []string) error {
	f := a.flags("renew")
	bundle := f.String("bundle", "", "original administrator server bundle containing the private CA")
	output := f.String("output", "", "new private directory for the renewed server certificate and key")
	days := f.Int("valid-days", 365, "certificate lifetime in days (1..366, bounded by CA expiry)")
	if err := parsed(f, args); err != nil {
		return err
	}
	renewal, err := bootstrap.Renew(ctx, *bundle, *output, *days, a.now())
	if err != nil {
		return err
	}
	return printJSON(a.Out, renewal)
}
func (a *App) install(ctx context.Context, args []string) error {
	f := a.flags("install")
	dir := f.String("bundle", "", "reviewed local installation bundle")
	rollback := f.String("rollback", "", "restore a private installer backup")
	dry := f.Bool("dry-run", false, "verify payloads and print installation paths without writing")
	digest := f.String("bundle-sha256", "", "bundle receipt retained from --dry-run review")
	verify := f.Bool("verify", false, "verify TLS, project and role credentials before installing worker/client")
	if e := parsed(f, args); e != nil {
		return e
	}
	if *rollback != "" {
		if *dir != "" || *dry || *verify || *digest != "" {
			return errors.New("rollback cannot be combined with bundle, dry-run or verify")
		}
		return bootstrap.Rollback(ctx, *rollback)
	}
	if *dir == "" {
		return errors.New("--bundle is required")
	}
	if *verify {
		if e := bootstrap.Verify(ctx, *dir); e != nil {
			return e
		}
	}
	var m bootstrap.Manifest
	var backup, receipt string
	var e error
	if *dry {
		m, receipt, e = bootstrap.Review(*dir)
	} else {
		m, backup, e = bootstrap.Install(ctx, *dir, false, *digest)
	}
	if e != nil {
		if backup != "" {
			return fmt.Errorf("%w (backup: %s)", e, backup)
		}
		return e
	}
	return json.NewEncoder(a.Out).Encode(struct {
		Manifest bootstrap.Manifest `json:"manifest"`
		Backup   string             `json:"backup,omitempty"`
		Dry      bool               `json:"dry_run"`
		Receipt  string             `json:"bundle_sha256,omitempty"`
	}{m, backup, *dry, receipt})
}
