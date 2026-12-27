//go:build linux && !android

package windowing

import (
	"strings"
	"unsafe"

	"kaijuengine.com/matrix"
	"kaijuengine.com/platform/dynlib"
	"kaijuengine.com/platform/hid"
)

// LP64 Xlib and libXi structures. Only read fields present in each cookie.
type xiCookie struct {
	kind             int32
	serial           uintptr
	sent             int32
	display          uintptr
	extension, event int32
	cookie           uint32
	data             unsafe.Pointer
}

type xiHeader struct {
	kind                   int32
	serial                 uintptr
	sent                   int32
	display                uintptr
	extension, event       int32
	timestamp              uintptr
	device, source, detail int32
	root, window, child    uintptr
	rootX, rootY, x, y     float64
}

type xiGesture struct {
	xiHeader
	dx, dy, rawX, rawY float64
}

type xiPinch struct {
	xiGesture
	scale, angle float64
	flags        int32
}

type xiSwipe struct {
	xiGesture
	flags int32
}

// XIButtonState and XIValuatorState are separately aligned substructures.
type xiMotion struct {
	xiHeader
	flags   int32
	buttons struct {
		length int32
		mask   *byte
	}
	length int32
	mask   *byte
	values *float64
}

type xiDevice struct {
	id                              int32
	name                            *byte
	use, attachment, enabled, count int32
	classes                         *unsafe.Pointer
}

type xiScroll struct {
	kind, source, number, direction int32
	increment                       float64
	flags                           int32
}

type xiAxis struct {
	number, axis int
	step, last   float64
	ready        bool
}

type xiDeviceAxes struct {
	axes     []xiAxis
	touchpad bool
	direct   bool
}

type xiState struct {
	library                   dynlib.Library
	opcode, minor             int32
	query, free, selectEvents uintptr
	devices                   map[int32]*xiDeviceAxes
	scale                     map[int32]float64
	swipe                     map[int32]matrix.Vec2
	scrollTime                [2]uintptr
}

func (s *xWindow) initGestures(w *Window) {
	if unsafe.Sizeof(uintptr(0)) != 8 {
		return
	}
	lib, err := dynlib.Open("libXi.so.6")
	if err != nil {
		return
	}
	x := &s.xi
	x.library = lib
	var version uintptr
	for name, p := range map[string]*uintptr{"XIQueryVersion": &version, "XISelectEvents": &x.selectEvents, "XIQueryDevice": &x.query, "XIFreeDeviceInfo": &x.free} {
		*p, err = lib.Lookup(name)
		if err != nil {
			return
		}
	}
	name := []byte("XInputExtension\x00")
	var opcode, first, fail int32
	if dynlib.Call5(xlib["XQueryExtension"], s.d, uintptr(unsafe.Pointer(&name[0])), uintptr(unsafe.Pointer(&opcode)), uintptr(unsafe.Pointer(&first)), uintptr(unsafe.Pointer(&fail))) == 0 {
		return
	}
	major, minor := int32(2), int32(4)
	if dynlib.Call3(version, s.d, uintptr(unsafe.Pointer(&major)), uintptr(unsafe.Pointer(&minor))) != 0 || major != 2 || minor < 1 {
		return
	}
	x.opcode, x.minor = opcode, minor
	x.scale = make(map[int32]float64)
	x.swipe = make(map[int32]matrix.Vec2)
	x.selectMask(s, s.root, 0, 11) // hierarchy changes
	// XISelectEvents replaces the mask for this device. Select the three
	// touch phases together, alongside gestures. XI2 delivers a selected
	// touch instead of promoting the same contact to a core pointer event.
	if events := xiMasterEvents(minor); len(events) != 0 {
		x.selectMask(s, s.id, 1, events...)
	}
	x.refresh(s, w)
}

func xiMasterEvents(minor int32) []int {
	if minor < 2 {
		return nil
	}
	events := []int{18, 19, 20}
	if minor >= 4 {
		events = append(events, 27, 28, 29, 30, 31, 32)
	}
	return events
}

func (x *xiState) selectMask(s *xWindow, win uintptr, id int32, events ...int) {
	var mask [5]byte
	for _, n := range events {
		mask[n/8] |= 1 << (n % 8)
	}
	m := struct {
		device, length int32
		bits           *byte
	}{id, int32(len(mask)), &mask[0]}
	dynlib.Call4(x.selectEvents, s.d, win, uintptr(unsafe.Pointer(&m)), 1)
}

