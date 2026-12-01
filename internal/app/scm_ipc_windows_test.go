package app

import (
	"context"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"syscall"
	"testing"
	"time"

	"github.com/WhitenWhiten/topophany/internal/secure"
)

func TestWindowsSCMIPCChild(t *testing.T) {
	var name, data string
	for _, arg := range os.Args {
		if v, ok := strings.CutPrefix(arg, "--ipc-name="); ok {
			name = v
		}
		if v, ok := strings.CutPrefix(arg, "--ipc-data="); ok {
			data = v
		}
	}
	if name == "" {
		return
	}
	err := runWindowsService(context.Background(), name, func(ctx context.Context, ready func()) error {
		unlock, err := secure.Lock(filepath.Join(data, "writer.lock"))
		if err != nil {
			return err
		}
		defer unlock()
		if err := secure.AtomicWrite(filepath.Join(data, "collector-id"), []byte("virtual-service-collector"), 0600); err != nil {
			return err
		}
		ready()
		tick := time.NewTicker(50 * time.Millisecond)
		defer tick.Stop()
		app := App{Err: io.Discard}
		backup := func() (string, error) {
			return publishCollectorBackup(filepath.Join(data, "backups"), time.Now(), func() (func(string) error, error) {
				return func(stage string) error {
					return os.WriteFile(filepath.Join(stage, "collector-id"), []byte("virtual-service-collector"), 0600)
				}, nil
			})
		}
		for {
			select {
			case <-ctx.Done():
				return nil
			case <-tick.C:
				app.completeBackupRequest(data, backup)
				if err := consumeReplica(ctx, data, func(stage string, _ replicaRequest) (historySyncResult, error) {
					raw, err := os.ReadFile(filepath.Join(stage, "collector-id"))
					if err == nil && string(raw) != "source-fixture" {
						err = fmt.Errorf("wrong staged snapshot")
					}
					return historySyncResult{}, err
				}); err != nil {
					return err
				}
			}
		}
	})
	if err != nil {
		t.Fatal(err)
	}
}

func TestWindowsSCMIPC(t *testing.T) {
	if os.Getenv("TOPO_TEST_SCM") != "1" {
		t.Skip("requires disposable elevated Windows CI runner")
	}
	ctx, cancel := context.WithTimeout(t.Context(), 90*time.Second)
	defer cancel()
	name := fmt.Sprintf("Topophany-IPC-CI-%d", os.Getpid())
	dir := t.TempDir()
	original, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	raw, err := os.ReadFile(original)
	if err != nil {
		t.Fatal(err)
	}
	binary := filepath.Join(dir, "ipc.test.exe")
	if err := os.WriteFile(binary, raw, 0700); err != nil {
		t.Fatal(err)
	}
	sc := func(args ...string) {
		t.Helper()
		if out, err := exec.CommandContext(ctx, "sc.exe", args...).CombinedOutput(); err != nil {
			t.Fatalf("SCM %v: %v\n%s", args, err, out)
		}
	}
	command := fmt.Sprintf("\"%s\" -test.run=^TestWindowsSCMIPCChild$ -- --ipc-name=%s \"--ipc-data=%s\"", binary, name, dir)
	sc("create", name, "binPath=", command, "start=", "demand", "obj=", "NT SERVICE\\"+name)
	defer exec.Command("sc.exe", "delete", name).Run()
	defer exec.Command("sc.exe", "stop", name).Run()
	sid, _, _, err := syscall.LookupSID("", "NT SERVICE\\"+name)
	if err != nil {
		t.Fatal(err)
	}
	peer, err := sid.String()
	if err != nil {
		t.Fatal(err)
	}
	current, err := ipcCurrentSID()
	if err != nil {
		t.Fatal(err)
	}
	for _, path := range []string{dir, binary} {
		file, err := ipcOpen(path, true)
		if err != nil {
			t.Fatal(err)
		}
		info, _ := file.Stat()
		err = ipcGrant(file, current, peer, info.IsDir())
		file.Close()
		if err != nil {
			t.Fatal(err)
		}
	}
	sc("start", name)
	// The actual virtual account owns these files; the administrator must read
	// them through the narrowly scoped peer-owner/DACL check.
	started := time.Now().Add(15 * time.Second)
	for {
		id, readErr := readCollectorIPC(dir, filepath.Join(dir, "collector-id"))
		if readErr == nil && string(id) == "virtual-service-collector" {
			break
		}
		if time.Now().After(started) {
			t.Fatal("administrator cannot read service identity", string(id), readErr)
		}
		time.Sleep(50 * time.Millisecond)
	}
	receipt, err := awaitLiveBackup(ctx, dir, 20*time.Second)
	if err != nil || receipt.Code != "" {
		t.Fatal("service could not consume administrator backup request", receipt, err)
	}
	if raw, err := os.ReadFile(filepath.Join(receipt.Path, "collector-id")); err != nil || string(raw) != "virtual-service-collector" {
		t.Fatal("administrator could not read the service snapshot", string(raw), err)
	}
	stage, err := os.MkdirTemp(dir, ".replica-stage-")
	if err != nil {
		t.Fatal(err)
	}
	defer os.RemoveAll(stage)
	if err := secure.AtomicWrite(filepath.Join(stage, "collector-id"), []byte("source-fixture"), 0600); err != nil {
		t.Fatal(err)
	}
	id, err := secure.Token()
	if err != nil {
		t.Fatal(err)
	}
	if _, err := submitReplica(ctx, dir, stage, replicaRequest{ID: id}, 20*time.Second); err != nil {
		t.Fatal("virtual service cannot consume/acknowledge staged replica", err)
	}
	end := time.Now().Add(5 * time.Second)
	for time.Now().Before(end) {
		if _, err := os.Stat(filepath.Join(dir, replicaInbox)); os.IsNotExist(err) {
			sc("stop", name)
			until := time.Now().Add(15 * time.Second)
			for time.Now().Before(until) {
				out, _ := exec.CommandContext(ctx, "sc.exe", "query", name).CombinedOutput()
				if strings.Contains(string(out), "STOPPED") {
					return
				}
				time.Sleep(50 * time.Millisecond)
			}
			t.Fatal("service did not finish graceful shutdown")
		}
		time.Sleep(20 * time.Millisecond)
	}
	t.Fatal("virtual service could not clean replica inbox")
}
