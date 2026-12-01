package probe

import (
	"os"
	"path/filepath"
	"testing"
)

func TestCgroupV2UsesCurrentGroupAndDistinguishesUnlimitedQuota(t *testing.T) {
	root := t.TempDir()
	group := filepath.Join(root, "service.scope")
	if err := os.Mkdir(group, 0700); err != nil {
		t.Fatal(err)
	}
	for _, entry := range []struct{ name, data string }{
		{"memory.current", "1024\n"}, {"memory.max", "max\n"}, {"cpu.max", "50000 100000\n"},
	} {
		if err := os.WriteFile(filepath.Join(group, entry.name), []byte(entry.data), 0600); err != nil {
			t.Fatal(err)
		}
	}
	got := readCgroupV2(root, "0::/service.scope\n")
	if !got.Available || got.MemoryCurrent == nil || *got.MemoryCurrent != 1024 || got.MemoryLimit != "max" ||
		got.CPUQuota != "50000" || got.CPUPeriod != 100000 {
		t.Fatalf("incorrect cgroup counters: %+v", got)
	}
	if got := readCgroupV2(root, "0::/../service.scope\n"); got.Available {
		t.Fatal("accepted a cgroup path escaping the mount root")
	}
}
