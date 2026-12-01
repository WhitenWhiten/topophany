//go:build !darwin && !linux

package probe

import (
	"errors"
	"net"
)

func datagramICMP(string, string) (net.PacketConn, error) { return nil, errors.ErrUnsupported }
