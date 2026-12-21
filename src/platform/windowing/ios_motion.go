//go:build darwin

package windowing

import (
	"sync"

	"kaijuengine.com/platform/hid"
)

// UIKit receives input on the main thread. The engine owns all HID state.
// Hold normalized coordinates until poll knows the actual drawable extent.
type iosInput struct {
	mu      sync.Mutex
	pending []motionPoint
	reset   bool
}

func (q *iosInput) push(p motionPoint) {
	q.mu.Lock()
	defer q.mu.Unlock()
	// A slow frame only needs the most recent consecutive move for a contact.
	n := len(q.pending)
	if n > 0 && (p.state == hid.StylusActionMove || p.state == hid.StylusActionHoverMove) {
		last := q.pending[n-1]
		if last.id == p.id && last.pen == p.pen && last.state == p.state {
			q.pending[n-1] = p
			return
		}
	}
	q.pending = append(q.pending, p)
}

func (q *iosInput) cancel() {
	q.mu.Lock()
	q.pending = q.pending[:0]
	q.reset = true
	q.mu.Unlock()
}

func (q *iosInput) drain(w *Window) {
	q.mu.Lock()
	if q.reset {
		w.mobileMotion.cancel()
		q.reset = false
	}
	for _, p := range q.pending {
		p.x *= float32(w.Width())
		p.y *= float32(w.Height())
		w.mobileMotion.enqueue(p)
	}
	q.pending = q.pending[:0]
	q.mu.Unlock()
	w.mobileMotion.flush(w)
}
