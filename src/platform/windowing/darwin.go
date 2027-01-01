//go:build darwin && !ios

package windowing

import (
	"runtime"
	"sync"
	"sync/atomic"
	"time"
	"unsafe"

	"kaijuengine.com/matrix"
	"kaijuengine.com/platform/dynlib"
	"kaijuengine.com/platform/hid"
)

// AppKit owns these objects on the process main thread. Only scalar event
// data and copied paths cross to the engine thread, during Window.Poll.
type cocoaWindow struct {
	width, height int32
	win, view     uintptr
	events        []cocoaEvent
	focused       bool
	touchIDs      map[int64]uintptr
	nextTouch     int64
}
type cocoaEvent struct {
	text         string
	repeat       bool
	gesture      hid.GestureEvent
	touchID      int64
	touchPhase   hid.TouchAction
	kind         uintptr
	x, y, button int32
	dx, dy       float32
	down         bool
	paths        []string
}

var (
	send                                                 = dynlib.Message
	class                                                = dynlib.Class
	ns                                                   = dynlib.NSString
	app, viewClass, warpMouse, associateMouse, retainSEL uintptr
	windowsByID                                          = map[uintptr]*cocoaWindow{}
	mainJobs                                             = make(chan func())
	stopApp                                              = make(chan struct{})
	renderMu                                             sync.Mutex
	tracking                                             atomic.Bool
)

func init() { runtime.LockOSThread() }

func onMain(fn func()) {
	done := make(chan struct{})
	mainJobs <- func() { fn(); close(done) }
	<-done
}

func CocoaRunApp() {
	dynlib.Framework("AppKit")
	dynlib.Framework("QuartzCore")
	graphics := dynlib.Framework("CoreGraphics")
	warpMouse = graphics.MustLookup("CGWarpMouseCursorPosition")
	associateMouse = graphics.MustLookup("CGAssociateMouseAndMouseCursorPosition")
	retainSEL = dynlib.Selector("retain")
	pool := dynlib.Pool()
	app = send(class("NSApplication"), "sharedApplication")
	send(app, "setActivationPolicy:", 0)
	registerView()
	touchEvents = send(class("NSMutableArray"), "new")
	defer send(touchEvents, "release")
	addObjectSEL = dynlib.Selector("addObject:")
	send(app, "finishLaunching")
	send(app, "activateIgnoringOtherApps:", 1)
	mode := *(*uintptr)(unsafe.Pointer(dynlib.Framework("Foundation").MustLookup("NSDefaultRunLoopMode")))
	pool()
	// Pump AppKit even when the engine is waiting for a swapchain or loading.
	// A queued request never blocks behind a wait for the next user event.
	tick := time.NewTicker(time.Millisecond)
	defer tick.Stop()
	for {
		select {
		case <-stopApp:
			return
		case job := <-mainJobs:
			pool := dynlib.Pool()
			job()
			pool()
		case <-tick.C:
			pumpCocoa(mode)
		}
	}
}
func CocoaStopApp() { close(stopApp) }

