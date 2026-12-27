package win32

import (
	"math"
	"syscall"
	"unsafe"

	"golang.org/x/sys/windows"

	"kaijuengine.com/matrix"
	"kaijuengine.com/platform/hid"
)

// Direct Manipulation runs on the window owner thread. Manual updates avoid
// native callbacks into Go and allow the viewport to be sampled before Poll
// flushes its queue. Leave hit tests to DefWindowProc if setup fails.
type manipulation struct {
	manager, updates, viewport, content comObject
	apartment, tracking, moving         bool
	last                                [6]float32
	anchor                              point
	sequence                            uint64
}

type comObject uintptr

// Vtable slots in directmanipulation.h include QueryInterface, AddRef and Release.
const (
	dmManagerActivate               = 3
	dmManagerDeactivate             = 4
	dmManagerGetUpdateManager       = 7
	dmManagerCreateViewport         = 8
	dmUpdatesUpdate                 = 5
	dmViewportEnable                = 3
	dmViewportSetContact            = 5
	dmViewportReleaseAllContacts    = 7
	dmViewportGetStatus             = 8
	dmViewportSetRect               = 12
	dmViewportZoomToRect            = 13
	dmViewportGetPrimaryContent     = 16
	dmViewportSetOptions            = 19
	dmViewportActivateConfiguration = 22
	dmViewportStop                  = 29
	dmViewportAbandon               = 30
	dmContentGetTransform           = 9
	dmRunning                       = 3
	dmInertia                       = 4
	dmReady                         = 5
)

// Slots are from directmanipulation.h, including the three IUnknown methods.
//
//go:uintptrescapes
func (o comObject) call(slot int, args ...uintptr) bool {
	if o == 0 {
		return false
	}
	vtable := *(*unsafe.Pointer)(nativePointer(uintptr(o)))
	proc := *(*uintptr)(unsafe.Add(vtable, uintptr(slot)*unsafe.Sizeof(o)))
	r, _, _ := syscall.SyscallN(proc, append([]uintptr{uintptr(o)}, args...)...)
	return int32(r) >= 0
}

var (
	createCOM   = windows.NewLazySystemDLL("ole32.dll").NewProc("CoCreateInstance")
	pointerType = user32.NewProc("GetPointerType")
	dmClass     = windows.GUID{Data1: 0x54e211b6, Data2: 0x3650, Data3: 0x4f75, Data4: [8]byte{0x83, 0x34, 0xfa, 0x35, 0x95, 0x98, 0xe1, 0xc5}}
	dmManager   = windows.GUID{Data1: 0xfbf5d3b4, Data2: 0x70c7, Data3: 0x4163, Data4: [8]byte{0x93, 0x22, 0x5a, 0x6f, 0x66, 0x0d, 0x6f, 0xbc}}
	dmUpdates   = windows.GUID{Data1: 0xb0ae62fd, Data2: 0xbe34, Data3: 0x46e7, Data4: [8]byte{0x9c, 0xaa, 0xd3, 0x61, 0xfa, 0xcb, 0xb9, 0xcc}}
	dmViewport  = windows.GUID{Data1: 0x28b85a3d, Data2: 0x60a0, Data3: 0x48bd, Data4: [8]byte{0x9b, 0xa1, 0x5c, 0xe8, 0xd9, 0xea, 0x3a, 0x6d}}
	dmContent   = windows.GUID{Data1: 0xb89962cb, Data2: 0x3d89, Data3: 0x442b, Data4: [8]byte{0xbb, 0x58, 0x50, 0x98, 0xfa, 0x0f, 0x9f, 0x16}}
)

func (s *Window) initPad() {
	d := &s.pad
	if pointerType.Find() != nil || d.manager != 0 {
		return
	}
	hr, _, _ := windows.NewLazySystemDLL("ole32.dll").NewProc("CoInitializeEx").Call(0, 2)
	d.apartment = int32(hr) >= 0
	// RPC_E_CHANGED_MODE means the window thread already owns an apartment.
	if !d.apartment && uint32(hr) != 0x80010106 {
		return
	}
	hr, _, _ = createCOM.Call(uintptr(unsafe.Pointer(&dmClass)), 0, 1, uintptr(unsafe.Pointer(&dmManager)), uintptr(unsafe.Pointer(&d.manager)))
	const transform = 1 | 2 | 4 | 16 | 32 | 128 // interaction, XY, scale and inertia
	if int32(hr) < 0 ||
		!d.manager.call(dmManagerGetUpdateManager, uintptr(unsafe.Pointer(&dmUpdates)), uintptr(unsafe.Pointer(&d.updates))) ||
		!d.manager.call(dmManagerCreateViewport, 0, s.hwnd, uintptr(unsafe.Pointer(&dmViewport)), uintptr(unsafe.Pointer(&d.viewport))) ||
		!d.viewport.call(dmViewportActivateConfiguration, transform) ||
		!d.viewport.call(dmViewportSetOptions, 2) || // MANUALUPDATE
		!d.viewport.call(dmViewportGetPrimaryContent, uintptr(unsafe.Pointer(&dmContent)), uintptr(unsafe.Pointer(&d.content))) ||
		!s.resizePad() || !d.manager.call(dmManagerActivate, s.hwnd) || !d.viewport.call(dmViewportEnable) {
		s.closePad()
		return
	}
	s.push(Event{Kind: TouchpadReady})
}

