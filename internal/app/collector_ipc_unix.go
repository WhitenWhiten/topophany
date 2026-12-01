//go:build !windows

package app

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"syscall"

	"github.com/WhitenWhiten/topophany/internal/bootstrap"
	"github.com/WhitenWhiten/topophany/internal/secure"
)

func readCollectorIPC(_ string, path string) ([]byte, error) { return secure.PrivateRead(path) }

func restrictCollectorStage(ctx context.Context, path string) error {
	return bootstrap.RestrictPrivateDirectory(ctx, path)
}

// The writer's private lock is created by the service account. Root may hand
// newly created IPC objects to that account without opening group/world access.
// An ordinary operator must invoke the command as the collector account.
func prepareCollectorIPC(ctx context.Context, data, path string) error {
	absoluteData, err := filepath.Abs(data)
	if err != nil {
		return err
	}
	absolutePath, err := filepath.Abs(path)
	if err != nil {
		return err
	}
	relative, err := filepath.Rel(absoluteData, absolutePath)
	if err != nil || relative == "." || relative == ".." || strings.HasPrefix(relative, ".."+string(os.PathSeparator)) || filepath.IsAbs(relative) {
		return errors.New("collector IPC must be inside its data directory")
	}
	data, path = absoluteData, absolutePath
	directory, err := os.Lstat(data)
	if err != nil {
		return err
	}
	if !directory.IsDir() || directory.Mode().Perm()&0022 != 0 {
		return errors.New("collector IPC requires a non-symlink data directory without group/world writes")
	}
	marker, err := os.Lstat(filepath.Join(data, "writer.lock"))
	if err != nil {
		return err
	}
	owner, ok := marker.Sys().(*syscall.Stat_t)
	if !ok || !marker.Mode().IsRegular() || marker.Mode().Perm()&0077 != 0 {
		return errors.New("collector IPC requires a private regular writer.lock")
	}
	if os.Geteuid() != 0 && uint32(os.Geteuid()) != owner.Uid {
		return errors.New("run backup/sync as the collector service account or root")
	}
	info, err := os.Lstat(path)
	if err != nil {
		return err
	}
	if !info.IsDir() && !info.Mode().IsRegular() {
		return errors.New("collector IPC cannot transfer a link or special file")
	}
	// Open the staging root once. Every child is opened relative to this handle;
	// directory names cannot redirect traversal after ownership is transferred.
	rootPath, name := filepath.Dir(path), filepath.Base(path)
	if info.IsDir() {
		rootPath, name = path, "."
	}
	rootInfo, err := os.Lstat(rootPath)
	if err != nil {
		return err
	}
	if !rootInfo.IsDir() {
		return errors.New("collector IPC parent must be a directory")
	}
	root, err := os.OpenRoot(rootPath)
	if err != nil {
		return err
	}
	defer root.Close()
	anchor, err := root.Stat(".")
	if err != nil {
		return err
	}
	expected := rootInfo
	if !os.SameFile(expected, anchor) {
		return errors.New("collector IPC directory changed during opening")
	}

	var transfer func(string) error
	transfer = func(name string) error {
		if err := ctx.Err(); err != nil {
			return err
		}
		st, err := root.Lstat(name)
		if err != nil {
			return err
		}
		if !st.IsDir() && !st.Mode().IsRegular() {
			return errors.New("collector IPC contains a link or special file")
		}
		f, err := root.Open(name)
		if err != nil {
			return err
		}
		defer f.Close()
		opened, err := f.Stat()
		if err != nil {
			return err
		}
		if !os.SameFile(st, opened) {
			return errors.New("collector IPC changed during ownership transfer")
		}
		identity, ok := opened.Sys().(*syscall.Stat_t)
		if !ok || !st.IsDir() && identity.Nlink != 1 {
			return errors.New("collector IPC requires single-link private files")
		}
		if identity.Uid != uint32(os.Geteuid()) && identity.Uid != owner.Uid {
			return errors.New("collector IPC object belongs to an unrelated account")
		}
		if st.IsDir() {
			entries, err := f.ReadDir(-1)
			if err != nil {
				return err
			}
			for _, entry := range entries {
				if err := transfer(filepath.Join(name, entry.Name())); err != nil {
					return err
				}
			}
		}
		if identity.Uid != owner.Uid {
			if err := f.Chown(int(owner.Uid), int(owner.Gid)); err != nil {
				return fmt.Errorf("handoff collector IPC ownership: %w", err)
			}
		}
		mode := os.FileMode(0600)
		if st.IsDir() {
			mode = 0700
		}
		if err := f.Chmod(mode); err != nil {
			return err
		}
		return f.Sync()
	}
	return transfer(name)
}