func pumpCocoa(mode uintptr) {
	defer dynlib.Pool()()
	until := send(class("NSDate"), "distantPast")
	for range 128 {
		e := send(app, "nextEventMatchingMask:untilDate:inMode:dequeue:", ^uintptr(0), until, mode, 1)
		if e == 0 {
			break
		}
		if state := windowsByID[send(e, "window")]; state != nil {
			state.capture(e)
		}
		// sendEvent: may enter AppKit's nested tracking loop until a drag ends.
		tracking.Store(true)
		renderMu.Lock()
		send(app, "sendEvent:", e)
		renderMu.Unlock()
		tracking.Store(false)
		collectCallbacks()
	}
	renderMu.Lock()
	send(app, "updateWindows")
	renderMu.Unlock()
	collectCallbacks()
}
func (s *cocoaWindow) capture(e uintptr) {
	kind := send(e, "type")
	event := cocoaEvent{kind: kind}
	switch kind {
	case 1, 2, 3, 4, 5, 6, 7, 25, 26, 27:
		pos := dynlib.FloatMessage(e, "locationInWindow", [4]float64{}).Returned
		event.x = int32(pos[0])
		event.y = int32(dynlib.Rect(s.view, "bounds")[3] - pos[1])
		if kind == 5 || kind == 6 || kind == 7 || kind == 27 {
			event.dx = float32(scalar(e, "deltaX"))
			event.dy = float32(scalar(e, "deltaY"))
		} else {
			btn := send(e, "buttonNumber")
			if btn > 4 {
				return
			}
			event.button = [5]int32{nativeMouseButtonLeft, nativeMouseButtonRight, nativeMouseButtonMiddle, nativeMouseButtonX1, nativeMouseButtonX2}[btn]
			event.down = kind == 1 || kind == 3 || kind == 25
		}
	case 22, 18, 30, 31: // scrollWheel, rotate, magnify, swipe
		pos := dynlib.FloatMessage(e, "locationInWindow", [4]float64{}).Returned
		g := &event.gesture
		g.ID = uint64(kind)
		g.Position = matrix.Vec2{matrix.Float(pos[0]), matrix.Float(dynlib.Rect(s.view, "bounds")[3] - pos[1])}
		g.Fields = hid.GesturePosition
		g.Source = hid.SourceTouchpad
		phase := send(e, "phase")
		switch kind {
		case 22:
			event.dx = float32(scalar(e, "scrollingDeltaX"))
			event.dy = float32(scalar(e, "scrollingDeltaY"))
			// AppKit already applies the user's scrolling direction. Only the
			// historical mouse projection undoes vertical natural scrolling.
			if send(e, "hasPreciseScrollingDeltas") != 0 {
				g.Source = hid.SourceUnknown
				g.Fields |= hid.GesturePan
				g.Pan = matrix.NewVec2(event.dx, event.dy)
				if momentum := send(e, "momentumPhase"); momentum != 0 {
					phase = momentum
					g.Momentum = true
				}
			} else {
				g.Fields = 0
			}
			if byte(send(e, "isDirectionInvertedFromDevice")) != 0 {
				event.dy = -event.dy
			}
		case 30:
			g.Fields |= hid.GesturePinch
			g.Scale = 1 + matrix.Float(scalar(e, "magnification"))
		case 18:
			// NSEvent.rotation returns float, unlike CGFloat magnification.
			bits := scalar(e, "rotation")
			g.Fields |= hid.GestureRotate
			g.Rotation = matrix.Deg2Rad(*(*float32)(unsafe.Pointer(&bits)))
		case 31:
			g.Fields |= hid.GestureSwipe
			g.Swipe = matrix.Vec2{-matrix.Float(scalar(e, "deltaX")), matrix.Float(scalar(e, "deltaY"))}
			phase = 0
		}
		switch {
		case phase&16 != 0:
			g.Phase = hid.GestureCancel
		case phase&8 != 0:
			g.Phase = hid.GestureEnd
		case phase&1 != 0:
			g.Phase = hid.GestureBegin
		case phase&6 != 0:
			g.Phase = hid.GestureUpdate
		case phase&32 != 0:
			return
		}
	case 10, 11, 12:
		event.button = int32(uint16(send(e, "keyCode")))
		event.down = kind == 10
		if kind == 10 {
			event.repeat = byte(send(e, "isARepeat")) != 0
			if send(e, "modifierFlags")&(1<<20|1<<18) == 0 {
				event.text = dynlib.GoString(send(e, "characters"))
			}
			if event.repeat && event.text == "" {
				return
			}
		}
		if kind == 12 {
			var bit uintptr
			switch event.button {
			case 0x39:
				bit = 0
			case 0x38, 0x3c:
				bit = 1 << 17
			case 0x3b, 0x3e:
				bit = 1 << 18
			case 0x3a, 0x3d:
				bit = 1 << 19
			case 0x37, 0x36:
				bit = 1 << 20
			default:
				return
			}
			event.down = send(e, "modifierFlags")&bit != 0
		}
	default:
		return
	}
	s.events = append(s.events, event)
}
func scalar(obj uintptr, sel string) float64 {
	return dynlib.FloatMessage(obj, sel, [4]float64{}).Returned[0]
}