func (x *xiState) refresh(s *xWindow, w *Window) {
	var n int32
	p := dynlib.Call3(x.query, s.d, 0, uintptr(unsafe.Pointer(&n)))
	if p == 0 {
		return
	}
	defer dynlib.Call1(x.free, p)
	previous := x.devices
	x.devices = make(map[int32]*xiDeviceAxes)
	var caps hid.GestureCapabilities
	for _, d := range unsafe.Slice((*xiDevice)(unsafe.Pointer(p)), n) {
		if d.enabled == 0 || d.use != 3 {
			continue
		} // slave pointers only, keep core mouse motion
		a := &xiDeviceAxes{}
		if d.name != nil {
			var name []byte
			for i := 0; i < 256; i++ {
				b := *(*byte)(unsafe.Add(unsafe.Pointer(d.name), i))
				if b == 0 {
					break
				}
				name = append(name, b)
			}
			label := strings.ToLower(string(name))
			a.touchpad = strings.Contains(label, "touchpad") || strings.Contains(label, "trackpad")
		}
		for _, class := range unsafe.Slice(d.classes, d.count) {
			switch *(*int32)(class) {
			case 3:
				sc := (*xiScroll)(class)
				if sc.increment != 0 && (sc.direction == 1 || sc.direction == 2) {
					a.axes = append(a.axes, xiAxis{number: int(sc.number), axis: 2 - int(sc.direction), step: sc.increment})
				}
			case 8: // XITouchClassInfo: type, sourceid, mode, num_touches
				a.direct = x.minor >= 2 && (*[4]int32)(class)[2] == 1 // XIDirectTouch
			case 9:
				if x.minor >= 4 {
					caps.Available |= hid.GesturePinch | hid.GestureRotate | hid.GestureSwipe | hid.GestureLifecycle
				}
			}
		}
		if a.direct {
			x.devices[d.id] = a
		}
		if len(a.axes) > 0 {
			// Start from the server's valuator baseline when available.
			for _, class := range unsafe.Slice(d.classes, d.count) {
				if *(*int32)(class) != 2 {
					continue
				}
				val := (*struct {
					kind, source, number int32
					label                uintptr
					min, max, value      float64
				})(class)
				for i := range a.axes {
					if a.axes[i].number == int(val.number) {
						a.axes[i].last = val.value
						a.axes[i].ready = true
					}
				}
			}
			x.devices[d.id] = a
			if a.touchpad {
				caps.Available |= hid.GesturePan
			}
		}
	}
	// Slave events provide source identity without taking over the master
	// pointer's ordinary buttons or position.
	for id, d := range x.devices {
		if len(d.axes) > 0 {
			x.selectMask(s, s.id, id, 6)
		}
	}
	for id, old := range previous {
		if old.direct && (x.devices[id] == nil || !x.devices[id].direct) && !w.scriptedInput {
			w.cancelTouchSource(id)
		}
	}
	w.Touchpad.SetCapabilities(caps)
}

