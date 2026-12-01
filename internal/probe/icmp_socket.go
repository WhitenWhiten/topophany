package probe

import (
	"net"
	"strconv"
)

func listenICMP(network, bind string) (net.PacketConn, error) {
	if c, err := datagramICMP(network, bind); err == nil {
		return c, nil
	}
	return net.ListenPacket(network, bind)
}

func icmpZone(name string) (uint32, error) {
	if name == "" {
		return 0, nil
	}
	if index, err := strconv.ParseUint(name, 10, 32); err == nil {
		return uint32(index), nil
	}
	iface, err := net.InterfaceByName(name)
	if err != nil {
		return 0, err
	}
	return uint32(iface.Index), nil
}

type icmpDatagramConn struct {
	net.PacketConn
	kernelID bool
}

func (c icmpDatagramConn) WriteTo(b []byte, a net.Addr) (int, error) {
	if ip, ok := a.(*net.IPAddr); ok {
		a = &net.UDPAddr{IP: ip.IP, Zone: ip.Zone}
	}
	return c.PacketConn.WriteTo(b, a)
}

func (c icmpDatagramConn) ReadFrom(b []byte) (int, net.Addr, error) {
	n, a, err := c.PacketConn.ReadFrom(b)
	if u, ok := a.(*net.UDPAddr); ok {
		a = &net.IPAddr{IP: u.IP, Zone: u.Zone}
	}
	return n, a, err
}
