/******************************************************************************/
/* high_resolution_timer.win.go                                               */
/******************************************************************************/
/* MIT License, Copyright (c) 2015-present Brent Farris, (John 4:13-14)       */
/******************************************************************************/

package chrono

import (
	"unsafe"

	"golang.org/x/sys/windows"
	"kaijuengine.com/platform/dynlib"
)

var kernel32 = windows.NewLazySystemDLL("kernel32.dll")

// Cached function pointers: resolved lazily exactly once, never per call.
var (
	procQueryPerformanceCounter   = kernel32.NewProc("QueryPerformanceCounter")
	procQueryPerformanceFrequency = kernel32.NewProc("QueryPerformanceFrequency")
)

type HighResolutionTimer struct {
	freq  int64
	begin int64
	end   int64
}

func (t *HighResolutionTimer) start() {
	// QueryPerformanceFrequency is constant for the lifetime of the system.
	// The syscall output lives in the timer so repeated calls reuse storage.
	if t.freq == 0 {
		dynlib.Call1(procQueryPerformanceFrequency.Addr(), uintptr(unsafe.Pointer(&t.freq)))
	}
	dynlib.Call1(procQueryPerformanceCounter.Addr(), uintptr(unsafe.Pointer(&t.begin)))
}

func (t *HighResolutionTimer) stop() (seconds float64) {
	dynlib.Call1(procQueryPerformanceCounter.Addr(), uintptr(unsafe.Pointer(&t.end)))
	elapsedTicks := t.end - t.begin
	return float64(elapsedTicks) / float64(t.freq)
}
