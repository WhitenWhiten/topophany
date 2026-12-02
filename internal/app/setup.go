package app

import (
	"bufio"
	"context"
	"errors"
	"fmt"
	"io"
	"strings"
)

// startSetup routes by the user's task. Direct setup reads one batch to verify
// a saved source; setup never starts a background service.
func (a *App) startSetup(ctx context.Context, args []string) error {
	f := a.flags("setup")
	task := f.String("task", "", "website, direct or network")
	root := f.String("direct-root", "", "private direct configuration root")
	secretFile := f.String("credential-file", "", "private source token/password file; never a command-line secret")
	caFile := f.String("ca-file", "", "trusted CA PEM file for an HTTPS direct source")
	allowHTTP := f.Bool("allow-insecure", false, "explicitly allow HTTP for this direct source")
	reauth := f.Bool("reauth", false, "reauthenticate an existing direct source")
	allowQuery := f.Bool("allow-query", false, "permit an HTTPS website URL with a query")
	if err := parsed(f, args); err != nil {
		return err
	}
	scanner := bufio.NewScanner(io.LimitReader(a.In, 64<<10))
	scanner.Buffer(make([]byte, 1024), 4096)
	ask := func(label string) (string, error) {
		fmt.Fprint(a.Err, cliText(label)+": ")
		if !scanner.Scan() {
			return "", errors.New("setup input ended; no additional changes were applied")
		}
		return strings.TrimSpace(scanner.Text()), nil
	}
	if *task == "" {
		fmt.Fprintln(a.Out, localizedSyntax("Choose what to do:\n  website — monitor an HTTP(S) application from this machine\n  direct  — read external resources without a collector\n  network — prepare a reviewed multi-location deployment"))
		choice, err := ask("Task")
		if err != nil {
			return err
		}
		*task = choice
	}
	switch *task {
	case "website":
		address, err := ask("Website health URL")
		if err != nil {
			return err
		}
		dir, err := ask("New configuration directory")
		if err != nil {
			return err
		}
		if dir == "" || address == "" {
			return errors.New("choose a new configuration directory")
		}
		flags := []string{"--url", address, "--dir", dir}
		if *allowQuery {
			flags = append(flags, "--allow-query")
		}
		return a.init(flags)
	case "network":
		fmt.Fprintln(a.Out, localizedSyntax("Use the same reviewed topology on each collector and worker. Setup prepares an installation bundle; review it before installing."))
		role, err := ask("Role (server/worker/client)")
		if err != nil {
			return err
		}
		if role != "server" && role != "worker" && role != "client" {
			return errors.New("choose server, worker or client")
		}
		flags := []string{"--role", role}
		fields := []struct{ label, flag string }{{"New bundle directory", "--dir"}}
		if role != "client" {
			fields = append(fields, struct{ label, flag string }{"Reviewed topology JSON", "--config"})
		}
		if role == "server" {
			fields = append(fields, struct{ label, flag string }{"Collector HTTPS URL", "--server"})
		} else {
			fields = append(fields, struct{ label, flag string }{"Enrollment credentials file", "--credentials"}, struct{ label, flag string }{"Trusted CA PEM path (blank for system trust or saved CA)", "--ca-file"})
		}
		if role == "worker" {
			fields = append(fields, struct{ label, flag string }{"Observer ID", "--observer"})
		}
		for _, field := range fields {
			value, err := ask(field.label)
			if err != nil {
				return err
			}
			if value == "" {
				if field.flag == "--ca-file" {
					continue
				}
				return fmt.Errorf("%s is required", field.label)
			}
			flags = append(flags, field.flag, value)
		}
		return a.setup(flags)
	case "direct":
		return a.setupDirect(ctx, directSetupOptions{
			root: *root, secretFile: *secretFile, caFile: *caFile, allowHTTP: *allowHTTP, reauth: *reauth,
		}, ask)
	default:
		return errors.New("choose website, direct or network")
	}
}
