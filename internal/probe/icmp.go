package probe

import (
	"bytes"
	"context"
	"crypto/rand"
	"encoding/binary"
	"errors"
	"net"
	"net/netip"
	"os"
	"strconv"
	"time"

	"github.com/WhitenWhiten/topophany/internal/model"
)

func checksum(b []byte) uint16 {
	sum := uint32(0)
	for len(b) > 1 {
		sum += uint32(binary.BigEndian.Uint16(b))
		b = b[2:]
	}
	if len(b) > 0 {
		sum += uint32(b[0]) << 8
	}
	for sum>>16 > 0 {
		sum = (sum & 65535) + (sum >> 16)
	}
	return ^uint16(sum)
}

func icmp(ctx context.Context, x model.Check, target string, o *model.Observation, listen func(string, string) (net.PacketConn, error)) error {
	ip, err := netip.ParseAddr(target)
	if err != nil || ip.Is4In6() {
		return local("setup", "invalid_icmp_target")
	}
	bind := x.BindIP
	network, unspecified := "ip4:icmp", "0.0.0.0"
	requestType, replyType := byte(8), byte(0)
	if ip.Is6() {
		network, unspecified = "ip6:ipv6-icmp", "::"
		requestType, replyType = 128, 129
	}
	if bind == "" {
		bind = unspecified
	}
	localIP, err := netip.ParseAddr(bind)
	if err != nil || localIP.Is4In6() || localIP.Is4() != ip.Is4() {
		return local("setup", "invalid_icmp_bind")
	}
	packet := make([]byte, 32)
	if _, err = rand.Read(packet[4:]); err != nil {
		return local("setup", "entropy_failure")
	}
	packet[0] = requestType
	if ip.Is4() {
		binary.BigEndian.PutUint16(packet[2:], checksum(packet))
	}
	start := time.Now()
	if listen == nil {
		if handled, err := nativeICMP(ctx, ip, localIP, packet[8:]); handled {
			if err == nil {
				recordEcho(o, ip, time.Since(start))
			}
			return err
		}
		listen = listenICMP
	}
	c, e := listen(network, bind)
	if e != nil {
		if errors.Is(e, os.ErrPermission) {
			return local("icmp", "raw_socket_permission_required")
		}
		return local("icmp", "raw_socket_unavailable")
	}
	defer c.Close()
	if dl, ok := ctx.Deadline(); ok {
		_ = c.SetDeadline(dl)
	}
	stop := context.AfterFunc(ctx, func() { c.Close() })
	defer stop()
	start = time.Now()
	if _, e = c.WriteTo(packet, &net.IPAddr{IP: ip.AsSlice(), Zone: ip.Zone()}); e != nil {
		return fail("icmp", e)
	}
	buf := make([]byte, 1500)
	for i := 0; i < 128; i++ {
		n, src, e := c.ReadFrom(buf)
		if e != nil {
			return fail("icmp", e)
		}
		address, ok := src.(*net.IPAddr)
		if !ok || !address.IP.Equal(net.IP(ip.AsSlice())) {
			continue
		}
		b := buf[:n]
		if ip.Is4() && len(b) > 0 && b[0]>>4 == 4 {
			h := int(b[0]&15) * 4
			if h < 20 || h > len(b) {
				continue
			}
			b = b[h:]
		}
		// Linux ping sockets replace the identifier at bytes 4:6. The
		// sequence and random payload remain ours. For IPv6 the kernel
		// validates the checksum, which includes the IP pseudo-header.
		verifyAt := 4
		if dc, ok := c.(icmpDatagramConn); ok && dc.kernelID {
			verifyAt = 6
		}
		if len(b) != len(packet) || b[0] != replyType || b[1] != 0 || ip.Is4() && checksum(b) != 0 || !bytes.Equal(b[verifyAt:], packet[verifyAt:]) {
			continue
		}
		recordEcho(o, ip, time.Since(start))
		return nil
	}
	return &failure{Stage: "icmp", Code: "reply_budget_exceeded"}
}

func recordEcho(o *model.Observation, ip netip.Addr, rtt time.Duration) {
	o.Outcome, o.Connectivity, o.Stage = "ok", true, "icmp"
	o.Facts["response_proof"] = "icmp_echo"
	o.Facts["rtt_ms"] = strconv.FormatInt(rtt.Milliseconds(), 10)
	o.Detail = "IPv4 ICMP echo reply; TCP, UDP and services not inferred"
	if ip.Is6() {
		o.Detail = "IPv6 ICMP echo reply; TCP, UDP and services not inferred"
	}
}
