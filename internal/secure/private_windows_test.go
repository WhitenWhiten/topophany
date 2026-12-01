package secure

import (
	"strings"
	"testing"
)

func TestWindowsPrivateReadRejectsBroadGrant(t *testing.T) {
	user, err := privateFileUser()
	if err != nil {
		t.Fatal(err)
	}
	f, err := createTempWithDACL(t.TempDir(), "D:P(A;;FA;;;"+user+")(A;;FR;;;WD)")
	if err != nil {
		t.Fatal(err)
	}
	path := f.Name()
	if _, err := f.WriteString("synthetic credential"); err != nil {
		f.Close()
		t.Fatal(err)
	}
	if err := f.Close(); err != nil {
		t.Fatal(err)
	}
	if data, err := PrivateRead(path); err == nil || !strings.Contains(err.Error(), "DACL") || data != nil {
		t.Fatalf("credential was available with a general read grant: %v", err)
	}
	if err := AtomicWrite(path, []byte("private replacement"), 0600); err != nil {
		t.Fatal(err)
	}
	if data, err := PrivateRead(path); err != nil || string(data) != "private replacement" {
		t.Fatalf("private replacement: %s, %v", data, err)
	}
}
