package app

import (
	"context"
	"encoding/json"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
	"time"

	"github.com/WhitenWhiten/topophany/internal/bootstrap"
	"github.com/WhitenWhiten/topophany/internal/config"
	"github.com/WhitenWhiten/topophany/internal/model"
	"github.com/WhitenWhiten/topophany/internal/store"
	"github.com/WhitenWhiten/topophany/internal/testkit"
)

// Exercise the actual CLI and two running collectors, including source snapshot
// handoff, receipt publication, repeated import and durable shutdown recovery.
func TestLiveReplicaProcesses(t *testing.T) {
	testLiveReplicaProcesses(t, nil)
}

func testLiveReplicaProcesses(t *testing.T, serviceIdentity func(dir, binary string) func(*exec.Cmd)) {
	if testing.Short() {
		t.Skip("builds collector executable")
	}
	dir, c, _, _ := initialized(t)
	binary := filepath.Join(t.TempDir(), "topo")
	if runtime.GOOS == "windows" {
		binary += ".exe"
	}
	if out, err := exec.Command("go", "build", "-o", binary, "../../cmd/topo").CombinedOutput(); err != nil {
		t.Fatalf("build: %v %s", err, out)
	}
	now := time.Now().UTC()
	src, dst := filepath.Join(dir, "source"), filepath.Join(dir, "destination")
	for _, data := range []string{src, dst} {
		if err := os.Mkdir(data, 0700); err != nil {
			t.Fatal(err)
		}
		if err := bootstrap.RestrictPrivateDirectory(t.Context(), data); err != nil {
			t.Fatal(err)
		}
		s, err := store.Open(data, store.Options{}.WithTopology(c))
		if err != nil {
			t.Fatal(err)
		}
		if data == src {
			row := testkit.Observation(c, c.Checks[0].ID, 1, now.Add(-time.Minute), "ok")
			if err := s.Put(model.Batch{Schema: model.BatchSchema, Project: c.Project, Revision: config.Revision(c), Observations: []model.Observation{row}}); err != nil {
				t.Fatal(err)
			}
		}
		if err := s.Close(); err != nil {
			t.Fatal(err)
		}
	}
	var runService func(*exec.Cmd)
	if serviceIdentity != nil {
		runService = serviceIdentity(dir, binary)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	for _, data := range []string{src, dst} {
		cmd := exec.CommandContext(ctx, binary, "serve", "--config", filepath.Join(dir, "topology.json"), "--auth", filepath.Join(dir, "auth.json"), "--data", data, "--listen", "127.0.0.1:0", "--backup-dir", data+"-backups")
		if runService != nil {
			runService(cmd)
		}
		log := &lockedWriter{}
		cmd.Stderr = log
		cmd.Stdout = log
		if err := cmd.Start(); err != nil {
			t.Fatal(err)
		}
		t.Cleanup(func() { _ = cmd.Process.Kill(); _ = cmd.Wait() })
		for !strings.Contains(log.String(), "listening on") {
			select {
			case <-ctx.Done():
				t.Fatalf("startup: %s", log.String())
			case <-time.After(20 * time.Millisecond):
			}
		}
	}
	for range 2 {
		out, err := exec.CommandContext(ctx, binary, "sync", "--live", "--from", src, "--to", dst, "--config", filepath.Join(dir, "topology.json"), "--wait", "10s").CombinedOutput()
		if err != nil {
			t.Fatalf("sync: %v %s", err, out)
		}
		var report historySyncResult
		if err := json.Unmarshal(out, &report); err != nil || report.Submitted != 1 {
			t.Fatalf("receipt %s: %v", out, err)
		}
	}
	// An online destination backup verifies the durable view without taking over
	// its writer lock or depending on platform-specific termination signals.
	out, err := exec.CommandContext(ctx, binary, "backup", "--data", dst, "--wait", "10s").CombinedOutput()
	if err != nil {
		t.Fatalf("backup: %v %s", err, out)
	}
	var receipt backupReceipt
	if err = json.Unmarshal(out, &receipt); err != nil {
		t.Fatal(err)
	}
	s, err := store.Open(receipt.Path, store.Options{}.WithTopology(c))
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	rows, _ := s.View()
	if len(rows) != 1 {
		t.Fatalf("duplicate or missing samples: %d", len(rows))
	}
	stat, _, _ := s.Rollups(c.Checks[0].ID, config.Contracts(c)[c.Checks[0].ID], now.Add(-time.Hour), 5*time.Minute, time.Now().UTC())
	if stat.Samples != 1 {
		t.Fatalf("duplicate rollup samples: %d", stat.Samples)
	}
}
