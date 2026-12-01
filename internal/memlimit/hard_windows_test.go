package memlimit

import (
	"os"
	"os/exec"
	"syscall"
	"testing"
	"unsafe"
)

func TestWindowsJobMemoryCap(t *testing.T) {
	if os.Getenv("TOPO_JOB_CHILD") != "1" {
		exe, err := os.Executable()
		if err != nil {
			t.Fatal(err)
		}
		cmd := exec.Command(exe, "-test.run=^TestWindowsJobMemoryCap$", "-test.v")
		cmd.Env = append(os.Environ(), "TOPO_JOB_CHILD=1")
		if out, err := cmd.CombinedOutput(); err != nil {
			t.Fatalf("isolated Job Object test: %v\n%s", err, out)
		}
		return
	}
	const limit = 512 << 20
	closeJob, err := hardLimit(limit)
	if err != nil {
		t.Fatal(err)
	}
	defer closeJob()
	var info extendedJobLimits
	query := jobAPI.NewProc("QueryInformationJobObject")
	ok, _, err := query.Call(0, jobObjectExtendedLimitInformation, uintptr(unsafe.Pointer(&info)), unsafe.Sizeof(info), 0)
	if ok == 0 {
		t.Fatal(err)
	}
	if info.limitFlags&jobObjectLimitJobMemory == 0 || info.jobMemoryLimit != limit {
		t.Fatalf("unexpected kernel limits: %+v", info)
	}
	// Reserve and commit beyond the limit without exhausting the runner. The
	// kernel must refuse the allocation even though physical pages are untouched.
	alloc := jobAPI.NewProc("VirtualAlloc")
	ptr, _, allocErr := alloc.Call(0, limit*2, 0x3000, 0x04)
	if ptr != 0 {
		jobAPI.NewProc("VirtualFree").Call(ptr, 0, 0x8000)
		t.Fatal("kernel allowed a commitment larger than its job cap")
	}
	if allocErr != syscall.Errno(8) && allocErr != syscall.Errno(1455) && allocErr != syscall.Errno(1816) {
		t.Fatalf("unexpected allocation error: %v", allocErr)
	}
}
