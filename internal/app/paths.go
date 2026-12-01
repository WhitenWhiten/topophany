package app

import (
	"errors"
	"os"
	"path/filepath"
	"runtime"
)

func defaultTopologyPath() string {
	if path := os.Getenv("TOPO_CONFIG"); path != "" {
		return path
	}
	paths := []string{"topology.json"}
	if dir, err := os.UserConfigDir(); err == nil {
		paths = append(paths, filepath.Join(dir, "topophany", "topology.json"))
	}
	if runtime.GOOS != "windows" {
		paths = append(paths, "/etc/topophany/topology.json")
	}
	for _, path := range paths {
		if _, err := os.Lstat(path); !errors.Is(err, os.ErrNotExist) {
			return path
		}
	}
	return paths[0]
}

func defaultProfile(fallback string) string {
	if profile := os.Getenv("TOPO_PROFILE"); profile != "" {
		return profile
	}
	return fallback
}

func workerCredentialPath() string {
	if path := os.Getenv("TOPO_CREDENTIALS"); path != "" {
		return path
	}
	return "worker-credentials.json"
}
