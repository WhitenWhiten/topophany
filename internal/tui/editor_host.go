package tui

import (
	"errors"
	"fmt"
	"strconv"
	"strings"

	"github.com/WhitenWhiten/topophany/internal/model"
	"github.com/WhitenWhiten/topophany/internal/secure"
)

// addHostFields adds a host check's options, shown while when holds.
func addHostFields(f *Form, options *model.HostOptions, when func(*Form) bool) {
	h := model.HostOptions{}
	if options != nil {
		h = *options
	}
	f.add("Host disk path", h.DiskPath, fText, "host: absolute local filesystem path; blank means /").when = when
	f.add("Host disk paths", editorJSON(h.DiskPaths), fText, "JSON array of absolute paths; leave single disk path blank").when = when
	f.add("Host systemd unit", h.SystemdUnit, fText, "Linux service expected to be active").when = when
	f.add("Host cgroup v2", yesno(h.CgroupV2), fBool, "Read the current Linux cgroup usage and quota").when = when
	for _, v := range []struct {
		label string
		n     float64
	}{
		{"Host max CPU %", h.MaxCPUPercent}, {"Host max memory %", h.MaxMemoryPercent}, {"Host max disk %", h.MaxDiskPercent},
		{"Host max inode %", h.MaxInodePercent}, {"Host max swap %", h.MaxSwapPercent},
		{"Host max 1m load", h.MaxLoad1m}, {"Host max 5m load", h.MaxLoad5m}, {"Host max 15m load", h.MaxLoad15m},
	} {
		f.add(v.label, strconv.FormatFloat(v.n, 'f', -1, 64), fText, "host: 0 disables assertion").when = when
	}
	f.add("Host process name", h.ProcessName, fText, "host: exact name, up to 15 bytes; no command arguments").when = when
	f.add("Host min processes", strconv.Itoa(h.MinProcesses), fInt, "host: minimum non-zombie matches; 0 disables assertion").when = when
	f.add("Host max processes", strconv.Itoa(h.MaxProcesses), fInt, "host: maximum non-zombie matches; 0 disables assertion").when = when
}

func hostFields(f *Form, kind string) (*model.HostOptions, error) {
	if kind != "host" {
		return nil, nil
	}
	h := &model.HostOptions{DiskPath: f.val("Host disk path"), ProcessName: f.val("Host process name")}
	h.SystemdUnit = f.val("Host systemd unit")
	h.CgroupV2 = f.yes("Host cgroup v2")
	if raw := f.val("Host disk paths"); raw != "" {
		if err := secure.Decode(strings.NewReader(raw), &h.DiskPaths, 16<<10); err != nil {
			return nil, errors.New("invalid host disk paths JSON")
		}
	}
	for _, v := range []struct {
		label string
		n     *float64
	}{
		{"Host max CPU %", &h.MaxCPUPercent}, {"Host max memory %", &h.MaxMemoryPercent}, {"Host max disk %", &h.MaxDiskPercent},
		{"Host max inode %", &h.MaxInodePercent}, {"Host max swap %", &h.MaxSwapPercent},
		{"Host max 1m load", &h.MaxLoad1m}, {"Host max 5m load", &h.MaxLoad5m}, {"Host max 15m load", &h.MaxLoad15m},
	} {
		raw := f.val(v.label)
		if raw == "" {
			raw = "0"
		}
		n, err := strconv.ParseFloat(raw, 64)
		if err != nil {
			return nil, fmt.Errorf("%s must be a number", v.label)
		}
		*v.n = n
	}
	var err error
	h.MinProcesses, err = f.num("Host min processes")
	if err != nil {
		return nil, err
	}
	h.MaxProcesses, err = f.num("Host max processes")
	return h, err
}
