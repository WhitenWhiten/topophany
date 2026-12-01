package probe

import (
	"io"
	"os"
	"path"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"

	"github.com/WhitenWhiten/topophany/internal/secure"
)

type cgroupDetails struct {
	Available     bool    `json:"available"`
	MemoryCurrent *uint64 `json:"memory_current_bytes,omitempty"`
	MemoryLimit   string  `json:"memory_max,omitempty"`
	CPUQuota      string  `json:"cpu_quota_us,omitempty"`
	CPUPeriod     uint64  `json:"cpu_period_us,omitempty"`
}

func sampleCgroupV2() cgroupDetails {
	if runtime.GOOS != "linux" {
		return cgroupDetails{}
	}
	membership, err := secure.ReadBounded("/proc/self/cgroup", 8192)
	if err != nil {
		return cgroupDetails{}
	}
	return readCgroupV2("/sys/fs/cgroup", string(membership))
}

func readCgroupV2(tree, membership string) cgroupDetails {
	var out cgroupDetails
	var group string
	for line := range strings.SplitSeq(membership, "\n") {
		if value, ok := strings.CutPrefix(line, "0::"); ok {
			group = value
			break
		}
	}
	if !path.IsAbs(group) || path.Clean(group) != group || len(group) > 4096 || secure.Text(group) != group {
		return out
	}
	root, err := os.OpenRoot(tree)
	if err != nil {
		return out
	}
	defer root.Close()
	read := func(name string) string {
		file := filepath.Join(filepath.FromSlash(strings.TrimPrefix(group, "/")), name)
		st, err := root.Stat(file)
		if err != nil || !st.Mode().IsRegular() {
			return ""
		}
		f, err := root.Open(file)
		if err != nil {
			return ""
		}
		defer f.Close()
		b, err := io.ReadAll(io.LimitReader(f, 129))
		if err != nil || len(b) > 128 {
			return ""
		}
		return strings.TrimSpace(string(b))
	}
	if current, err := strconv.ParseUint(read("memory.current"), 10, 64); err == nil {
		out.MemoryCurrent = &current
	}
	out.MemoryLimit = cgroupLimit(read("memory.max"))
	if fields := strings.Fields(read("cpu.max")); len(fields) == 2 {
		if period, err := strconv.ParseUint(fields[1], 10, 64); err == nil && period > 0 {
			if quota := cgroupLimit(fields[0]); quota != "" {
				out.CPUQuota, out.CPUPeriod = quota, period
			}
		}
	}
	out.Available = out.MemoryCurrent != nil || out.MemoryLimit != "" || out.CPUQuota != ""
	return out
}

func cgroupLimit(raw string) string {
	if raw == "max" {
		return raw
	}
	n, err := strconv.ParseUint(raw, 10, 64)
	if err != nil {
		return ""
	}
	return strconv.FormatUint(n, 10)
}