// These methods execute under the native ABI during sendEvent:. They only
// record Objective-C handles and numeric values. They never enter Go from a
// foreign stack. The event pump drains them before releasing the current pool.
//
//go:linkname shouldCloseIMP kaijuShouldClose
var shouldCloseIMP byte

//go:linkname touchEventIMP kaijuTouchEvent
var touchEventIMP byte

var touchEvents, addObjectSEL uintptr

//go:linkname dragYesIMP kaijuDragYes
var dragYesIMP byte

//go:linkname performDragIMP kaijuPerformDrag
var performDragIMP byte

var closedView, dropView, dropURLs, objcSend, locationSEL, pasteboardSEL, readSEL, urlClasses uintptr
var dropX, dropY float64

func registerView() {
	name := append([]byte("KaijuMetalView"), 0)
	viewClass = dynlib.Call3(dynlib.ObjCSymbol("objc_allocateClassPair"), class("NSView"), uintptr(unsafe.Pointer(&name[0])), 0)
	if viewClass == 0 {
		panic("cannot register KaijuMetalView")
	}
	method := func(sel, signature string, impl *byte) {
		enc := append([]byte(signature), 0)
		if byte(dynlib.Call4(dynlib.ObjCSymbol("class_addMethod"), viewClass, dynlib.Selector(sel), uintptr(unsafe.Pointer(impl)), uintptr(unsafe.Pointer(&enc[0])))) == 0 {
			panic(sel)
		}
	}
	flag := "c@:@"
	if runtime.GOARCH == "arm64" {
		flag = "B@:@"
	}
	method("windowShouldClose:", flag, &shouldCloseIMP)
	for _, sel := range []string{"touchesBeganWithEvent:", "touchesMovedWithEvent:", "touchesEndedWithEvent:", "touchesCancelledWithEvent:"} {
		method(sel, "v@:@", &touchEventIMP)
	}
	method("draggingEntered:", "Q@:@", &dragYesIMP)
	method("draggingUpdated:", "Q@:@", &dragYesIMP)
	method("prepareForDragOperation:", flag, &dragYesIMP)
	method("performDragOperation:", flag, &performDragIMP)
	dynlib.Call1(dynlib.ObjCSymbol("objc_registerClassPair"), viewClass)
	objcSend = dynlib.ObjCSymbol("objc_msgSend")
	locationSEL = dynlib.Selector("draggingLocation")
	pasteboardSEL = dynlib.Selector("draggingPasteboard")
	readSEL = dynlib.Selector("readObjectsForClasses:options:")
	urlClasses = send(send(class("NSArray"), "arrayWithObject:", class("NSURL")), "retain")
}
func collectCallbacks() {
	// AppKit may call several methods during a nested tracking loop. The
	// array keeps events alive until we are back on the Go main thread.
	if count := send(touchEvents, "count"); count != 0 {
		for i := range count {
			e := send(touchEvents, "objectAtIndex:", i)
			if s := windowsByID[send(e, "window")]; s != nil {
				s.captureTouches(e)
			}
		}
		send(touchEvents, "removeAllObjects")
	}
	if closedView == 0 && dropView == 0 {
		return
	}
	for _, s := range windowsByID {
		if s.view == closedView {
			s.events = append(s.events, cocoaEvent{kind: cocoaClose})
		}
		if s.view == dropView {
			d := cocoaEvent{kind: cocoaDrop, x: int32(dropX), y: int32(dynlib.Rect(s.view, "bounds")[3] - dropY)}
			for i := range send(dropURLs, "count") {
				url := send(dropURLs, "objectAtIndex:", i)
				if byte(send(url, "isFileURL")) != 0 {
					d.paths = append(d.paths, dynlib.GoString(send(url, "path")))
				}
			}
			if len(d.paths) > 0 {
				s.events = append(s.events, d)
			}
		}
	}
	send(dropURLs, "release")
	closedView, dropView, dropURLs = 0, 0, 0
}

const (
	cocoaClose = 1000 + iota
	cocoaDrop
	cocoaTouch
)
