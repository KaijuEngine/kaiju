/******************************************************************************/
/* high_resolution_timer.win.go                                               */
/******************************************************************************/
/* MIT License, Copyright (c) 2015-present Brent Farris, (John 4:13-14)       */
/******************************************************************************/

package chrono

import (
	"unsafe"

	"golang.org/x/sys/windows"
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
}

func (t *HighResolutionTimer) start() {
	var freq int64
	procQueryPerformanceFrequency.Call(uintptr(unsafe.Pointer(&freq)))
	t.freq = freq
	var counter int64
	procQueryPerformanceCounter.Call(uintptr(unsafe.Pointer(&counter)))
	t.begin = counter
}

func (t *HighResolutionTimer) stop() (seconds float64) {
	var end int64
	procQueryPerformanceCounter.Call(uintptr(unsafe.Pointer(&end)))
	elapsedTicks := end - t.begin
	return float64(elapsedTicks) / float64(t.freq)
}
