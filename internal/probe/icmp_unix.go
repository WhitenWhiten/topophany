//go:build linux || darwin

package probe

import (
	"net"
	"net/netip"
	"os"
	"runtime"
	"syscall"
)

func datagramICMP(network, bind string) (net.PacketConn, error) {
	ip, err := netip.ParseAddr(bind)
	if err != nil {
		return nil, err
	}
	family, protocol := syscall.AF_INET, syscall.IPPROTO_ICMP
	var addr syscall.Sockaddr
	if network == "ip6:ipv6-icmp" {
		family, protocol = syscall.AF_INET6, syscall.IPPROTO_ICMPV6
		zone, err := icmpZone(ip.Zone())
		if err != nil {
			return nil, err
		}
		addr = &syscall.SockaddrInet6{Addr: ip.As16(), ZoneId: zone}
	} else {
		addr = &syscall.SockaddrInet4{Addr: ip.As4()}
	}
	syscall.ForkLock.RLock()
	fd, err := syscall.Socket(family, syscall.SOCK_DGRAM, protocol)
	if err == nil {
		syscall.CloseOnExec(fd)
	}
	syscall.ForkLock.RUnlock()
	if err != nil {
		return nil, err
	}
	f := os.NewFile(uintptr(fd), "icmp")
	defer f.Close()
	if err := syscall.Bind(fd, addr); err != nil {
		return nil, err
	}
	c, err := net.FilePacketConn(f)
	if err != nil {
		return nil, err
	}
	return icmpDatagramConn{PacketConn: c, kernelID: runtime.GOOS == "linux"}, nil
}
