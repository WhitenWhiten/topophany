//go:build !windows

package probe

import (
	"context"
	"net/netip"
)

func nativeICMP(context.Context, netip.Addr, netip.Addr, []byte) (bool, error) {
	return false, nil
}
