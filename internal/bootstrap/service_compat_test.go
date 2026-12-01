package bootstrap

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"runtime"
	"testing"

	"github.com/WhitenWhiten/topophany/internal/config"
	"github.com/WhitenWhiten/topophany/internal/model"
)

func TestReviewedLegacyServiceBundle(t *testing.T) {
	if runtime.GOOS != "linux" && runtime.GOOS != "windows" {
		t.Skip("no legacy service variant")
	}
	o := options(t, "server")
	o.Observer = "home"
	o.Config.Checks = append(o.Config.Checks, model.Check{ID: "legacy-ping", Observer: "home", Kind: "icmp", Target: "127.0.0.1", IntervalSeconds: 60, TimeoutSeconds: 5})
	config.Defaults(&o.Config)
	dir := filepath.Join(t.TempDir(), "bundle")
	m, err := Generate(dir, o)
	if err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(dir, "service")
	raw, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if runtime.GOOS == "linux" {
		raw = bytes.ReplaceAll(raw, []byte("AmbientCapabilities=\nCapabilityBoundingSet=\n"), []byte("AmbientCapabilities=CAP_NET_RAW\nCapabilityBoundingSet=CAP_NET_RAW\n"))
	} else {
		o.legacyWindowsTask = true
		_, _, raw, err = service(o)
		if err != nil {
			t.Fatal(err)
		}
		m.WindowsSCM = false
		manifest, err := json.Marshal(m)
		if err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(dir, "manifest.json"), manifest, 0600); err != nil {
			t.Fatal(err)
		}
	}
	if err := os.WriteFile(path, raw, 0600); err != nil {
		t.Fatal(err)
	}
	if _, err := loadManifest(dir); err != nil {
		t.Fatal("reviewed historical bundle rejected", err)
	}
	raw = append(raw, []byte("\nUnexpectedOption=unsafe\n")...)
	if err := os.WriteFile(path, raw, 0600); err != nil {
		t.Fatal(err)
	}
	if _, err := loadManifest(dir); err == nil {
		t.Fatal("modified service accepted as historical compatibility")
	}
}
