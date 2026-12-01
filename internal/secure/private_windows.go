package secure

import (
	"crypto/rand"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"sync"
	"syscall"
	"unsafe"
)

const (
	securityFileObject = 1
	securityOwner      = 0x1
	securityDACL       = 0x4
	accessAllowedACE   = 0
	inheritOnlyACE     = 0x08
)

var (
	aclAPI                    = syscall.NewLazyDLL("advapi32.dll")
	getSecurityInfo           = aclAPI.NewProc("GetSecurityInfo")
	getACE                    = aclAPI.NewProc("GetAce")
	convertSecurityDescriptor = aclAPI.NewProc("ConvertStringSecurityDescriptorToSecurityDescriptorW")
)

type fileACL struct {
	revision, padding1      byte
	size, entries, padding2 uint16
}

type fileACE struct {
	kind, flags byte
	size        uint16
	mask        uint32
	sidStart    uint32
}

var privateFileUser = sync.OnceValues(func() (string, error) {
	token, err := syscall.OpenCurrentProcessToken()
	if err != nil {
		return "", err
	}
	defer token.Close()
	user, err := token.GetTokenUser()
	if err != nil {
		return "", err
	}
	return user.User.Sid.String()
})

func checkPrivateFile(file *os.File, _ os.FileInfo) error {
	user, err := privateFileUser()
	if err != nil {
		return fmt.Errorf("get current user SID: %w", err)
	}
	var owner *syscall.SID
	var acl *fileACL
	var descriptor syscall.Handle
	code, _, _ := getSecurityInfo.Call(file.Fd(), securityFileObject, securityOwner|securityDACL,
		uintptr(unsafe.Pointer(&owner)), 0, uintptr(unsafe.Pointer(&acl)), 0, uintptr(unsafe.Pointer(&descriptor)))
	runtime.KeepAlive(file)
	if code != 0 {
		return fmt.Errorf("read credential owner and DACL: %w", syscall.Errno(code))
	}
	defer syscall.LocalFree(descriptor)
	trusted := func(sid *syscall.SID) bool {
		if sid == nil {
			return false
		}
		id, err := sid.String()
		return err == nil && (id == user || id == "S-1-5-18" || id == "S-1-5-32-544")
	}
	if !trusted(owner) || acl == nil {
		return errors.New("credential requires a trusted owner and a restricted Windows DACL")
	}
	for i := range int(acl.entries) {
		var ace *fileACE
		ok, _, err := getACE.Call(uintptr(unsafe.Pointer(acl)), uintptr(i), uintptr(unsafe.Pointer(&ace)))
		if ok == 0 {
			return fmt.Errorf("read credential access rule: %w", err)
		}
		// These rules grant nothing on the file itself.
		if ace.flags&inheritOnlyACE != 0 || ace.kind == 1 || ace.kind == 6 || ace.kind == 10 || ace.kind == 12 {
			continue
		}
		// File grants normally use ACCESS_ALLOWED_ACE. Fail closed for
		// object-specific or conditional grants we cannot interpret.
		if ace.kind != accessAllowedACE || ace.size < 16 || !trusted((*syscall.SID)(unsafe.Pointer(&ace.sidStart))) {
			return errors.New("credential DACL must grant access only to the current user, SYSTEM and Administrators")
		}
	}
	return nil
}

// Attach the DACL at creation. Publishing a replacement never exposes its
// bytes under a permissive inherited DACL, even briefly.
func createWriteTemp(dir string, mode os.FileMode) (*os.File, error) {
	if mode.Perm()&0077 != 0 {
		return os.CreateTemp(dir, ".topophany-*")
	}
	user, err := privateFileUser()
	if err != nil {
		return nil, err
	}
	dacl := "D:P(A;;FA;;;SY)(A;;FA;;;BA)"
	if user != "S-1-5-18" && user != "S-1-5-32-544" {
		dacl += "(A;;FA;;;" + user + ")"
	}
	file, err := createTempWithDACL(dir, dacl)
	if err != nil {
		return nil, err
	}
	if err := CheckPrivateFile(file); err != nil {
		file.Close()
		os.Remove(file.Name())
		return nil, err
	}
	return file, nil
}

func createTempWithDACL(dir, dacl string) (*os.File, error) {
	encoded, err := syscall.UTF16PtrFromString(dacl)
	if err != nil {
		return nil, err
	}
	var descriptor syscall.Handle
	ok, _, err := convertSecurityDescriptor.Call(uintptr(unsafe.Pointer(encoded)), 1, uintptr(unsafe.Pointer(&descriptor)), 0)
	if ok == 0 {
		return nil, fmt.Errorf("make credential DACL: %w", err)
	}
	defer syscall.LocalFree(descriptor)
	protection := syscall.SecurityAttributes{SecurityDescriptor: uintptr(descriptor)}
	protection.Length = uint32(unsafe.Sizeof(protection))
	for range 8 {
		name := filepath.Join(dir, ".topophany-"+rand.Text())
		path, err := filepath.Abs(name)
		if err != nil {
			return nil, err
		}
		if !strings.HasPrefix(path, `\\?\`) {
			if hostPath, ok := strings.CutPrefix(path, `\\`); ok {
				path = `\\?\UNC\` + hostPath
			} else {
				path = `\\?\` + path
			}
		}
		utf16, err := syscall.UTF16PtrFromString(path)
		if err != nil {
			return nil, err
		}
		handle, err := syscall.CreateFile(utf16, syscall.GENERIC_READ|syscall.GENERIC_WRITE,
			syscall.FILE_SHARE_READ|syscall.FILE_SHARE_WRITE|syscall.FILE_SHARE_DELETE,
			&protection, syscall.CREATE_NEW, syscall.FILE_ATTRIBUTE_NORMAL, 0)
		if err == nil {
			return os.NewFile(uintptr(handle), name), nil
		}
		if !errors.Is(err, os.ErrExist) {
			return nil, &os.PathError{Op: "create private file", Path: name, Err: err}
		}
	}
	return nil, errors.New("could not create a unique private file")
}
