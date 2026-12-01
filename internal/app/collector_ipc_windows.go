package app

import (
	"context"
	"errors"
	"io"
	"os"
	"path/filepath"
	"strings"
	"syscall"

	"github.com/WhitenWhiten/topophany/internal/secure"
)

func ipcOpen(path string, write bool) (*os.File, error) {
	name, err := syscall.UTF16PtrFromString(path)
	if err != nil {
		return nil, err
	}
	access := uint32(syscall.GENERIC_READ)
	if write {
		access |= 0x000C0000 // WRITE_DAC | WRITE_OWNER
	}
	share := uint32(syscall.FILE_SHARE_READ | syscall.FILE_SHARE_WRITE)
	if !write {
		share |= syscall.FILE_SHARE_DELETE
	}
	handle, err := syscall.CreateFile(name, access, share, nil, syscall.OPEN_EXISTING, syscall.FILE_FLAG_OPEN_REPARSE_POINT|syscall.FILE_FLAG_BACKUP_SEMANTICS, 0)
	if err != nil {
		return nil, err
	}
	file := os.NewFile(uintptr(handle), path)
	if err := ipcCheckHandle(file); err != nil {
		file.Close()
		return nil, err
	}
	return file, nil
}

// Root.Open supplies a confined reference handle. The native writable handle
// must name that same object before any ACL is changed; retaining it without
// delete sharing pins each directory and file through the authorization pass.
func ipcRootOpen(root *os.Root, name string, write bool) (*os.File, error) {
	info, err := root.Lstat(name)
	if err != nil {
		return nil, err
	}
	if info.Mode()&os.ModeSymlink != 0 {
		return nil, errors.New("collector IPC cannot follow links")
	}
	base, err := root.Open(name)
	if err != nil {
		return nil, err
	}
	actual, err := base.Stat()
	if err != nil || !os.SameFile(info, actual) {
		base.Close()
		return nil, errors.New("collector IPC changed during open")
	}
	if err := ipcCheckHandle(base); err != nil {
		base.Close()
		return nil, err
	}
	if !write {
		return base, nil
	}
	defer base.Close()
	file, err := ipcOpen(filepath.Join(root.Name(), name), true)
	if err != nil {
		return nil, err
	}
	reopened, err := file.Stat()
	if err != nil || !os.SameFile(actual, reopened) {
		file.Close()
		return nil, errors.New("collector IPC changed before authorization")
	}

	return file, nil
}
func ipcCheckHandle(file *os.File) error {
	var info syscall.ByHandleFileInformation
	if err := syscall.GetFileInformationByHandle(syscall.Handle(file.Fd()), &info); err != nil {
		return err
	}
	if info.FileAttributes&syscall.FILE_ATTRIBUTE_REPARSE_POINT != 0 {
		return errors.New("collector IPC path is a reparse point")
	}
	if info.FileAttributes&syscall.FILE_ATTRIBUTE_DIRECTORY == 0 && info.NumberOfLinks != 1 {
		return errors.New("collector IPC refuses hard-linked files")
	}
	return nil
}

// Protect a newly created staging directory through its handle. A virtual
// service account can open its data directory even when it cannot inspect
// the ancestors of that directory.
func restrictCollectorStage(ctx context.Context, path string) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	root, err := os.OpenRoot(filepath.Dir(path))
	if err != nil {
		return err
	}
	defer root.Close()
	dir, err := ipcRootOpen(root, filepath.Base(path), true)
	if err != nil {
		return err
	}
	defer dir.Close()
	info, err := dir.Stat()
	if err != nil {
		return err
	}
	if !info.IsDir() {
		return errors.New("collector staging path must be a directory")
	}
	current, err := ipcCurrentSID()
	if err != nil {
		return err
	}
	acl, err := ipcSecurityInfo(dir)
	if err != nil {
		return err
	}
	if acl.owner != current && acl.owner != "S-1-5-18" && acl.owner != "S-1-5-32-544" {
		return errors.New("collector staging directory belongs to another account")
	}
	return ipcGrant(dir, current, current, true)
}

func ipcPath(data, path string) (string, string, error) {
	data, err := filepath.Abs(data)
	if err != nil {
		return "", "", err
	}
	if strings.HasPrefix(data, `\\`) {
		return "", "", errors.New("collector IPC requires a local data volume")
	}
	path, err = filepath.Abs(path)
	if err != nil {
		return "", "", err
	}
	rel, err := filepath.Rel(data, path)
	if err != nil || rel == "." || filepath.IsAbs(rel) || rel == ".." || strings.HasPrefix(rel, ".."+string(os.PathSeparator)) {
		return "", "", errors.New("collector IPC must be inside its data directory")
	}
	for p := path; ; p = filepath.Dir(p) {
		info, err := os.Lstat(p)
		if err != nil {
			return "", "", err
		}
		if attr, ok := info.Sys().(*syscall.Win32FileAttributeData); info.Mode()&os.ModeSymlink != 0 || ok && attr.FileAttributes&syscall.FILE_ATTRIBUTE_REPARSE_POINT != 0 {
			return "", "", errors.New("collector IPC path contains a reparse point")
		}
		if filepath.Dir(p) == p {
			break
		}
	}
	return data, path, nil
}

