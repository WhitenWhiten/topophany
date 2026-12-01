package secure

import (
	"net"
	"net/netip"
)

// PeerScope groups mapped IPv4 with IPv4 and all addresses in an IPv6 /64
// together. The peer comes from the socket, independently of HTTP headers.
func PeerScope(addr net.Addr) string {
	ip := PeerIP(addr).WithZone("")
	if !ip.IsValid() {
		return "unknown"
	}
	if ip.Is6() {
		return netip.PrefixFrom(ip, 64).Masked().String()
	}
	return ip.String()
}

// PeerIP returns a literal socket peer, normalizing IPv4-mapped addresses.
func PeerIP(addr net.Addr) netip.Addr {
	if addr == nil {
		return netip.Addr{}
	}
	host, _, err := net.SplitHostPort(addr.String())
	if err != nil {
		return netip.Addr{}
	}
	ip, err := netip.ParseAddr(host)
	if err != nil {
		return netip.Addr{}
	}
	return ip.Unmap()
}
