package importer

import (
	"errors"
	"io"
	"os"
	"path/filepath"
	"strings"
)

const sourceBudget = 4 << 20

func readSource(path string, remaining int) ([]byte, error) {
	info, err := os.Stat(path)
	if err != nil {
		return nil, err
	}
	if !info.Mode().IsRegular() {
		return nil, errors.New("import input must be a regular local file")
	}
	if info.Size() > int64(remaining) {
		return nil, errors.New("import source exceeds aggregate 4 MiB budget")
	}
	f, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	defer f.Close()
	b, err := io.ReadAll(io.LimitReader(f, int64(remaining)+1))
	if len(b) > remaining {
		return nil, errors.New("import source exceeds aggregate 4 MiB budget")
	}
	return b, err
}

// BuildFile reads a bounded local inventory. SSH includes are interpreted as
// local files; no command, proxy, network lookup or remote Compose fetch runs.
// Environment is explicit and is used only for Compose port declarations.
func BuildFile(format, file, host string, env map[string]string) (Result, error) {
	if format != "ssh" {
		raw, err := readSource(file, sourceBudget)
		if err != nil {
			return Result{}, err
		}
		return build(format, raw, host, nil, env)
	}
	absolute, err := filepath.Abs(file)
	if err != nil {
		return Result{}, err
	}
	loader := sshLoader{remaining: sourceBudget, base: filepath.Dir(absolute), stack: map[string]bool{}}
	directives, err := loader.load(absolute, 0)
	if err != nil {
		return Result{}, err
	}
	return build(format, []byte(strings.Join(loader.sources, "\n")), host, directives, env)
}
