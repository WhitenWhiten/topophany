package app

import (
	"errors"
	"github.com/WhitenWhiten/topophany/internal/config"
	"github.com/WhitenWhiten/topophany/internal/importer"
	"github.com/WhitenWhiten/topophany/internal/secure"
	"io"
	"os"
	"path/filepath"
	"strings"
)

func (a *App) importTopology(args []string) error {
	f := a.flags("import")
	format := f.String("format", "", "ssh, compose (YAML or rendered JSON), or tailscale (status JSON)")
	input := f.String("input", "", "local inventory file, or - for stdin; no commands are executed")
	output := f.String("output", "", "new topology path; omit for candidate report")
	into := f.String("into", "", "merge paused candidates into a reviewed topology")
	host := f.String("host", "", "reviewed deployment host for Compose published ports")
	pos, err := parseMixed(f, args)
	if err != nil {
		return err
	}
	if len(pos) > 0 || *input == "" {
		return errors.New("use topo import --format FORMAT --input FILE [--output NEW_FILE]")
	}
	env := map[string]string{}
	if *format == "compose" {
		for _, entry := range os.Environ() {
			key, value, _ := strings.Cut(entry, "=")
			env[key] = value
		}
	}
	var result importer.Result
	if *input == "-" {
		reader := a.In
		if reader == nil {
			reader = os.Stdin
		}
		raw, readErr := io.ReadAll(io.LimitReader(reader, (4<<20)+1))
		if readErr != nil {
			return readErr
		}
		result, err = importer.BuildWithEnvironment(*format, raw, *host, env)
	} else {
		result, err = importer.BuildFile(*format, *input, *host, env)
	}
	if err != nil {
		return err
	}
	var version config.FileVersion
	mode := os.FileMode(0600)
	if *into != "" {
		original, sourceVersion, err := config.ReadFileVersion(*into)
		if err != nil {
			return err
		}
		base, err := config.Load(*into)
		if err != nil {
			return err
		}
		if result.Config, err = importer.Merge(base, result.Config); err != nil {
			return err
		}
		if *output == "" || filepath.Clean(*output) == filepath.Clean(*into) {
			if err := config.RequireStandaloneTopology(original); err != nil {
				return err
			}
			*output, version = *into, sourceVersion
			if info, err := os.Stat(*into); err == nil {
				mode = config.WriteMode(result.Config, info.Mode())
			}
		}
	}
	if *output != "" {
		data, err := secure.MarshalJSON(result.Config, "  ")
		if err != nil {
			return err
		}
		if _, err = config.CommitFile(*output, version, append(data, '\n'), mode); err != nil {
			return err
		}
	}
	return printJSON(a.Out, result)
}
