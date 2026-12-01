package app

import (
	"context"
	"errors"

	"strings"
)

func (a *App) windowsService(ctx context.Context, args []string) error {
	f := a.flags("windows-service")
	name := f.String("name", "", "registered Windows service name")
	if err := f.Parse(args); err != nil {
		return err
	}
	role := f.Args()
	if !validWindowsServiceName(*name) || len(role) == 0 || role[0] != "serve" && role[0] != "worker" {
		return errors.New("usage: topo windows-service --name NAME -- serve|worker [options]")
	}
	return runWindowsService(ctx, *name, func(ctx context.Context, ready func()) error {
		command := *a
		command.serviceReady = ready
		return command.run(ctx, role)
	})
}

// SCM permits 256 characters; generated named-worker names exceed topology IDs.
func validWindowsServiceName(name string) bool {
	if len(name) == 0 || len(name) > 256 {
		return false
	}
	return strings.IndexFunc(name, func(r rune) bool {
		return !(r >= 'a' && r <= 'z' || r >= 'A' && r <= 'Z' || r >= '0' && r <= '9' || r == '-' || r == '_' || r == '.')
	}) < 0
}
