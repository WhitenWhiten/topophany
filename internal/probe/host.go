package probe

import (
	"context"
	"encoding/json"
	"fmt"
	"math"
	"runtime"
	"strconv"
	"strings"
	"time"

	"github.com/WhitenWhiten/topophany/internal/config"
	"github.com/WhitenWhiten/topophany/internal/model"
)

// HostSample contains bounded aggregate counters, never process arguments,
// environment variables, user names or a process inventory.
type HostSample struct {
	// SampledAt is the beginning of collection, preserved when counters are shared.
	SampledAt                    time.Time
	OS                           string
	LogicalCPUs                  int
	CPUPercent                   float64
	CPUSampleMS                  int64
	MemoryTotal, MemoryAvailable uint64
	MemoryBasis                  string
	Disk                         HostDisk
	DiskPath                     string
	Volumes                      []HostDisk
	SystemdState                 string
	Cgroup                       cgroupDetails
	Processes, Zombies, Matching int
	MatchingRSS                  uint64
	MatchingRSSUnavailable       bool
	model.ResourceMetrics
}

type HostDisk struct {
	Basis      string
	VolumeFree uint64

	Total, Free, Available uint64
	Inodes, InodesFree     uint64
}

func (d HostDisk) valid() bool {
	return d.Total != 0 && d.Free <= d.Total && d.Available <= d.Free && d.InodesFree <= d.Inodes
}

func (r Runner) host(ctx context.Context, x model.Check, o *model.Observation) error {
	h := model.HostOptions{}
	if x.Host != nil {
		h = *x.Host
	}
	if len(h.DiskPaths) > 8 {
		return local("setup", "invalid_host_disk_paths")
	}
	if h.DiskPath == "" {
		h.DiskPath = "/"
	}
	collect := r.HostSample
	if collect == nil {
		collect = newHostCollector([]string{h.ProcessName}).sample
	}
	s, err := collect(ctx, h)
	if err != nil {
		return err
	}
	if ctx.Err() != nil {
		return local("host", "host_sampling_canceled")
	}
	s.OS, s.LogicalCPUs = runtime.GOOS, runtime.NumCPU()
	if !s.SampledAt.IsZero() {
		o.SampledAt = s.SampledAt
	}
	if h.SystemdUnit != "" {
		s.SystemdState = r.systemdState(ctx, h.SystemdUnit)
	}
	if h.CgroupV2 {
		s.Cgroup = sampleCgroupV2()
	}
	return ApplyHostSample(o, h, s)
}

