package app

import (
	"context"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestWindowsSCMChild(t *testing.T) {
	const marker = "--topo-scm-test="
	for _, arg := range os.Args {
		if strings.HasPrefix(arg, marker) {
			err := runWindowsService(context.Background(), strings.TrimPrefix(arg, marker), func(ctx context.Context, ready func()) error {
				ready()
				<-ctx.Done()
				return nil
			})
			if err != nil {
				t.Fatal(err)
			}
		}
	}
}

func TestWindowsSCMNativeLifecycle(t *testing.T) {
	if os.Getenv("TOPO_TEST_SCM") != "1" {
		t.Skip("requires disposable elevated Windows CI runner")
	}
	name := fmt.Sprintf("Topophany-CI-%d", os.Getpid())
	exe, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	// The service account cannot traverse the Go build directory. Copy only
	// the synthetic test binary into a fresh runner-owned readable directory.
	dir := t.TempDir()
	binary := filepath.Join(dir, "scm-test.exe")
	b, err := os.ReadFile(exe)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(binary, b, 0700); err != nil {
		t.Fatal(err)
	}
	call := func(args ...string) string {
		t.Helper()
		ctx, cancel := context.WithTimeout(t.Context(), time.Minute)
		defer cancel()
		out, err := exec.CommandContext(ctx, "sc.exe", args...).CombinedOutput()
		if err != nil {
			t.Fatalf("sc %v: %v\n%s", args, err, out)
		}
		return string(out)
	}
	// LocalSystem only executes this synthetic helper; production installers
	// are separately checked for their virtual service account policy.
	command := fmt.Sprintf("\"%s\" -test.run=^TestWindowsSCMChild$ -- --topo-scm-test=%s", binary, name)
	call("create", name, "binPath=", command, "start=", "demand")
	defer exec.Command("sc.exe", "delete", name).Run()
	defer exec.Command("sc.exe", "stop", name).Run()
	call("start", name)
	await := func(state string) {
		t.Helper()
		end := time.Now().Add(20 * time.Second)
		for time.Now().Before(end) {
			if strings.Contains(call("query", name), state) {
				return
			}
			time.Sleep(100 * time.Millisecond)
		}
		t.Fatal("SCM never reached", state)
	}
	await("RUNNING")
	call("stop", name)
	await("STOPPED")
}
