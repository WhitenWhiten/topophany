package memlimit

import (
	"errors"
	"fmt"
	"syscall"
	"unsafe"
)

const (
	jobObjectExtendedLimitInformation = 9
	jobObjectLimitJobMemory           = 0x00000200
)

var (
	jobAPI             = syscall.NewLazyDLL("kernel32.dll")
	createJobObject    = jobAPI.NewProc("CreateJobObjectW")
	setJobInformation  = jobAPI.NewProc("SetInformationJobObject")
	assignProcessToJob = jobAPI.NewProc("AssignProcessToJobObject")
)

// extendedJobLimits matches JOBOBJECT_EXTENDED_LIMIT_INFORMATION. The basic
// information prefix is padded to eight bytes on 32-bit Windows.
type extendedJobLimits struct {
	perProcessUserTimeLimit int64
	perJobUserTimeLimit     int64
	limitFlags              uint32
	minimumWorkingSetSize   uintptr
	maximumWorkingSetSize   uintptr
	activeProcessLimit      uint32
	affinity                uintptr
	priorityClass           uint32
	schedulingClass         uint32
	_                       [8 - unsafe.Sizeof(uintptr(0))]byte
	ioCounters              [6]uint64
	processMemoryLimit      uintptr
	jobMemoryLimit          uintptr
	peakProcessMemoryUsed   uintptr
	peakJobMemoryUsed       uintptr
}

func hardLimit(limit int64) (func(), error) {
	size := uintptr(limit)
	if int64(size) != limit {
		return nil, errors.New("memory cap is larger than this Windows architecture supports")
	}
	process, err := syscall.GetCurrentProcess()
	if err != nil {
		return nil, fmt.Errorf("get current process: %w", err)
	}
	job, _, err := createJobObject.Call(0, 0)
	if job == 0 {
		return nil, fmt.Errorf("create memory Job Object: %w", err)
	}
	closeJob := func() { _ = syscall.CloseHandle(syscall.Handle(job)) }
	info := extendedJobLimits{limitFlags: jobObjectLimitJobMemory, jobMemoryLimit: size}
	ok, _, err := setJobInformation.Call(job, jobObjectExtendedLimitInformation,
		uintptr(unsafe.Pointer(&info)), unsafe.Sizeof(info))
	if ok == 0 {
		closeJob()
		return nil, fmt.Errorf("set Job Object memory cap: %w", err)
	}
	ok, _, err = assignProcessToJob.Call(job, uintptr(process))
	if ok == 0 {
		closeJob()
		return nil, fmt.Errorf("join memory Job Object (the parent job may disallow nesting): %w", err)
	}
	// Job membership lasts until process exit. Closing the handle does not
	// change the limit or terminate resident processes.
	return closeJob, nil
}
