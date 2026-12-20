package windowing

// #include <android/configuration.h>
// #include <android_native_app_glue.h>
import "C"

import (
	"kaijuengine.com/platform/hid"
)

func (w *Window) updateAndroidScale() {
	app := (*C.struct_android_app)(w.handle)
	if app == nil || app.config == nil {
		return
	}
	dpi := C.AConfiguration_getDensity(app.config)
	if dpi <= 0 || dpi == C.ACONFIGURATION_DENSITY_NONE || dpi == C.ACONFIGURATION_DENSITY_ANY {
		return
	}
	old := w.UIScale()
	w.displayScale = float32(dpi) / C.ACONFIGURATION_DENSITY_MEDIUM
	if old != w.UIScale() {
		w.OnDisplayScaleChanged.Execute()
	}
}

//export goAndroidCommand
func goAndroidCommand(id C.uint64_t, cmd C.int32_t) {
	value, ok := windowLookup.Load(uint64(id))
	if !ok {
		return
	}
	w := value.(*Window)
	switch cmd {
	case C.APP_CMD_SAVE_STATE:
		// The NDK acknowledges this command when the callback returns.
		w.OnSaveState.Execute()
	case C.APP_CMD_LOST_FOCUS, C.APP_CMD_TERM_WINDOW, C.APP_CMD_PAUSE, C.APP_CMD_WINDOW_RESIZED:
		w.androidMotion.cancel()
	case C.APP_CMD_CONFIG_CHANGED, C.APP_CMD_INIT_WINDOW:
		w.updateAndroidScale()
	}
}

//export goAndroidMotion
func goAndroidMotion(id C.uint64_t, event *C.AInputEvent) C.int32_t {
	value, ok := windowLookup.Load(uint64(id))
	if !ok {
		return 0
	}
	w := value.(*Window)
	if w.scriptedInput {
		return 1
	}
	if w.androidMotion.read(event) {
		return 1
	}
	return 0
}

func (m *androidMotion) read(event *C.AInputEvent) bool {
	raw := C.AMotionEvent_getAction(event)
	action := raw & C.AMOTION_EVENT_ACTION_MASK
	// Cancellation can arrive after the device has discarded its pointers.
	if action == C.AMOTION_EVENT_ACTION_CANCEL {
		m.cancel()
		return true
	}
	idx := C.size_t((raw & C.AMOTION_EVENT_ACTION_POINTER_INDEX_MASK) >> C.AMOTION_EVENT_ACTION_POINTER_INDEX_SHIFT)
	count := C.AMotionEvent_getPointerCount(event)
	if idx >= count {
		return false
	}
	tool := C.AMotionEvent_getToolType(event, idx)
	if tool != C.AMOTION_EVENT_TOOL_TYPE_FINGER && tool != C.AMOTION_EVENT_TOOL_TYPE_STYLUS && tool != C.AMOTION_EVENT_TOOL_TYPE_ERASER {
		return false
	}
	var state int
	switch action {
	case C.AMOTION_EVENT_ACTION_DOWN, C.AMOTION_EVENT_ACTION_POINTER_DOWN:
		state = hid.StylusActionDown
	case C.AMOTION_EVENT_ACTION_UP, C.AMOTION_EVENT_ACTION_POINTER_UP:
		// MotionEvent.FLAG_CANCELED marks an individual rejected contact.
		// A rejected finger must not interrupt a concurrent pen stroke.
		if C.AMotionEvent_getFlags(event)&0x20 != 0 {
			if tool == C.AMOTION_EVENT_TOOL_TYPE_FINGER {
				m.enqueue(motionPoint{rejectTouch: true})
			} else {
				m.cancel()
			}
			return true
		}
		state = hid.StylusActionUp
	case C.AMOTION_EVENT_ACTION_MOVE:
		state = hid.StylusActionMove
	case C.AMOTION_EVENT_ACTION_HOVER_ENTER, C.AMOTION_EVENT_ACTION_HOVER_MOVE:
		state = hid.StylusActionHoverMove
	case C.AMOTION_EVENT_ACTION_HOVER_EXIT:
		state = hid.StylusActionHoverExit
	default:
		return false
	}
	for i := C.size_t(0); i < count; i++ {
		if state != hid.StylusActionMove && i != idx {
			continue
		}
		kind := C.AMotionEvent_getToolType(event, i)
		pen := kind == C.AMOTION_EVENT_TOOL_TYPE_STYLUS || kind == C.AMOTION_EVENT_TOOL_TYPE_ERASER
		if !pen && kind != C.AMOTION_EVENT_TOOL_TYPE_FINGER {
			continue
		}
		s := motionPoint{
			id: int64(C.AMotionEvent_getPointerId(event, i)), state: state, pen: pen,
			x: float32(C.AMotionEvent_getX(event, i)), y: float32(C.AMotionEvent_getY(event, i)),
			pressure: float32(C.AMotionEvent_getPressure(event, i)),
		}
		if pen {
			s.distance = float32(C.AMotionEvent_getAxisValue(event, C.AMOTION_EVENT_AXIS_DISTANCE, i))
			s.eraser = kind == C.AMOTION_EVENT_TOOL_TYPE_ERASER
			s.primary = C.AMotionEvent_getButtonState(event)&C.AMOTION_EVENT_BUTTON_STYLUS_PRIMARY != 0
		}
		m.enqueue(s)
	}
	return true
}