func (s *Window) resizePad() bool {
	var r rect
	return s.pad.viewport != 0 && getClientRect(s.hwnd, &r) && r.right > 0 && r.bottom > 0 && s.pad.viewport.call(dmViewportSetRect, uintptr(unsafe.Pointer(&r)))
}

func (s *Window) closePad() {
	d := &s.pad
	if d.viewport != 0 {
		d.viewport.call(dmViewportStop)
		d.viewport.call(dmViewportAbandon)
	}
	if d.manager != 0 {
		d.manager.call(dmManagerDeactivate, s.hwnd)
	}
	for _, o := range []comObject{d.content, d.viewport, d.updates, d.manager} {
		if o != 0 {
			o.call(2)
		}
	}
	if d.apartment {
		windows.CoUninitialize()
	}
	*d = manipulation{}
}

func (s *Window) contact(id uintptr) bool {
	d := &s.pad
	if d.viewport == 0 {
		return false
	}
	var kind uint32
	ok, _, _ := pointerType.Call(id, uintptr(unsafe.Pointer(&kind)))
	if ok == 0 || kind != 5 {
		return false
	} // PT_TOUCHPAD, never claim touch or pen
	if !d.viewport.call(dmViewportSetContact, id) {
		return false
	}
	if !d.tracking {
		d.tracking = true
		d.sequence++
		procGetCursorPos.Call(uintptr(unsafe.Pointer(&d.anchor)))
		procScreenToClient.Call(s.hwnd, uintptr(unsafe.Pointer(&d.anchor)))
		d.last = [6]float32{1, 0, 0, 1, 0, 0}
		d.content.call(dmContentGetTransform, uintptr(unsafe.Pointer(&d.last)), 6)
	}
	return true
}

func (d *manipulation) delta(t [6]float32) hid.GestureEvent {
	p := matrix.NewVec2(float32(d.anchor.x), float32(d.anchor.y))
	e := hid.GestureEvent{ID: d.sequence, Fields: hid.GesturePosition, Position: p, Source: hid.SourceTouchpad, Phase: hid.GestureUpdate, Scale: 1}
	if t[0] <= 0 || d.last[0] <= 0 {
		return e
	}
	ratio := matrix.Float(t[0] / d.last[0])
	if ratio != 1 {
		e.Fields |= hid.GesturePinch
		e.Scale = ratio
	}
	for i := range 2 {
		v := matrix.Float(t[4+i]) - p[i] - ratio*(matrix.Float(d.last[4+i])-p[i])
		if matrix.Abs(v) > 0.001 {
			e.Pan[i] = v
			e.Fields |= hid.GesturePan
		}
	}
	d.last = t
	return e
}

func (s *Window) stopPad() {
	d := &s.pad
	if !d.tracking {
		return
	}
	d.tracking = false
	d.moving = false
	d.viewport.call(dmViewportReleaseAllContacts)
	d.viewport.call(dmViewportStop)
	s.push(Event{Kind: Touchpad, Gesture: hid.GestureEvent{ID: d.sequence, Phase: hid.GestureCancel, Source: hid.SourceTouchpad}})
}

func (s *Window) pollPad() {
	d := &s.pad
	if !d.tracking {
		return
	}
	var status uint32
	var t [6]float32
	if !d.updates.call(dmUpdatesUpdate, 0) || !d.viewport.call(dmViewportGetStatus, uintptr(unsafe.Pointer(&status))) || !d.content.call(dmContentGetTransform, uintptr(unsafe.Pointer(&t)), 6) {
		s.stopPad()
		return
	}
	e := d.delta(t)
	if status == dmRunning || status == dmInertia || e.Fields != hid.GesturePosition {
		e.Momentum = status == dmInertia
		if !d.moving {
			e.Phase = hid.GestureBegin
			d.moving = true
		}
		s.push(Event{Kind: Touchpad, Gesture: e})
	}
	if status == dmReady && d.moving {
		s.push(Event{Kind: Touchpad, Gesture: hid.GestureEvent{ID: d.sequence, Source: hid.SourceTouchpad, Phase: hid.GestureEnd}})
		d.tracking = false
		d.moving = false
		// Reset to the client rectangle to avoid reaching the scale limits.
		var r rect
		if getClientRect(s.hwnd, &r) {
			d.viewport.call(dmViewportZoomToRect, 0, 0, uintptr(math.Float32bits(float32(r.right))), uintptr(math.Float32bits(float32(r.bottom))), 0)
		}
	}
}
