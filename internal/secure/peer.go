package secure

import (
	"net"
	"net/netip"
)

// PeerScope groups mapped IPv4 with IPv4 and all addresses in an IPv6 /64
// together. The peer comes from the socket, independently of HTTP headers.
func PeerScope(addr net.Addr) string {
	if addr == nil {
		return "unknown"
	}
	host, _, err := net.SplitHostPort(addr.String())
	if err != nil {
		return "unknown"
	}
	ip, err := netip.ParseAddr(host)
	if err != nil {
		return "unknown"
	}
	ip = ip.WithZone("").Unmap()
	if ip.Is6() {
		return netip.PrefixFrom(ip, 64).Masked().String()
	}
	return ip.String()
}