func (x *xiState) handle(w *Window, s *xWindow, event *xEvent) bool {
	c := (*xiCookie)(unsafe.Pointer(event))
	if c.kind != 35 || x.opcode == 0 || c.extension != x.opcode {
		return false
	}
	if dynlib.Call2(xlib["XGetEventData"], s.d, uintptr(unsafe.Pointer(c))) == 0 {
		return true
	}
	defer dynlib.Call2(xlib["XFreeEventData"], s.d, uintptr(unsafe.Pointer(c)))
	if c.event == 11 {
		if !w.scriptedInput {
			w.Navigation.Cancel()
			w.Touchpad.CancelAll()
		}
		clear(x.scale)
		clear(x.swipe)
		x.refresh(s, w)
		return true
	}
	if c.data == nil || w.scriptedInput {
		return true
	}
	h := (*xiHeader)(c.data)
	if h.window != s.id {
		return true
	}
	if c.event >= 18 && c.event <= 20 {
		x.touch(w, h)
		return true
	}
	if c.event == 6 {
		x.motion(w, (*xiMotion)(c.data))
		return true
	}
	if c.event < 27 || c.event > 32 {
		return true
	}
	g := (*xiGesture)(c.data)
	id := h.source
	e := hid.GestureEvent{ID: uint64(id), Source: hid.SourceTouchpad, Fields: hid.GesturePosition, Position: matrix.Vec2{matrix.Float(g.x), matrix.Float(g.y)}, Phase: hid.GesturePhase(1 + (c.event-27)%3)}
	delta := matrix.Vec2{matrix.Float(g.dx), matrix.Float(g.dy)}
	if c.event < 30 {
		p := (*xiPinch)(c.data)
		if p.flags&1 != 0 {
			e.Phase = hid.GestureCancel
		}
		if e.Phase == hid.GestureBegin {
			x.scale[id] = 1
		}
		if e.Phase == hid.GestureUpdate {
			e.Fields |= hid.GesturePan | hid.GestureRotate
			e.Pan = delta
			e.Rotation = -matrix.Deg2Rad(p.angle)
			if p.scale > 0 {
				if old := x.scale[id]; old > 0 {
					e.Scale = matrix.Float(p.scale / old)
					e.Fields |= hid.GesturePinch
				}
				x.scale[id] = p.scale
			}
		}
		if e.Phase >= hid.GestureEnd {
			delete(x.scale, id)
		}
	} else {
		if (*xiSwipe)(c.data).flags&1 != 0 {
			e.Phase = hid.GestureCancel
		}
		if e.Phase == hid.GestureBegin {
			delete(x.swipe, id)
		}
		x.swipe[id] = x.swipe[id].Add(delta)
		e.Fields |= hid.GestureSwipe
		e.Swipe = delta
		if e.Phase >= hid.GestureEnd {
			e.Swipe = x.swipe[id]
			delete(x.swipe, id)
		}
	}
	w.nativeGesture(e, matrix.Vec2{})
	return true
}

func (x *xiState) touch(w *Window, h *xiHeader) {
	if device := x.devices[h.source]; device != nil && device.direct {
		id := int64(h.source)<<32 | int64(uint32(h.detail))
		phase := [...]hid.TouchAction{hid.TouchActionDown, hid.TouchActionMove, hid.TouchActionUp}[h.event-18]
		w.directTouch(id, phase, float32(h.x), float32(h.y))
	}
}

// Retire only the removed device, including taps still queued for a later frame.
func (w *Window) cancelTouchSource(source int32) {
	queue := w.mobileMotion.queue[:0]
	for _, p := range w.mobileMotion.queue {
		if int32(p.id>>32) != source {
			queue = append(queue, p)
		}
	}
	w.mobileMotion.queue = queue
	for _, p := range w.Touch.Pointers {
		if int32(p.Id>>32) == source {
			w.Touch.CancelPointer(p.Id)
		}
	}
}

func (x *xiState) motion(w *Window, m *xiMotion) {
	d := x.devices[m.source]
	if d == nil || m.length <= 0 || m.mask == nil || m.values == nil {
		return
	}
	var wheel matrix.Vec2
	ptr := unsafe.Pointer(m.values)
	for i, b := range unsafe.Slice(m.mask, m.length) {
		for j := 0; j < 8; j++ {
			if b&(1<<j) == 0 {
				continue
			}
			v := *(*float64)(ptr)
			ptr = unsafe.Add(ptr, 8)
			for k := range d.axes {
				a := &d.axes[k]
				if a.number != 8*i+j {
					continue
				}
				if a.ready && v != a.last {
					delta := matrix.Float((v - a.last) / a.step)
					if a.axis == 1 {
						delta = -delta
					}
					wheel[a.axis] += delta
					x.scrollTime[a.axis] = m.timestamp
				}
				a.last, a.ready = v, true
			}
		}
	}
	if wheel == (matrix.Vec2{}) {
		return
	}
	if d.touchpad {
		w.nativeGesture(hid.GestureEvent{ID: uint64(m.source), Fields: hid.GesturePan | hid.GesturePosition, Position: matrix.Vec2{matrix.Float(m.x), matrix.Float(m.y)}, Pan: matrix.Vec2{-wheel[0] * 40, wheel[1] * 40}, Source: hid.SourceTouchpad}, wheel)
	} else {
		w.Mouse.SetScroll(w.Mouse.ScrollX+float32(wheel[0]), w.Mouse.ScrollY+float32(wheel[1]))
	}
}
