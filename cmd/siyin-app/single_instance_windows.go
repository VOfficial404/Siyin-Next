//go:build windows

package main

import (
	"sync"
	"syscall"
	"unsafe"
)

const (
	singleInstanceMutexName = `Local\SiyinNextDesktopApp`
	errorAlreadyExists      = syscall.Errno(183)
	swShow                  = 5
	swRestore               = 9
)

var (
	modKernel32             = syscall.NewLazyDLL("kernel32.dll")
	procCreateMutexW        = modKernel32.NewProc("CreateMutexW")
	modUser32               = syscall.NewLazyDLL("user32.dll")
	procFindWindowW         = modUser32.NewProc("FindWindowW")
	procIsIconic            = modUser32.NewProc("IsIconic")
	procShowWindow          = modUser32.NewProc("ShowWindow")
	procBringWindowToTop    = modUser32.NewProc("BringWindowToTop")
	procSetForegroundWindow = modUser32.NewProc("SetForegroundWindow")
)

type singleInstanceLock interface {
	Release()
}

type winSingleInstance struct {
	once   sync.Once
	handle syscall.Handle
}

func (w *winSingleInstance) Release() {
	if w == nil {
		return
	}
	w.once.Do(func() {
		if w.handle != 0 {
			_ = syscall.CloseHandle(w.handle)
			w.handle = 0
		}
	})
}

// acquireSingleInstance creates the named Windows mutex Local\SiyinNextDesktopApp.
// If another instance already owns the mutex, it brings the existing window
// matching windowTitle to the foreground and returns alreadyRunning=true.
func acquireSingleInstance(windowTitle string) (singleInstanceLock, bool) {
	return acquireNamedSingleInstance(singleInstanceMutexName, windowTitle)
}

func acquireNamedSingleInstance(mutexName, windowTitle string) (singleInstanceLock, bool) {
	namePtr, err := syscall.UTF16PtrFromString(mutexName)
	if err != nil {
		return nil, false
	}
	r1, _, e1 := procCreateMutexW.Call(0, 0, uintptr(unsafe.Pointer(namePtr)))
	if r1 == 0 {
		return nil, false
	}
	handle := syscall.Handle(r1)
	if e1 == errorAlreadyExists {
		_ = syscall.CloseHandle(handle)
		focusExistingWindow(windowTitle)
		return nil, true
	}
	return &winSingleInstance{handle: handle}, false
}

func focusExistingWindow(title string) bool {
	if title == "" {
		return false
	}
	titlePtr, err := syscall.UTF16PtrFromString(title)
	if err != nil {
		return false
	}
	hwnd, _, _ := procFindWindowW.Call(0, uintptr(unsafe.Pointer(titlePtr)))
	if hwnd == 0 {
		return false
	}
	_, _, _ = procShowWindow.Call(hwnd, swShow)
	if iconic, _, _ := procIsIconic.Call(hwnd); iconic != 0 {
		_, _, _ = procShowWindow.Call(hwnd, swRestore)
	}
	_, _, _ = procBringWindowToTop.Call(hwnd)
	_, _, _ = procSetForegroundWindow.Call(hwnd)
	return true
}
