//go:build linux || darwin

package app

import (
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"syscall"
	"testing"
)

func TestCollectorIPCRefusesLinks(t *testing.T) {
	data := t.TempDir()
	if err := os.WriteFile(filepath.Join(data, "writer.lock"), nil, 0600); err != nil {
		t.Fatal(err)
	}
	stage := filepath.Join(data, "stage")
	if err := os.Mkdir(stage, 0700); err != nil {
		t.Fatal(err)
	}
	secret := filepath.Join(t.TempDir(), "outside")
	if err := os.WriteFile(secret, []byte("private"), 0600); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(secret, filepath.Join(stage, "request.json")); err != nil {
		t.Fatal(err)
	}
	if err := prepareCollectorIPC(context.Background(), data, stage); err == nil {
		t.Fatal("symlink transferred")
	}
	if err := os.Remove(filepath.Join(stage, "request.json")); err != nil {
		t.Fatal(err)
	}
	if err := os.Link(secret, filepath.Join(stage, "request.json")); err != nil {
		t.Fatal(err)
	}
	if err := prepareCollectorIPC(context.Background(), data, stage); err == nil {
		t.Fatal("hardlink transferred")
	}
	if err := prepareCollectorIPC(context.Background(), data, secret); err == nil {
		t.Fatal("outside object transferred")
	}
}

// Run this compiled test as root to exercise a real service UID distinct from
// the administrator issuing both online sync and source/destination backups.
func TestLiveReplicaProcessesSeparateServiceUID(t *testing.T) {
	if os.Geteuid() != 0 {
		t.Skip("requires root to launch isolated service UID")
	}
	testLiveReplicaProcesses(t, func(dir, binary string) func(*exec.Cmd) {
		const uid = 65534
		temp, err := filepath.Abs(os.TempDir())
		if err != nil {
			t.Fatal(err)
		}
		for _, leaf := range []string{dir, filepath.Dir(binary)} {
			parent := filepath.Clean(leaf)
			relative, err := filepath.Rel(temp, parent)
			if err != nil || !filepath.IsLocal(relative) || relative == "." {
				t.Fatalf("fixture outside temporary directory: %s", leaf)
			}
			for parent != temp {
				if err := os.Chmod(parent, 0711); err != nil {
					t.Fatal(err)
				}
				parent = filepath.Dir(parent)
			}
		}
		if err := filepath.Walk(dir, func(path string, info os.FileInfo, err error) error {
			if err != nil {
				return err
			}
			return os.Chown(path, uid, uid)
		}); err != nil {
			t.Fatal(err)
		}
		return func(cmd *exec.Cmd) {
			cmd.Env = append(os.Environ(), "TMPDIR="+filepath.Join(dir, "no-system-temp"))
			cmd.SysProcAttr = &syscall.SysProcAttr{Credential: &syscall.Credential{Uid: uid, Gid: uid}}
		}
	})
}
