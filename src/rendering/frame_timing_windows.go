//go:build windows && amd64

// Copyright (c) 2015-present Brent Farris. MIT License.

package rendering

import (
	"log/slog"
	"time"
)

// Begin has already waited for the allocator and query region of this slot.
// The swap chain back buffer index need not follow allocator rotation.
func (b *direct3D) beginTiming(t *gpuTimer, between time.Duration) {
	if t == nil {
		return
	}
	slot := &t.slots[b.FrameSlot()]
	if slot.submitted && slot.count > 0 {
		b.timer.Read(b.Device, t.values[:2*slot.count])
		t.publish(slot)
	}
	*slot = gpuQuerySlot{}
	if !t.requested() {
		return
	}
	if !t.tried {
		t.tried = true
		timer, err := b.NewTimer(maxTimedPasses)
		if err != nil {
			slog.Warn("D3D12 timestamps unavailable", "error", err)
			return
		}
		b.timer = timer
		t.validBits = 64
		t.period = float64(time.Second) / float64(timer.Frequency)
		t.mu.Lock()
		t.latest.Supported = true
		t.mu.Unlock()
	}
	if b.timer == nil {
		return
	}
	slot.cpu.Between = between
	slot.cpu.Setup = t.checkpoint()
	slot.cpu.Fence = min(slot.cpu.Setup, b.Device.FenceTime())
	slot.cpu.Setup -= slot.cpu.Fence
	t.active = slot
	b.timing = t
}

// A single direct list records non-overlapping intervals. End the previous
// interval before the next one begins, including the final one at submission.
func (b *direct3D) markPass(name string) {
	if b.timing == nil {
		return
	}
	slot := b.timing.active
	if slot.count > 0 && slot.dropped == 0 {
		b.timer.Stamp(b.Device, 2*slot.count-1)
	}
	if slot.count >= maxTimedPasses {
		slot.dropped++
		return
	}
	b.timer.Stamp(b.Device, 2*slot.count)
	slot.names[slot.count] = name
	slot.count++
}

func (b *direct3D) End() (result error) {
	defer func() {
		if result != nil {
			b.local.invalidate()
		}
	}()
	t := b.timing
	if t == nil {
		return b.Device.End()
	}
	b.timing = nil
	slot := t.active
	if slot.count > 0 {
		if slot.dropped == 0 {
			b.timer.Stamp(b.Device, 2*slot.count-1)
		}
		b.timer.Resolve(b.Device, slot.count*2)
	}
	slot.cpu.Record = t.checkpoint()
	err := b.Device.End()
	slot.cpu.Submit = t.checkpoint()
	slot.cpu.Present = min(slot.cpu.Submit, b.Device.PresentTime())
	slot.cpu.Submit -= slot.cpu.Present
	if err == nil && slot.count > 0 {
		t.submitted()
	} else {
		t.active = nil
	}
	return err
}
