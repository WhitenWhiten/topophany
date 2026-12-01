package probe

import (
	"bytes"
	"context"
	"encoding/binary"
	"net/netip"
	"syscall"
	"time"
	"unsafe"
)

var (
	icmpOpen4 = hostIPHelper.NewProc("IcmpCreateFile")
	icmpOpen6 = hostIPHelper.NewProc("Icmp6CreateFile")
	icmpClose = hostIPHelper.NewProc("IcmpCloseHandle")
	icmpSend4 = hostIPHelper.NewProc("IcmpSendEcho2Ex")
	icmpSend6 = hostIPHelper.NewProc("Icmp6SendEcho2")
	// A canceled Go check can return while IP Helper completes its bounded
	// call. The slots bound how many such calls can retain native buffers.
	icmpCalls = make(chan struct{}, 32)
)

func nativeICMP(ctx context.Context, ip, bind netip.Addr, nonce []byte) (bool, error) {
	select {
	case icmpCalls <- struct{}{}:
	case <-ctx.Done():
		return true, fail("icmp", ctx.Err())
	}
	if err := ctx.Err(); err != nil {
		<-icmpCalls
		return true, fail("icmp", err)
	}
	wait := 5 * time.Second
	if deadline, ok := ctx.Deadline(); ok {
		wait = min(time.Until(deadline), 5*time.Minute)
	}
	result := make(chan error, 1)
	go func() {
		defer func() { <-icmpCalls }()
		result <- windowsEcho(ip, bind, nonce, uintptr(max(1, wait.Milliseconds())))
	}()
	select {
	case err := <-result:
		return true, err
	case <-ctx.Done():
		return true, fail("icmp", ctx.Err())
	}
}

func windowsEcho(ip, bind netip.Addr, nonce []byte, millis uintptr) error {
	open := icmpOpen4
	if ip.Is6() {
		open = icmpOpen6
	}
	handle, _, _ := open.Call()
	if handle == ^uintptr(0) {
		return local("icmp", "raw_socket_unavailable")
	}
	defer icmpClose.Call(handle)
	var reply [512]byte
	if ip.Is4() {
		src, dst := bind.As4(), ip.As4()
		n, _, err := icmpSend4.Call(handle, 0, 0, 0, uintptr(binary.LittleEndian.Uint32(src[:])), uintptr(binary.LittleEndian.Uint32(dst[:])), uintptr(unsafe.Pointer(&nonce[0])), uintptr(len(nonce)), 0, uintptr(unsafe.Pointer(&reply[0])), uintptr(len(reply)), millis)
		if err := windowsEchoStatus(n, err, reply[4:8]); err != nil {
			return err
		}
		// IP Helper's two IPv4 reply layouts share the first three DWORDs
		// and the payload size. The returned buffer owns the nonce bytes.
		if !bytes.Equal(reply[:4], dst[:]) || int(binary.LittleEndian.Uint16(reply[12:14])) != len(nonce) || !bytes.Contains(reply[28:], nonce) {
			return &failure{Stage: "icmp", Code: "payload_mismatch"}
		}
		return nil
	}
	srcZone, srcErr := icmpZone(bind.Zone())
	dstZone, dstErr := icmpZone(ip.Zone())
	if srcErr != nil || dstErr != nil {
		return local("icmp", "invalid_icmp_zone")
	}
	src := syscall.RawSockaddrInet6{Family: syscall.AF_INET6, Addr: bind.As16(), Scope_id: srcZone}
	dst := syscall.RawSockaddrInet6{Family: syscall.AF_INET6, Addr: ip.As16(), Scope_id: dstZone}
	n, _, err := icmpSend6.Call(handle, 0, 0, 0, uintptr(unsafe.Pointer(&src)), uintptr(unsafe.Pointer(&dst)), uintptr(unsafe.Pointer(&nonce[0])), uintptr(len(nonce)), 0, uintptr(unsafe.Pointer(&reply[0])), uintptr(len(reply)), millis)
	if err := windowsEchoStatus(n, err, reply[28:32]); err != nil {
		return err
	}
	// IPV6_ADDRESS_EX packs the address immediately after the 2-byte port and 4-byte flow information.
	if !bytes.Equal(reply[6:22], dst.Addr[:]) || !bytes.Equal(reply[36:36+len(nonce)], nonce) {
		return &failure{Stage: "icmp", Code: "payload_mismatch"}
	}
	return nil
}

func windowsEchoStatus(count uintptr, err error, statusBytes []byte) error {
	status := binary.LittleEndian.Uint32(statusBytes)
	if count == 0 {
		raw, _ := err.(syscall.Errno)
		status = uint32(raw)
	}
	switch status {
	case 0:
		if count != 0 {
			return nil
		}
	case 11010, 1460:
		return &failure{Stage: "icmp", Code: "timeout"}
	case 11002, 11003, 11004, 11005, 11013, 11014, 11040, 11041:
		return &failure{Stage: "icmp", Code: "unreachable"}
	case 5:
		return local("icmp", "raw_socket_permission_required")
	}
	return local("icmp", "raw_socket_unavailable")
}