// The lock's owner is accepted only when the protected data DACL independently
// limits access to that exact virtual account, the caller, SYSTEM and admins.
// An arbitrary S-1-5-80 SID on an otherwise untrusted file is never sufficient.
func ipcPeer(root *os.Root, current string) (string, error) {
	marker, err := ipcRootOpen(root, "writer.lock", false)
	if err != nil {
		return "", err
	}
	defer marker.Close()
	info, err := marker.Stat()
	if err != nil {
		return "", err
	}
	if !info.Mode().IsRegular() {
		return "", errors.New("collector writer marker must be regular")
	}
	lockACL, err := ipcSecurityInfo(marker)
	if err != nil {
		return "", err
	}
	peer := lockACL.owner
	if peer != current && peer != "S-1-5-18" && peer != "S-1-5-32-544" {
		parts := strings.Split(peer, "-")
		if !strings.HasPrefix(peer, "S-1-5-80-") || len(parts) != 9 {
			return "", errors.New("collector writer is not a virtual service account")
		}
	}
	if err := lockACL.validate(current, peer); err != nil {
		return "", err
	}
	dir, err := ipcRootOpen(root, ".", false)
	if err != nil {
		return "", err
	}
	defer dir.Close()
	acl, err := ipcSecurityInfo(dir)
	if err != nil {
		return "", err
	}
	if !acl.protected && peer != current {
		return "", errors.New("collector data DACL must be protected")
	}
	if err := acl.validate(current, peer); err != nil {
		return "", err
	}
	return peer, nil
}
func prepareCollectorIPC(ctx context.Context, data, path string) error {
	data, path, err := ipcPath(data, path)
	if err != nil {
		return err
	}
	root, err := os.OpenRoot(data)
	if err != nil {
		return err
	}
	defer root.Close()
	current, err := ipcCurrentSID()
	if err != nil {
		return err
	}
	peer, err := ipcPeer(root, current)
	if err != nil {
		return err
	}
	name, err := filepath.Rel(data, path)
	if err != nil {
		return err
	}
	var files []*os.File
	defer func() {
		for _, file := range files {
			file.Close()
		}
	}()
	var collect func(string) error
	collect = func(name string) error {
		if err := ctx.Err(); err != nil {
			return err
		}
		if len(files) >= 1024 {
			return errors.New("collector IPC tree exceeds its file budget")
		}
		file, err := ipcRootOpen(root, name, true)
		if err != nil {
			return err
		}
		files = append(files, file)
		acl, err := ipcSecurityInfo(file)
		if err != nil {
			return err
		}
		if err := acl.validate(current, peer); err != nil {
			return err
		}
		info, err := file.Stat()
		if err != nil {
			return err
		}
		if info.IsDir() {
			for {
				entries, err := file.ReadDir(128)
				if err != nil && err != io.EOF {
					return err
				}
				for _, entry := range entries {
					if err := collect(filepath.Join(name, entry.Name())); err != nil {
						return err
					}
				}
				if err == io.EOF {
					break
				}
			}
		}
		return nil
	}
	if err := collect(name); err != nil {
		return err
	}
	// All ancestors and objects stay open without FILE_SHARE_DELETE, so no
	// rename/junction substitution can redirect the authorization pass.
	for i := len(files) - 1; i >= 0; i-- {
		if err := ctx.Err(); err != nil {
			return err
		}
		info, err := files[i].Stat()
		if err != nil {
			return err
		}
		if err := ipcGrant(files[i], current, peer, info.IsDir()); err != nil {
			return err
		}
	}
	return nil
}
func readCollectorIPC(data, path string) ([]byte, error) {
	if raw, err := secure.PrivateRead(path); err == nil || errors.Is(err, os.ErrNotExist) {
		return raw, err
	}
	data, path, err := ipcPath(data, path)
	if err != nil {
		return nil, err
	}
	current, err := ipcCurrentSID()
	if err != nil {
		return nil, err
	}
	root, err := os.OpenRoot(data)
	if err != nil {
		return nil, err
	}
	defer root.Close()
	peer, err := ipcPeer(root, current)
	if err != nil {
		return nil, err
	}
	rel, err := filepath.Rel(data, path)
	if err != nil {
		return nil, err
	}
	file, err := ipcRootOpen(root, rel, false)
	if err != nil {
		return nil, err
	}
	defer file.Close()
	info, err := file.Stat()
	if err != nil {
		return nil, err
	}
	if !info.Mode().IsRegular() {
		return nil, errors.New("collector IPC receipt must be regular")
	}
	acl, err := ipcSecurityInfo(file)
	if err != nil {
		return nil, err
	}
	if err := acl.validate(current, peer); err != nil {
		return nil, err
	}
	raw, err := io.ReadAll(io.LimitReader(file, (16<<10)+1))
	if len(raw) > 16<<10 {
		return nil, errors.New("collector IPC receipt exceeds 16 KiB")
	}
	return raw, err
}
