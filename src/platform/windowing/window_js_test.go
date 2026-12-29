package windowing

import (
	"syscall/js"
	"testing"

	"kaijuengine.com/engine/assets"
	"kaijuengine.com/platform/hid"
)

// Use Node's EventTargets with Go's own wasm runner. This exercises the same
// DOM listener, input queue and teardown code as a real canvas without a GPU.
func TestBrowserWindow(t *testing.T) {
	g := js.Global()
	if g.Get("document").Truthy() || !g.Get("EventTarget").Truthy() {
		t.Skip("requires Node with EventTarget")
	}
	window, doc, canvas := g.Get("EventTarget").New(), g.Get("EventTarget").New(), g.Get("EventTarget").New()
	for _, method := range []string{"addEventListener", "removeEventListener"} {
		g.Set(method, window.Get(method).Call("bind", window))
		defer g.Delete(method)
	}
	g.Set("document", doc)
	defer g.Delete("document")
	canvas.Set("style", map[string]any{})
	canvas.Set("clientWidth", 640)
	canvas.Set("clientHeight", 360)
	method := func(target js.Value, name string, value any) {
		f := js.FuncOf(func(js.Value, []js.Value) any { return value })
		t.Cleanup(f.Release)
		target.Set(name, f)
	}
	method(doc, "getElementById", canvas)
	method(doc, "hasFocus", true)
	method(canvas, "focus", nil)
	method(canvas, "getBoundingClientRect", map[string]any{"left": 10, "top": 20})
	w, err := New("Test", 320, 180, 0, 0, assets.NewMockDB(nil), nil)
	if err != nil {
		t.Fatal(err)
	}
	defer w.Destroy()
	if !w.WebCanvas().Equal(canvas) || w.Width() != 640 || w.Height() != 360 || canvas.Get("width").Int() != 640 {
		t.Fatal("wrong initial canvas or backing dimensions")
	}
	style := canvas.Get("style")
	w.HideCursor()
	w.ApplyCSSCursor(&CSSCursor{Fallback: "pointer"})
	if got := style.Get("cursor").String(); got != "none" {
		t.Fatalf("cursor after hover while hidden = %q, want none", got)
	}
	w.ShowCursor()
	if got := style.Get("cursor").String(); got != "pointer" {
		t.Fatalf("cursor when shown = %q, want pointer", got)
	}
	w.HideCursor()
	w.ApplyCSSCursor(nil)
	w.ShowCursor()
	if got := style.Get("cursor").String(); got != "default" {
		t.Fatalf("cursor after leaving while hidden = %q, want default", got)
	}
	event := func(target js.Value, name string, properties map[string]any) {
		e := g.Get("Event").New(name)
		for key, val := range properties {
			e.Set(key, val)
		}
		target.Call("dispatchEvent", e)
	}
	event(canvas, "keydown", map[string]any{"code": "KeyW", "repeat": false})
	event(canvas, "keydown", map[string]any{"code": "KeyW", "repeat": true})
	event(canvas, "mousedown", map[string]any{"clientX": 23, "clientY": 55, "button": 0})
	event(canvas, "touchstart", map[string]any{"changedTouches": []any{map[string]any{"identifier": 9, "clientX": 60, "clientY": 70, "force": 0.75}}})
	if w.Keyboard.KeyDown(hid.KeyboardKeyW) {
		t.Fatal("input bypassed frame queue")
	}
	w.Poll()
	if !w.Keyboard.KeyDown(hid.KeyboardKeyW) || len(w.Keyboard.KeyPresses()) != 1 {
		t.Fatal("missed or repeated key")
	}
	if !w.Mouse.Pressed(hid.MouseButtonLeft) || w.Mouse.SX != 13 || w.Mouse.SY != 35 {
		t.Fatal("mouse position or button")
	}
	if !w.Touch.Pressed() || w.Touch.Pointer(0).SX != 50 || w.Touch.Pointer(0).Pressure != 0.75 {
		t.Fatal("touch coordinates or pressure")
	}
	w.EndUpdate()
	event(window, "mouseup", map[string]any{"clientX": 900, "clientY": 900, "button": 0})
	event(canvas, "keyup", map[string]any{"code": "KeyW"})
	event(canvas, "touchend", map[string]any{"changedTouches": []any{map[string]any{"identifier": 9, "clientX": 60, "clientY": 70}}})
	canvas.Set("clientWidth", 720)
	w.handleCanvasResize(canvas)
	w.Poll()
	if !w.Keyboard.KeyUp(hid.KeyboardKeyW) || !w.Mouse.Released(hid.MouseButtonLeft) || !w.Touch.Released() {
		t.Fatal("release lost")
	}
	if w.Width() != 720 || canvas.Get("width").Int() != 720 {
		t.Fatal("resize lost")
	}
	w.EndUpdate()
	doc.Set("pointerLockElement", canvas)
	event(doc, "pointerlockchange", nil)
	event(canvas, "mousemove", map[string]any{"movementX": -8, "movementY": 5})
	w.Poll()
	if w.Mouse.DX != -8 || w.Mouse.DY != -5 {
		t.Fatal("locked mouse motion")
	}
	w.Destroy()
	event(canvas, "keydown", map[string]any{"code": "KeyA", "repeat": false})
	if len(w.web().pending) != 0 {
		t.Fatal("DOM listener survived teardown")
	}
}

func TestBrowserGamepad(t *testing.T) {
	w := NewHeadless(640, 360)
	pad := js.ValueOf(map[string]any{"buttons": []any{map[string]any{"pressed": true}}, "axes": []any{1, -1, 0, 0}})
	event := w.readGamepadState(0, pad)
	w.processGamepadStateEvent(&event)
	if !w.Gamepad.Available(0) || !w.Gamepad.IsButtonDown(0, hid.GamepadButtonActionBottom) || w.Gamepad.Axis(0, hid.GamepadAxisLeftVertical) != 1 {
		t.Fatal("browser controller mapping")
	}
}
