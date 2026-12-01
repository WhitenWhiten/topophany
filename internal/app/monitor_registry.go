package app

import (
	"errors"
	"os"
	"path/filepath"

	"github.com/WhitenWhiten/topophany/internal/config"
	"github.com/WhitenWhiten/topophany/internal/monitor"
	"github.com/WhitenWhiten/topophany/internal/secure"
)

func (a *App) monitorRegistry(cmd string, args []string) error {
	f := a.flags("monitor " + cmd)
	root := f.String("monitor-dir", "", "monitor configuration root")
	pos, err := parseMixed(f, args)
	if err != nil {
		return err
	}
	if cmd == "list" {
		if len(pos) != 0 {
			return errors.New("monitor list takes no panel name")
		}
		return a.listMonitors(*root)
	}
	if len(pos) != 1 {
		return errors.New("monitor remove requires one panel name")
	}
	path, err := monitor.ConfigPath(*root, pos[0])
	if err != nil {
		return err
	}
	dir := filepath.Dir(path)
	unlock, err := secure.Lock(filepath.Join(dir, "configure.lock"))
	if err != nil {
		return err
	}
	defer unlock()
	if _, err := monitor.Load(path); err != nil {
		return err
	}
	if err := os.Remove(path); err != nil {
		return err
	}
	if err := secure.SyncDir(dir); err != nil {
		return err
	}
	return printJSON(a.Out, map[string]string{"removed": pos[0]})
}

func (a *App) listMonitors(root string) error {
	path, err := monitor.ConfigPath(root, "list")
	if err != nil {
		return err
	}
	entries, err := os.ReadDir(filepath.Dir(filepath.Dir(path)))
	if err != nil && !errors.Is(err, os.ErrNotExist) {
		return err
	}
	type panel struct {
		Name    string `json:"name"`
		Source  string `json:"source,omitempty"`
		Enabled bool   `json:"enabled"`
		Invalid bool   `json:"invalid,omitempty"`
	}
	panels := []panel{}
	for _, entry := range entries {
		if !entry.IsDir() || !config.ID(entry.Name()) {
			continue
		}
		path, err := monitor.ConfigPath(root, entry.Name())
		if err != nil {
			return err
		}
		c, err := monitor.Load(path)
		if !errors.Is(err, os.ErrNotExist) {
			panels = append(panels, panel{Name: entry.Name(), Source: c.Source, Enabled: c.Enabled, Invalid: err != nil})
		}
	}
	return printJSON(a.Out, panels)
}