// ApplyHostSample records counters and evaluates resource assertions without
// reading the host. Real probes and preview use the same accounting and policy.
func ApplyHostSample(o *model.Observation, h model.HostOptions, s HostSample) error {
	if h.DiskPath == "" {
		h.DiskPath = "/"
	}
	if math.IsNaN(s.CPUPercent) || math.IsInf(s.CPUPercent, 0) || s.CPUPercent < 0 || s.CPUPercent > 100 || s.MemoryTotal == 0 ||
		s.MemoryAvailable > s.MemoryTotal || len(h.DiskPaths) == 0 && !s.Disk.valid() {
		return local("host", "invalid_host_counters")
	}
	if o.Facts == nil {
		o.Facts = map[string]string{}
	}
	o.Evidence, o.PathEvidence, o.Connectivity = "reported", "local_host_runtime_reported", false
	memoryUsed := s.MemoryTotal - s.MemoryAvailable
	memoryPercent := percentage(memoryUsed, s.MemoryTotal)
	var diskPercent float64
	put := func(k string, n uint64) { o.Facts[k] = strconv.FormatUint(n, 10) }
	pct := func(k string, n float64) { o.Facts[k] = strconv.FormatFloat(n, 'f', 2, 64) }
	o.Facts["os"] = s.OS
	o.Facts["resource_scope"] = "worker_OS_view; not_container_quota"
	pct("cpu_used_percent", s.CPUPercent)
	o.Facts["cpu_logical_count"] = strconv.Itoa(s.LogicalCPUs)
	o.Facts["cpu_sample_ms"] = strconv.FormatInt(s.CPUSampleMS, 10)
	put("memory_total_bytes", s.MemoryTotal)
	put("memory_available_bytes", s.MemoryAvailable)
	put("memory_used_bytes", memoryUsed)
	pct("memory_used_percent", memoryPercent)
	o.Facts["memory_basis"] = s.MemoryBasis
	if s.Disk.valid() {
		diskUsed := s.Disk.Total - s.Disk.Free
		// As with df, reserved blocks are excluded from available space.
		diskPercent = percentage(diskUsed, diskUsed+s.Disk.Available)
		o.Facts["disk_path"] = h.DiskPath
		if s.DiskPath != "" {
			o.Facts["disk_path"] = s.DiskPath
		}
		if s.Disk.Basis == "windows_caller_quota" {
			o.Facts["disk_basis"] = s.Disk.Basis
			o.Facts["disk_inodes_basis"] = "unavailable_on_windows"
			put("disk_volume_free_bytes", s.Disk.VolumeFree)
		}
		put("disk_total_bytes", s.Disk.Total)
		put("disk_used_bytes", diskUsed)
		put("disk_available_bytes", s.Disk.Available)
		pct("disk_used_percent", diskPercent)
		put("disk_inodes_total", s.Disk.Inodes)
		put("disk_inodes_free", s.Disk.InodesFree)
	}
	var inodePercent, swapPercent *float64
	if s.Disk.Inodes > 0 {
		p := percentage(s.Disk.Inodes-s.Disk.InodesFree, s.Disk.Inodes)
		inodePercent = &p
	}
	if s.Swap.TotalBytes != nil && s.Swap.UsedBytes != nil && *s.Swap.UsedBytes <= *s.Swap.TotalBytes {
		p := percentage(*s.Swap.UsedBytes, *s.Swap.TotalBytes)
		swapPercent = &p
	}
	o.Facts["process_scope"] = "visible_processes; non_atomic_snapshot"
	o.Facts["process_count"] = strconv.Itoa(s.Processes)
	o.Facts["process_zombie_count"] = strconv.Itoa(s.Zombies)
	if h.ProcessName != "" {
		o.Facts["process_name"] = h.ProcessName
		o.Facts["process_matching_count"] = strconv.Itoa(s.Matching)
		if s.MatchingRSSUnavailable {
			o.Facts["process_matching_rss_basis"] = "unavailable"
		} else {
			put("process_matching_rss_bytes", s.MatchingRSS)
		}
	}
	s.ResourceMetrics.SetFacts(o.Facts)
	violations := []string{}
	missing := []string{}
	extra := hostDetails{}
	if h.CgroupV2 {
		extra.Cgroup = &s.Cgroup
	}
	if h.SystemdUnit != "" {
		extra.Systemd = s.SystemdState
		switch s.SystemdState {
		case "active":
		case "inactive", "failed":
			violations = append(violations, "systemd_unit")
		default:
			if extra.Systemd == "" {
				extra.Systemd = "unknown"
			}
			missing = append(missing, "systemd_unit")
		}
	}
	if len(h.DiskPaths) > 0 {
		detail := summarizeDisks(h, s.Volumes)
		extra.Volumes = detail.Volumes
		if detail.DiskOverLimit {
			violations = append(violations, "disk")
		}
		if detail.InodesOverLimit {
			violations = append(violations, "inode")
		}
		if detail.DiskUnavailable {
			missing = append(missing, "disk")
		}
		if detail.InodesUnavailable {
			missing = append(missing, "inode")
		}
		h.MaxDiskPercent, h.MaxInodePercent = 0, 0
	}
	for _, v := range []struct {
		name       string
		value, max float64
	}{{"cpu", s.CPUPercent, h.MaxCPUPercent}, {"memory", memoryPercent, h.MaxMemoryPercent}, {"disk", diskPercent, h.MaxDiskPercent}} {
		if v.max > 0 && v.value > v.max {
			violations = append(violations, v.name)
		}
	}
	if s.Matching < h.MinProcesses || h.MaxProcesses > 0 && s.Matching > h.MaxProcesses {
		violations = append(violations, "process_count")
	}
	for _, v := range []struct {
		name  string
		value *float64
		limit float64
	}{
		{"inode", inodePercent, h.MaxInodePercent}, {"swap", swapPercent, h.MaxSwapPercent},
		{"load_1m", s.Load.Avg1m, h.MaxLoad1m}, {"load_5m", s.Load.Avg5m, h.MaxLoad5m}, {"load_15m", s.Load.Avg15m, h.MaxLoad15m},
	} {
		if v.limit == 0 {
			continue
		}
		if v.value == nil || math.IsNaN(*v.value) || math.IsInf(*v.value, 0) || *v.value < 0 {
			missing = append(missing, v.name)
		} else if *v.value > v.limit {
			violations = append(violations, v.name)
		}
	}
	o.Stage = "host"
	o.Outcome = "ok"
	o.Detail = "local host resource counters collected; configured assertions passed"
	if len(missing) > 0 {
		o.Facts["unavailable_assertions"] = strings.Join(missing, ",")
		o.Outcome, o.Code = "unknown", "host_assertion_unavailable"
		o.Detail = "local host assertions could not be evaluated: " + strings.Join(missing, ", ")
	}
	if len(violations) > 0 {
		o.Outcome = "policy"
		o.Code = "host_resource_threshold"
		o.Facts["violations"] = strings.Join(violations, ",")
		o.Detail = "local host resource assertions violated: " + strings.Join(violations, ", ")
	}
	if len(extra.Volumes) != 0 || extra.Systemd != "" || extra.Cgroup != nil {
		// A full host report can use all 32 wire facts. Carry the constant
		// process scope inside the detail already being emitted in that case.
		if len(o.Facts) >= model.MaxObservationFacts {
			extra.ProcessScope = o.Facts["process_scope"]
			delete(o.Facts, "process_scope")
		}
		raw, _ := json.Marshal(extra)
		o.Facts["host_details"] = string(raw)
	}
	return nil
}

