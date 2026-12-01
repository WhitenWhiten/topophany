package app

import (
	"os"
	"path/filepath"
	"slices"
	"testing"

	"github.com/WhitenWhiten/topophany/internal/bootstrap"
	"github.com/WhitenWhiten/topophany/internal/secure"
)

const ipcTestServiceSID = "S-1-5-80-111-222-333-444-555"

func TestWindowsCollectorIPCSIDRules(t *testing.T) {
	current, err := ipcCurrentSID()
	if err != nil {
		t.Fatal(err)
	}
	dir := t.TempDir()
	if err := bootstrap.RestrictPrivateDirectory(t.Context(), dir); err != nil {
		t.Fatal(err)
	}
	filePath := filepath.Join(dir, "request.json")
	if err := secure.AtomicWrite(filePath, []byte(`{"ID":"test"}`), 0600); err != nil {
		t.Fatal(err)
	}
	file, err := ipcOpen(filePath, true)
	if err != nil {
		t.Fatal(err)
	}
	defer file.Close()
	// A synthetic unmapped SID exercises real kernel DACL installation without
	// creating a service/account or changing the file's owner. Restore our grant
	// using the same already-open handle before closing it.
	defer func() {
		if err := ipcGrant(file, current, current, false); err != nil {
			t.Error(err)
		}
	}()
	if err := ipcGrant(file, ipcTestServiceSID, ipcTestServiceSID, false); err != nil {
		t.Fatal(err)
	}
	acl, err := ipcSecurityInfo(file)
	if err != nil {
		t.Fatal(err)
	}
	if !acl.protected || len(acl.allowed) != 3 || !slices.Contains(acl.allowed, ipcTestServiceSID) || !slices.Contains(acl.allowed, "S-1-5-18") || !slices.Contains(acl.allowed, "S-1-5-32-544") {
		t.Fatal("unexpected native service DACL", acl)
	}
	acl.owner = ipcTestServiceSID // validate the service-owned receipt policy too
	if err := acl.validate(current, ipcTestServiceSID); err != nil {
		t.Fatal(err)
	}
	if err := acl.validate(current, "S-1-5-80-1-2-3-4-5"); err == nil {
		t.Fatal("receipt accepted another service SID")
	}
	acl.allowed = append(acl.allowed, "S-1-1-0")
	if err := acl.validate(current, ipcTestServiceSID); err == nil {
		t.Fatal("Everyone read grant accepted")
	}
}

func TestWindowsCollectorIPCOwnUserPublication(t *testing.T) {
	data := t.TempDir()
	if err := bootstrap.RestrictPrivateDirectory(t.Context(), data); err != nil {
		t.Fatal(err)
	}
	if err := secure.AtomicWrite(filepath.Join(data, "writer.lock"), nil, 0600); err != nil {
		t.Fatal(err)
	}
	stage := filepath.Join(data, ".replica-stage-test")
	if err := os.Mkdir(stage, 0700); err != nil {
		t.Fatal(err)
	}
	for _, name := range []string{"request.json", "collector-id"} {
		if err := secure.AtomicWrite(filepath.Join(stage, name), []byte("private"), 0600); err != nil {
			t.Fatal(err)
		}
	}
	if err := prepareCollectorIPC(t.Context(), data, stage); err != nil {
		t.Fatal(err)
	}
	for _, name := range []string{"request.json", "collector-id"} {
		if raw, err := readCollectorIPC(data, filepath.Join(stage, name)); err != nil || string(raw) != "private" {
			t.Fatal(string(raw), err)
		}
	}
	if err := prepareCollectorIPC(t.Context(), data, t.TempDir()); err == nil {
		t.Fatal("publication outside collector data accepted")
	}
	// The trusted lock cannot be replaced with a directory or a permissive ACL.
	if err := os.Remove(filepath.Join(data, "writer.lock")); err != nil {
		t.Fatal(err)
	}
	if err := os.Mkdir(filepath.Join(data, "writer.lock"), 0700); err != nil {
		t.Fatal(err)
	}
	if err := prepareCollectorIPC(t.Context(), data, stage); err == nil {
		t.Fatal("nonregular writer identity accepted")
	}
}

func TestWindowsCollectorIPCRejectsHardlinksAndPinsDirectory(t *testing.T) {
	data := t.TempDir()
	if err := bootstrap.RestrictPrivateDirectory(t.Context(), data); err != nil {
		t.Fatal(err)
	}
	if err := secure.AtomicWrite(filepath.Join(data, "writer.lock"), nil, 0600); err != nil {
		t.Fatal(err)
	}
	stage := filepath.Join(data, "stage")
	if err := os.Mkdir(stage, 0700); err != nil {
		t.Fatal(err)
	}
	outside := filepath.Join(t.TempDir(), "outside")
	if err := secure.AtomicWrite(outside, []byte("private"), 0600); err != nil {
		t.Fatal(err)
	}
	if err := os.Link(outside, filepath.Join(stage, "redirect")); err != nil {
		t.Fatal(err)
	}
	if err := prepareCollectorIPC(t.Context(), data, stage); err == nil {
		t.Fatal("hard-linked request tree accepted")
	}
	if err := os.Remove(filepath.Join(stage, "redirect")); err != nil {
		t.Fatal(err)
	}
	root, err := os.OpenRoot(data)
	if err != nil {
		t.Fatal(err)
	}
	defer root.Close()
	pinned, err := ipcRootOpen(root, "stage", true)
	if err != nil {
		t.Fatal(err)
	}
	defer pinned.Close()
	if err := os.Rename(stage, stage+"-moved"); err == nil {
		t.Fatal("authorization handle allowed ancestor replacement")
	}
}
