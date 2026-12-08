//go:build windows

package tts

import (
	"context"
	"fmt"
	"syscall"
	"unsafe"
)

var (
	kernel32            = syscall.NewLazyDLL("kernel32.dll")
	procCreateMutexW    = kernel32.NewProc("CreateMutexW")
	procWaitSingleObj   = kernel32.NewProc("WaitForSingleObject")
	procReleaseMutex    = kernel32.NewProc("ReleaseMutex")
	procCloseHandle     = kernel32.NewProc("CloseHandle")
)

// AcquireGPULock acquires a cross-process Windows named mutex for serializing
// GPU inference across gateway, workbench, and MCP voice switches.
func AcquireGPULock(ctx context.Context, name string) (func(), error) {
	if name == "" {
		name = `Local\SiVoiceInference`
	}
	namePtr, err := syscall.UTF16PtrFromString(name)
	if err != nil {
		return nil, err
	}
	h, _, callErr := procCreateMutexW.Call(0, 0, uintptr(unsafe.Pointer(namePtr)))
	if h == 0 {
		return nil, fmt.Errorf("CreateMutexW(%s): %w", name, callErr)
	}

	// Poll in 100ms intervals so context cancellation interrupts waiting cleanly.
	for {
		const waitObject0 = 0x00000000
		const waitAbandoned = 0x00000080
		const waitTimeout = 0x00000102
		res, _, wErr := procWaitSingleObj.Call(h, 100)
		switch res {
		case waitObject0, waitAbandoned:
			return func() {
				_, _, _ = procReleaseMutex.Call(h)
				_, _, _ = procCloseHandle.Call(h)
			}, nil
		case waitTimeout:
			if err := ctx.Err(); err != nil {
				_, _, _ = procCloseHandle.Call(h)
				return nil, err
			}
		default:
			_, _, _ = procCloseHandle.Call(h)
			return nil, fmt.Errorf("WaitForSingleObject failed (0x%x): %w", res, wErr)
		}
	}
}
