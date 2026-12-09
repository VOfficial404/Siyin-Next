//go:build windows

package tts

import (
	"context"
	"fmt"
	"runtime"
	"sync"
	"syscall"
	"unsafe"
)

var (
	kernel32          = syscall.NewLazyDLL("kernel32.dll")
	procCreateMutexW  = kernel32.NewProc("CreateMutexW")
	procWaitSingleObj = kernel32.NewProc("WaitForSingleObject")
	procReleaseMutex  = kernel32.NewProc("ReleaseMutex")
	procCloseHandle   = kernel32.NewProc("CloseHandle")
)

// AcquireGPULock acquires a cross-process Windows named mutex for serializing
// GPU inference across gateway, workbench, and MCP voice switches.
//
// Windows mutexes have strict OS-thread affinity: ReleaseMutex must run on the
// exact same OS thread that succeeded in WaitForSingleObject. We therefore run
// CreateMutexW/WaitForSingleObject/ReleaseMutex/CloseHandle inside a dedicated
// LockOSThread-pinned owner goroutine so callers can freely migrate across Go
// OS threads or hand off unlock() without ever leaking the named mutex.
func AcquireGPULock(ctx context.Context, name string) (func(), error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	if name == "" {
		name = `Local\SiVoiceInference`
	}
	namePtr, err := syscall.UTF16PtrFromString(name)
	if err != nil {
		return nil, err
	}

	acquired := make(chan error, 1)
	releaseCh := make(chan struct{})
	releasedCh := make(chan struct{})

	go func() {
		runtime.LockOSThread()
		defer runtime.UnlockOSThread()

		h, _, callErr := procCreateMutexW.Call(0, 0, uintptr(unsafe.Pointer(namePtr)))
		runtime.KeepAlive(namePtr)
		if h == 0 {
			acquired <- fmt.Errorf("CreateMutexW(%s): %w", name, callErr)
			return
		}

		// Poll in 50ms intervals so context cancellation interrupts waiting cleanly.
		for {
			const waitObject0 = 0x00000000
			const waitAbandoned = 0x00000080
			const waitTimeout = 0x00000102
			res, _, wErr := procWaitSingleObj.Call(h, 50)
			switch res {
			case waitObject0, waitAbandoned:
				acquired <- nil
				<-releaseCh
				_, _, _ = procReleaseMutex.Call(h)
				_, _, _ = procCloseHandle.Call(h)
				close(releasedCh)
				return
			case waitTimeout:
				if cerr := ctx.Err(); cerr != nil {
					_, _, _ = procCloseHandle.Call(h)
					acquired <- cerr
					return
				}
			default:
				_, _, _ = procCloseHandle.Call(h)
				acquired <- fmt.Errorf("WaitForSingleObject failed (0x%x): %w", res, wErr)
				return
			}
		}
	}()

	if err := <-acquired; err != nil {
		return nil, err
	}

	var once sync.Once
	return func() {
		once.Do(func() {
			close(releaseCh)
			<-releasedCh
		})
	}, nil
}
