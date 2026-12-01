package app

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"io"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/WhitenWhiten/topophany/internal/config"
	"github.com/WhitenWhiten/topophany/internal/local"
	"github.com/WhitenWhiten/topophany/internal/secure"
)

type localEnvelope struct {
	Schema    int          `json:"schema"`
	RequestID string       `json:"request_id"`
	OK        bool         `json:"ok"`
	Data      any          `json:"data,omitempty"`
	Error     *local.Error `json:"error,omitempty"`
}

// local configures this machine's own runtime checks with the same envelope,
// bounds and exit codes as topo sources. Secrets go to private files and are
// never printed.
func (a *App) local(ctx context.Context, args []string) error {
	if len(args) > 0 && helpFlag(args[0]) {
		_, err := fmt.Fprintln(a.Out, localizedSyntax("Usage: topo local add|status|remove ID [options]\n       topo local list --json | inspect|save|remove --json-stdin [--local-root PATH]"))
		return err
	}
	cmd := ""
	if len(args) > 0 {
		cmd = args[0]
		args = args[1:]
	}
	if cmd == "status" {
		for _, arg := range args {
			name, _, _ := strings.Cut(strings.TrimLeft(arg, "-"), "=")
			if name == "source" {
				return errors.New("topo local status reads this machine's checks")
			}
		}
		return a.read(ctx, "status", append([]string{"--source=local"}, args...), nil)
	}
	if cmd == "add" || cmd == "remove" && localRemoveHasID(args) {
		return a.editLocalChecks(ctx, cmd, args)
	}
	f := a.flags("local " + cmd)
	root := f.String("local-root", "", "absolute private local check configuration root")
	asJSON := f.Bool("json", false, "print JSON (list)")
	stdin := f.Bool("json-stdin", false, "read one bounded JSON request through EOF")
	if len(args) > 0 && helpFlag(args[0]) {
		return parsed(f, args)
	}
	f.SetOutput(io.Discard)
	out := localEnvelope{Schema: 1}
	code := 0
	finish := func(err error) error {
		if len(out.RequestID) > 64 || !utf8.ValidString(out.RequestID) {
			out.RequestID = ""
		}
		if err != nil {
			out.Error = local.AsError(err)
			out.OK = false
			out.Data = nil
			if code == 0 {
				code = 1
			}
			fmt.Fprintln(a.Err, out.Error.Message)
		} else {
			out.OK = true
		}
		b, e := secure.MarshalJSON(out, "")
		if e != nil || len(b)+1 > local.MaxOutput {
			out = localEnvelope{Schema: 1, RequestID: out.RequestID, Error: &local.Error{Code: "state_budget", Message: "The local response exceeds its budget."}}
			b, _ = secure.MarshalJSON(out, "")
			code = 1
		}
		if _, e = a.Out.Write(append(b, '\n')); e != nil {
			return e
		}
		if code != 0 {
			return &ExitError{Code: code}
		}
		return nil
	}
	usage := func(message string) error {
		code = 2
		return finish(&local.Error{Code: "invalid_request", Message: message})
	}
	if e := parsed(f, args); e != nil {
		if errors.Is(e, flag.ErrHelp) {
			return nil
		}
		return usage("Invalid local command options.")
	}
	if cmd != "list" && cmd != "inspect" && cmd != "save" && cmd != "remove" || cmd == "list" && (!*asJSON || *stdin) || cmd != "list" && (!*stdin || *asJSON) {
		return usage("Use local list --json or inspect/save/remove --json-stdin.")
	}
	s, e := local.NewStore(*root)
	if e != nil {
		code = 2
		return finish(e)
	}
	commandCtx, cancel := context.WithTimeout(ctx, 30*time.Second)
	defer cancel()
	if cmd == "list" {
		p, e := s.Load(commandCtx)
		if e != nil {
			return finish(e)
		}
		checks := []any{}
		for _, entry := range p.Checks {
			checks = append(checks, map[string]any{"check": entry.Check, "auth_mode": entry.AuthMode})
		}
		out.Data = map[string]any{"profile_revision": p.Revision, "checks": checks}
		return finish(nil)
	}
	r, e := local.Decode(a.In)
	out.RequestID = r.RequestID
	if e != nil {
		code = 2
		return finish(e)
	}
	if cmd == "remove" {
		if !config.ID(r.CheckID) || len(r.CheckID) > 64 {
			return usage("Invalid check ID or base revision.")
		}
		p, e := s.Remove(commandCtx, r.BaseRevision, r.CheckID)
		if e != nil {
			return finish(e)
		}
		out.Data = map[string]any{"profile_revision": p.Revision, "check_id": r.CheckID}
		return finish(nil)
	}
	// Only an engine takes a secret: a network check sends none, and may
	// leave the union out.
	if r.Check.Engine() && r.Auth.Mode == "" || !r.Check.Engine() && r.Auth.Mode != "" && r.Auth.Mode != "none" {
		return usage("Invalid local check or authentication union.")
	}
	if e = r.Check.ValidateDraft(); e != nil {
		code = 2
		return finish(e)
	}
	check := r.Check.Normalized()
	if cmd == "save" && check.ID == "" {
		check.ID = local.NewCheckID()
	}
	if !check.Engine() {
		// A site that is down now is still one to watch: saving reads
		// nothing, and inspecting reports what one run found.
		if cmd == "inspect" {
			inspection, e := local.Inspect(commandCtx, check, "")
			if e != nil {
				return finish(e)
			}
			out.Data = inspection
			return finish(nil)
		}
		p, e := s.Save(commandCtx, r.BaseRevision, check, local.Auth{Mode: "none"})
		if e != nil {
			return finish(e)
		}
		out.Data = map[string]any{"profile_revision": p.Revision, "check_id": check.ID}
		return finish(nil)
	}
	token := r.Auth.Token
	if r.Auth.Mode == "saved" {
		if token, e = s.SavedSecret(commandCtx, check); e != nil {
			return finish(e)
		}
	}
	inspection, e := local.Inspect(commandCtx, check, token)
	if e != nil {
		return finish(e)
	}
	if cmd == "inspect" {
		out.Data = inspection
		return finish(nil)
	}
	auth := r.Auth
	auth.Token = token
	p, e := s.Save(commandCtx, r.BaseRevision, check, auth)
	if e != nil {
		return finish(e)
	}
	out.Data = map[string]any{"profile_revision": p.Revision, "check_id": check.ID}
	return finish(nil)
}

func localRemoveHasID(args []string) bool {
	for _, arg := range args {
		if strings.TrimLeft(arg, "-") == "json-stdin" || strings.HasPrefix(strings.TrimLeft(arg, "-"), "json-stdin=") {
			return false
		}
	}
	return len(args) > 0
}
