package app

import (
	"context"
	"errors"
	"fmt"
	"runtime"
	"syscall"
	"unsafe"
)

const (
	serviceOwnProcess       = 0x10
	serviceStopped          = 1
	serviceStartPending     = 2
	serviceStopPending      = 3
	serviceRunning          = 4
	serviceControlStop      = 1
	serviceControlQuery     = 4
	serviceControlShutdown  = 5
	serviceAcceptStop       = 0x1
	serviceAcceptShutdown   = 0x4
	serviceSpecificError    = 1066
	failedControllerConnect = syscall.Errno(1063)
	controlUnimplemented    = 120
)

var (
	managerAPI       = syscall.NewLazyDLL("advapi32.dll")
	startDispatcher  = managerAPI.NewProc("StartServiceCtrlDispatcherW")
	registerHandler  = managerAPI.NewProc("RegisterServiceCtrlHandlerExW")
	setServiceStatus = managerAPI.NewProc("SetServiceStatus")
)

type serviceEntry struct {
	name *uint16
	main uintptr
}

type serviceStatus struct {
	serviceType, state, accepted, exit, appExit, checkpoint, waitHint uint32
}

func runWindowsService(ctx context.Context, name string, run func(context.Context, func()) error) error {
	service, err := syscall.UTF16PtrFromString(name)
	if err != nil {
		return err
	}
	result := make(chan error, 1)
	main := syscall.NewCallback(func(_ uint32, _ uintptr) uintptr {
		result <- superviseWindowsRole(ctx, service, run)
		return 0
	})
	table := [2]serviceEntry{{name: service, main: main}, {}}
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	ok, _, err := startDispatcher.Call(uintptr(unsafe.Pointer(&table[0])))
	if ok == 0 {
		if errors.Is(err, failedControllerConnect) {
			return errors.New("windows-service must be started by the Windows Service Control Manager")
		}
		return fmt.Errorf("connect to Windows Service Control Manager: %w", err)
	}
	select {
	case err := <-result:
		return err
	default:
		return errors.New("Windows Service Control Manager did not start the requested role")
	}
}

func superviseWindowsRole(parent context.Context, service *uint16, run func(context.Context, func()) error) error {
	ctx, cancel := context.WithCancel(parent)
	defer cancel()
	handler := syscall.NewCallback(func(control, _ uint32, _, _ uintptr) uintptr {
		switch control {
		case serviceControlStop, serviceControlShutdown:
			cancel()
		case serviceControlQuery:
		default:
			return controlUnimplemented
		}
		return 0
	})
	handle, _, err := registerHandler.Call(uintptr(unsafe.Pointer(service)), handler, 0)
	if handle == 0 {
		return fmt.Errorf("register Windows service handler: %w", err)
	}
	post := func(state, accepted, checkpoint, waitHint uint32, failed bool) error {
		s := serviceStatus{serviceType: serviceOwnProcess, state: state, accepted: accepted, checkpoint: checkpoint, waitHint: waitHint}
		if failed {
			s.exit, s.appExit = serviceSpecificError, 1
		}
		ok, _, err := setServiceStatus.Call(handle, uintptr(unsafe.Pointer(&s)))
		if ok == 0 {
			return fmt.Errorf("report Windows service status: %w", err)
		}
		return nil
	}
	if err := post(serviceStartPending, 0, 1, 60000, false); err != nil {
		return err
	}
	ready := make(chan struct{})
	done := make(chan error, 1)
	go func() { done <- run(ctx, func() { close(ready) }) }()
	stop := ctx.Done()
	running := false
	var statusErr error
	for {
		select {
		case <-ready:
			ready = nil
			if ctx.Err() == nil {
				statusErr = post(serviceRunning, serviceAcceptStop|serviceAcceptShutdown, 0, 0, false)
				running = statusErr == nil
				if !running {
					cancel()
				}
			}
		case <-stop:
			stop = nil
			if running {
				statusErr = post(serviceStopPending, 0, 1, 30000, false)
			}
		case err := <-done:
			result := errors.Join(statusErr, err)
			return errors.Join(result, post(serviceStopped, 0, 0, 0, result != nil))
		}
	}
}
