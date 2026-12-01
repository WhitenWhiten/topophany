package probe

import (
	"context"
	"net/netip"
	"testing"
	"time"
)

func TestWindowsNativeICMPLoopback(t *testing.T) {
	for _, addr := range []string{"127.0.0.1", "::1"} {
		t.Run(addr, func(t *testing.T) {
			ctx, cancel := context.WithTimeout(t.Context(), 5*time.Second)
			defer cancel()
			ip := netip.MustParseAddr(addr)
			handled, err := nativeICMP(ctx, ip, ip, []byte("topophany-native-echo-regression"))
			if !handled || err != nil {
				t.Fatalf("native echo %s: handled=%v err=%v", addr, handled, err)
			}
		})
	}
}
