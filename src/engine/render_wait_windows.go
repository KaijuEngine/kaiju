package engine

import (
	"sync/atomic"
	"unsafe"

	"golang.org/x/sys/windows"
	"kaijuengine.com/platform/dynlib"
)

// Each direction of the Windows frame handoff has a single consumer.
// Wait on an address to avoid repeatedly parking each locked goroutine.
// The buffered channel remains responsible for ordering and publication.
type renderWait struct {
	waiting    atomic.Uint32
	wait, wake uintptr
}

var (
	renderSyncDLL            = windows.NewLazySystemDLL("api-ms-win-core-synch-l1-2-0.dll")
	waitOnAddress            = renderSyncDLL.NewProc("WaitOnAddress")
	wakeByAddress            = renderSyncDLL.NewProc("WakeByAddressSingle")
	renderWaitCompare uint32 = 1
)

func (w *renderWait) initialize() {
	if waitOnAddress.Find() == nil && wakeByAddress.Find() == nil {
		w.wait, w.wake = waitOnAddress.Addr(), wakeByAddress.Addr()
	}
}

// Always notify after a send or close. Clearing the flag also handles a
// producer that arrives between the queue recheck and WaitOnAddress.
func (w *renderWait) notify() {
	if w.waiting.CompareAndSwap(1, 0) {
		dynlib.Call1(w.wake, uintptr(unsafe.Pointer(&w.waiting)))
	}
}

func renderReceive[T any](w *renderWait, queue <-chan T) (T, bool) {
	for w.wait != 0 && cap(queue) > 0 && len(queue) == 0 {
		w.waiting.Store(1)
		// A send or close can race with advertising the wait. A length
		// check alone cannot distinguish an empty queue from a closed one.
		select {
		case value, ok := <-queue:
			w.waiting.Store(0)
			return value, ok
		default:
		}
		// A notification for an already consumed message can arrive late.
		// Recheck on every wake instead of blocking on an empty channel.
		ok := dynlib.Call4(w.wait, uintptr(unsafe.Pointer(&w.waiting)),
			uintptr(unsafe.Pointer(&renderWaitCompare)), 4, windows.INFINITE)
		w.waiting.Store(0)
		if ok == 0 {
			break
		}
	}
	// Also covers unsupported or failed system calls.
	value, ok := <-queue
	return value, ok
}
