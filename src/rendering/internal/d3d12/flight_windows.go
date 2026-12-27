//go:build windows && amd64

// Copyright (c) 2015-present Brent Farris. MIT License.

package d3d12

import (
	"errors"
	"syscall"
	"unsafe"

	"golang.org/x/sys/windows"
)

type frameSlot struct {
	allocator, serial uintptr
	framePages
	retired []uintptr
}

// FrameSlot identifies the frame in progress. Begin has waited for any
// previous use of this slot, including its timestamp and readback data.
func (d *Device) FrameSlot() int { return d.current }

// Asset uploads can arrive before Begin. Start the next frame's command
// list lazily so copies, mip draws and rendering share a single submission.
func (d *Device) prepareFrame() error {
	if d.preparing {
		return nil
	}
	d.current = d.next
	if err := d.reset(); err != nil {
		return err
	}
	d.graphics.framePages = &d.slots[d.current].framePages
	d.graphics.reset()
	d.uploadBytes = 0
	d.preparing = true
	return nil
}

// D3D12 command lists do not retain references. Objects destroyed during
// recording or between frames must outlive their last possible use on the
// direct queue. Its most recent submission covers all preceding submissions.
func (d *Device) retire(obj uintptr) {
	if obj == 0 {
		return
	}
	if d != nil {
		slot := &d.slots[d.current]
		if !d.recording && !d.preparing && slot.serial == 0 {
			slot = &d.slots[1-d.current]
		}
		if d.recording || d.preparing || slot.serial != 0 {
			slot.retired = append(slot.retired, obj)
			return
		}
	}
	release(obj)
}

func (d *Device) retirePipeline(p pipeline) {
	d.retire(p.state)
	d.retire(p.signature)
}

func (slot *frameSlot) release() {
	for _, obj := range slot.retired {
		release(obj)
	}
	slot.retired = slot.retired[:0]
	slot.serial = 0
}

func (d *Device) reclaim(slot *frameSlot) error {
	if slot.serial == 0 {
		// A failed recording may have retired objects without submitting.
		if len(slot.retired) > 0 {
			return d.wait()
		}
		return nil
	}
	if d.measureWaits {
		d.waitClock.Start()
	}
	if err := d.waitFor(slot.serial); err != nil {
		return err
	}
	if d.measureWaits {
		d.fenceTime += d.waitClock.Elapsed()
	}
	slot.release()
	return nil
}

func (d *Device) signal() error {
	d.serial++
	return check(scalarCall(d.queue, 14, d.fence, d.serial), "Queue.Signal")
}

func (d *Device) waitFor(serial uintptr) error {
	completed := scalarCall(d.fence, 8)
	if completed < serial {
		// Some drivers occasionally leave the synchronous null-event call
		// blocked long after normal GPU execution. Register once, then check
		// actual progress after each wake or timeout. A late notification
		// for an earlier serial must never authorize recycling this slot.
		if err := check(scalarCall(d.fence, 9, serial, uintptr(d.fenceEvent)), "Fence.SetEventOnCompletion"); err != nil {
			return err
		}
		for completed < serial {
			if _, err := windows.WaitForSingleObject(d.fenceEvent, 16); err != nil {
				return err
			}
			completed = scalarCall(d.fence, 8)
		}
	}
	if completed == ^uintptr(0) {
		return check(scalarCall(d.device, 37), "GetDeviceRemovedReason")
	}
	return nil
}

// WaitIdle drains previously submitted work before external resources are freed.
func (d *Device) WaitIdle() error {
	if d.recording || d.fence == 0 {
		return errors.New("d3d12: cannot wait while recording or after shutdown")
	}
	return d.wait()
}

func (d *Device) wait() error {
	var submitErr error
	if d.preparing {
		d.preparing = false
		submitErr = d.execute()
	}
	if err := d.signal(); err != nil {
		return err
	}
	if err := d.waitFor(d.serial); err != nil {
		return err
	}
	for i := range d.slots {
		d.slots[i].release()
	}
	return submitErr
}

func (d *Device) execute() error {
	if err := check(scalarCall(d.list, 9), "CommandList.Close"); err != nil {
		return err
	}
	syscall.SyscallN(method(d.queue, 10), d.queue, 1, uintptr(unsafe.Pointer(&d.list)))
	return nil
}

// Standalone dispatches and explicit readbacks complete before returning.
func (d *Device) submit() error {
	if err := d.execute(); err != nil {
		return err
	}
	return d.wait()
}
