package app

import (
	"context"
	"errors"

	"github.com/WhitenWhiten/topophany/internal/config"
)

func (a *App) windowsService(ctx context.Context, args []string) error {
	f := a.flags("windows-service")
	name := f.String("name", "", "registered Windows service name")
	if err := f.Parse(args); err != nil {
		return err
	}
	role := f.Args()
	if !config.ID(*name) || len(role) == 0 || role[0] != "serve" && role[0] != "worker" {
		return errors.New("usage: topo windows-service --name NAME -- serve|worker [options]")
	}
	return runWindowsService(ctx, *name, func(ctx context.Context, ready func()) error {
		command := *a
		command.serviceReady = ready
		return command.run(ctx, role)
	})
}