type hostVolumePercent struct {
	Used   *float64 `json:"used_percent,omitempty"`
	Inodes *float64 `json:"inode_used_percent,omitempty"`
}

type hostDetails struct {
	ProcessScope string              `json:"process_scope,omitempty"`
	Volumes      []hostVolumePercent `json:"disk_volumes,omitempty"`
	Systemd      string              `json:"systemd_active_state,omitempty"`
	Cgroup       *cgroupDetails      `json:"cgroup_v2,omitempty"`
}

func (r Runner) systemdState(ctx context.Context, name string) string {
	if runtime.GOOS != "linux" || !config.SystemdUnit(name) {
		return "unknown"
	}
	ctx, cancel := context.WithTimeout(ctx, time.Second)
	defer cancel()
	raw, err := r.command(ctx, "systemctl", "show", "--property=ActiveState", "--value", "--", name)
	if err != nil || len(raw) > 64 {
		return "unknown"
	}
	switch state := strings.TrimSpace(string(raw)); state {
	case "active", "inactive", "failed", "activating", "deactivating", "reloading", "maintenance", "refreshing":
		return state
	default:
		return "unknown"
	}
}

type hostDiskSummary struct {
	Volumes                            []hostVolumePercent
	DiskOverLimit, InodesOverLimit     bool
	DiskUnavailable, InodesUnavailable bool
}

func summarizeDisks(h model.HostOptions, volumes []HostDisk) hostDiskSummary {
	out := hostDiskSummary{Volumes: make([]hostVolumePercent, len(h.DiskPaths))}
	for i := range out.Volumes {
		if i >= len(volumes) || !volumes[i].valid() {
			out.DiskUnavailable = h.MaxDiskPercent > 0
			out.InodesUnavailable = h.MaxInodePercent > 0
			continue
		}
		d := volumes[i]
		used := d.Total - d.Free
		p := percentage(used, used+d.Available)
		out.Volumes[i].Used = &p
		out.DiskOverLimit = out.DiskOverLimit || h.MaxDiskPercent > 0 && p > h.MaxDiskPercent
		if d.Inodes > 0 {
			p := percentage(d.Inodes-d.InodesFree, d.Inodes)
			out.Volumes[i].Inodes = &p
			out.InodesOverLimit = out.InodesOverLimit || h.MaxInodePercent > 0 && p > h.MaxInodePercent
		} else if h.MaxInodePercent > 0 {
			out.InodesUnavailable = true
		}
	}
	return out
}

func percentage(used, total uint64) float64 {
	if total == 0 {
		return 0
	}
	return float64(used) / float64(total) * 100
}

func counter(s string) (uint64, error) {
	n, err := strconv.ParseUint(s, 10, 64)
	if err != nil {
		return 0, local("host", "invalid_host_counters")
	}
	return n, nil
}

func bytesFromUnits(n, unit uint64) (uint64, error) {
	if unit == 0 || n > math.MaxUint64/unit {
		return 0, local("host", "invalid_host_counters")
	}
	return n * unit, nil
}

func hostReadError(part string) error {
	return local("host", fmt.Sprintf("host_%s_unavailable", part))
}
