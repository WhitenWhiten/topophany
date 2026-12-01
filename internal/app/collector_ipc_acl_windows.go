package app

import (
	"errors"
	"fmt"
	"os"
	"runtime"
	"syscall"
	"unsafe"
)

var ipcSecurity = syscall.NewLazyDLL("advapi32.dll")
var ipcGetSecurityInfo = ipcSecurity.NewProc("GetSecurityInfo")
var ipcGetACE = ipcSecurity.NewProc("GetAce")
var ipcGetControl = ipcSecurity.NewProc("GetSecurityDescriptorControl")
var ipcConvertDescriptor = ipcSecurity.NewProc("ConvertStringSecurityDescriptorToSecurityDescriptorW")
var ipcGetOwner = ipcSecurity.NewProc("GetSecurityDescriptorOwner")
var ipcGetDACL = ipcSecurity.NewProc("GetSecurityDescriptorDacl")
var ipcSetSecurityInfo = ipcSecurity.NewProc("SetSecurityInfo")

type ipcACL struct {
	revision, padding       byte
	size, entries, padding2 uint16
}
type ipcACE struct {
	kind, flags    byte
	size           uint16
	mask, sidStart uint32
}
type ipcDescriptor struct {
	owner     string
	allowed   []string
	protected bool
}

func ipcCurrentSID() (string, error) {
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
}
func ipcSecurityInfo(file *os.File) (ipcDescriptor, error) {
	var result ipcDescriptor
	var owner *syscall.SID
	var acl *ipcACL
	var descriptor syscall.Handle
	code, _, _ := ipcGetSecurityInfo.Call(file.Fd(), 1, 5, uintptr(unsafe.Pointer(&owner)), 0, uintptr(unsafe.Pointer(&acl)), 0, uintptr(unsafe.Pointer(&descriptor)))
	runtime.KeepAlive(file)
	if code != 0 {
		return result, syscall.Errno(code)
	}
	defer syscall.LocalFree(descriptor)
	if owner == nil || acl == nil {
		return result, errors.New("collector IPC requires an owner and restrictive DACL")
	}
	var err error
	result.owner, err = owner.String()
	if err != nil {
		return result, err
	}
	var control uint16
	var revision uint32
	ok, _, err := ipcGetControl.Call(uintptr(descriptor), uintptr(unsafe.Pointer(&control)), uintptr(unsafe.Pointer(&revision)))
	if ok == 0 {
		return result, err
	}
	result.protected = control&0x1000 != 0
	for i := 0; i < int(acl.entries); i++ {
		var ace *ipcACE
		ok, _, err := ipcGetACE.Call(uintptr(unsafe.Pointer(acl)), uintptr(i), uintptr(unsafe.Pointer(&ace)))
		if ok == 0 {
			return result, err
		}
		if ace.flags&8 != 0 || ace.kind == 1 || ace.kind == 6 || ace.kind == 10 || ace.kind == 12 {
			continue
		}
		if ace.kind != 0 || ace.size < 16 {
			return result, errors.New("unsupported collector IPC access rule")
		}
		sid, err := (*syscall.SID)(unsafe.Pointer(&ace.sidStart)).String()
		if err != nil {
			return result, err
		}
		result.allowed = append(result.allowed, sid)
	}
	return result, nil
}
func (d ipcDescriptor) validate(current, peer string) error {
	trusted := func(sid string) bool {
		return sid == current || sid == "S-1-5-18" || sid == "S-1-5-32-544" || peer != "" && sid == peer
	}
	if !trusted(d.owner) {
		return errors.New("collector IPC owner is not the collector or administrator")
	}
	for _, sid := range d.allowed {
		if !trusted(sid) {
			return errors.New("collector IPC grants access to an unrelated account")
		}
	}
	return nil
}
func ipcGrant(file *os.File, current, peer string, directory bool) error {
	flags := ""
	if directory {
		flags = "OICI"
	}
	sddl := "D:P"
	grantCurrent := current
	if peer != current {
		sddl = "O:BAD:P"
		grantCurrent = ""
	}
	seen := map[string]bool{}
	for _, sid := range []string{grantCurrent, "S-1-5-18", "S-1-5-32-544", peer} {
		if sid == "" || seen[sid] {
			continue
		}
		seen[sid] = true
		sddl += "(A;" + flags + ";FA;;;" + sid + ")"
	}
	encoded, err := syscall.UTF16PtrFromString(sddl)
	if err != nil {
		return err
	}
	var descriptor syscall.Handle
	ok, _, err := ipcConvertDescriptor.Call(uintptr(unsafe.Pointer(encoded)), 1, uintptr(unsafe.Pointer(&descriptor)), 0)
	if ok == 0 {
		return err
	}
	defer syscall.LocalFree(descriptor)
	var present, defaulted uint32
	var acl uintptr
	ok, _, err = ipcGetDACL.Call(uintptr(descriptor), uintptr(unsafe.Pointer(&present)), uintptr(unsafe.Pointer(&acl)), uintptr(unsafe.Pointer(&defaulted)))
	if ok == 0 || present == 0 {
		return fmt.Errorf("build collector IPC DACL: %w", err)
	}
	var owner uintptr
	flagsSet := uintptr(0x80000004)
	if peer != current {
		ok, _, err = ipcGetOwner.Call(uintptr(descriptor), uintptr(unsafe.Pointer(&owner)), uintptr(unsafe.Pointer(&defaulted)))
		if ok == 0 || owner == 0 {
			return fmt.Errorf("build collector IPC owner: %w", err)
		}
		flagsSet |= 1
	}
	code, _, _ := ipcSetSecurityInfo.Call(file.Fd(), 1, flagsSet, owner, 0, acl, 0)
	runtime.KeepAlive(file)
	if code != 0 {
		return syscall.Errno(code)
	}
	return nil
}
