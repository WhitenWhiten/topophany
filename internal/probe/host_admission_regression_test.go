package probe

import (
	"testing"
	"time"

	"github.com/WhitenWhiten/topophany/internal/api"
	"github.com/WhitenWhiten/topophany/internal/config"
	"github.com/WhitenWhiten/topophany/internal/model"
	"github.com/WhitenWhiten/topophany/internal/testkit"
)

func TestFullHostPolicyEvidenceIsAdmitted(t *testing.T) {
	for _, windows := range []bool{false, true} {
		c := testkit.Config()
		h := model.HostOptions{ProcessName: "topo", DiskPaths: []string{"/a", "/b", "/c", "/d", "/e", "/f", "/g", "/h"}, SystemdUnit: "topo.service", CgroupV2: true, MaxCPUPercent: 1, MaxMemoryPercent: 1, MaxDiskPercent: 1, MaxInodePercent: 1, MaxSwapPercent: 1, MaxLoad1m: 0.1, MaxLoad5m: 0.1, MaxLoad15m: 0.1, MinProcesses: 3}
		c.Checks = []model.Check{{ID: "resources", Kind: "host", Observer: "home", Host: &h}}
		config.Defaults(&c)
		if err := config.Validate(c); err != nil {
			t.Fatal(err)
		}
		s := hostFixture()
		s.OS = "linux"
		s.LogicalCPUs = 2
		s.SystemdState = "failed"
		s.Cgroup = cgroupDetails{Available: true, MemoryCurrent: new(uint64(1000)), MemoryLimit: "2000", CPUQuota: "100000", CPUPeriod: 100000}
		s.Volumes = make([]HostDisk, 8)
		for i := 0; i < 7; i++ {
			s.Volumes[i] = s.Disk
		}
		s.ResourceMetrics = model.ResourceMetrics{Network: model.NetworkReport{RXBytesPerSecond: new(1.0), TXBytesPerSecond: new(2.0)}, Swap: model.SwapReport{TotalBytes: new(uint64(1024)), UsedBytes: new(uint64(512))}, Load: model.LoadReport{Avg1m: new(1.0), Avg5m: new(2.0), Avg15m: new(3.0)}}
		if windows {
			s.OS = "windows"
			s.Disk.Basis = "windows_caller_quota"
			s.Disk.VolumeFree = 200
			s.Load = model.LoadReport{}
		}
		now := time.Now().UTC()
		o := testkit.Observation(c, "resources", 1, now, "ok")
		o.Facts = nil // The generic HTTP fixture contributes an unrelated response proof.
		if err := ApplyHostSample(&o, h, s); err != nil {
			t.Fatal(err)
		}
		if o.Outcome != "policy" || o.Facts["violations"] == "" || o.Facts["unavailable_assertions"] == "" || o.Facts["host_details"] == "" {
			t.Fatal("full assertion evidence lost", o)
		}
		if len(o.Facts) != model.MaxObservationFacts {
			t.Fatalf("fixture does not exercise full fact budget: windows=%t facts=%d", windows, len(o.Facts))
		}
		validator := api.New(c, "host-admission", nil, api.Auth{})
		if code, status := validator.ValidateBatch(model.Batch{Schema: model.BatchSchema, Project: c.Project, Revision: config.Revision(c), Observations: []model.Observation{o}}, "home"); code != "" {
			t.Fatalf("windows=%t facts=%d: %d %s", windows, len(o.Facts), status, code)
		}
	}
}
