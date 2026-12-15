/******************************************************************************/
/* focus_miss_test.go                                                         */
/******************************************************************************/
/* MIT License, Copyright (c) 2015-present Brent Farris, (John 4:13-14)       */
/******************************************************************************/

package markup

import (
	"testing"

	"kaijuengine.com/engine/ui"
	"kaijuengine.com/engine/ui/markup/document"
	"kaijuengine.com/matrix"
	"kaijuengine.com/platform/hid"
)

func TestEditableControlCursor(t *testing.T) {
	host := newStylePerfHost(t)
	man := &ui.Manager{}
	man.Init(host)
	doc := DocumentFromHTMLString(man, `<!DOCTYPE html><html><body>
		<input id="plain" type="text">
		<textarea id="area" style="cursor: auto"></textarea>
		<input id="custom" type="number" style="cursor: pointer">
		<input id="disabled" type="text" disabled>
	</body></html>`, "", nil, nil, nil)
	scene := stylePerfScene{host: host}
	for range stylePerfWarmupFrames {
		scene.frame()
	}
	for id, want := range map[string]string{"plain": "text", "area": "text", "custom": "pointer", "disabled": ""} {
		e, ok := doc.GetElementById(id)
		if !ok {
			t.Fatalf("missing #%s", id)
		}
		metrics := e.RenderMetrics(stylePerfWindowWidth, stylePerfWindowHeight)
		cursor, _ := metrics["cursor"].(map[string]any)
		if got, _ := cursor["fallback"].(string); got != want {
			t.Errorf("#%s cursor = %q, want %q", id, got, want)
		}
	}
}

// focusMissCSS styles a box red while it has :focus. Outside standards mode a
// click switches :focus on and a press elsewhere switches it off.
const focusMissCSS = `
	body { margin: 0; }
	.box, button, .space { display: block; width: 100px; height: 40px; }
	.box { background-color: #000000; }
	.box:focus { background-color: #FF0000; }
`

// TestPressElsewhereEndsClickFocus clicks a :focus styled box and a button in
// a document without a doctype, then presses on other elements. A press that
// lands elsewhere ends what the click started: the box's :focus state and
// the button's focus. Their miss handlers are state miss handlers (see
// ui.UI.AddStateMissEvent), which presses reach only while the box is styled
// or the button has the focus.
func TestPressElsewhereEndsClickFocus(t *testing.T) {
	host := newStylePerfHost(t)
	man := &ui.Manager{}
	man.Init(host)
	doc := DocumentFromHTMLString(man, `<html><body><div id="box" class="box"></div>`+
		`<button id="button"></button><div id="space" class="space"></div></body></html>`,
		focusMissCSS, nil, nil, nil)
	if doc.StandardsMode {
		t.Fatal("the document is in standards mode, where a click does not switch :focus on")
	}
	element := func(id string) *document.Element {
		e, ok := doc.GetElementById(id)
		if !ok {
			t.Fatalf("the document has no #%s element", id)
		}
		return e
	}
	box, button, space := element("box"), element("button"), element("space")
	frame := func() {
		s := stylePerfScene{host: host}
		s.frame()
	}
	for range stylePerfWarmupFrames {
		frame()
	}
	// pointer moves the cursor over e, then runs the button change, if any,
	// on the next frame. Each step runs a second frame for the restyle the
	// first may have asked for. The cursor arrives a frame before the button
	// changes, so the element it left does not see the press as it exits.
	pointer := func(e *document.Element, button func(m *hid.Mouse)) {
		w := host.Window
		pos := e.UI.Entity().Transform.WorldPosition()
		for _, change := range []func(m *hid.Mouse){nil, button} {
			w.Mouse.EndUpdate()
			w.Mouse.SetPosition(pos.X()+stylePerfWindowWidth/2, stylePerfWindowHeight/2-pos.Y(),
				stylePerfWindowWidth, stylePerfWindowHeight)
			if change != nil {
				change(&w.Mouse)
			}
			w.Cursor.Poll()
			frame()
			frame()
		}
	}
	press := func(m *hid.Mouse) { m.SetDown(hid.MouseButtonLeft) }
	release := func(m *hid.Mouse) { m.SetUp(hid.MouseButtonLeft) }
	click := func(e *document.Element) {
		pointer(e, press)
		pointer(e, release)
	}
	red := matrix.ColorRGBInt(255, 0, 0)
	check := func(step string, wantStyled bool, wantFocus *document.Element) {
		t.Helper()
		if styled := box.UI.ToPanel().Color().Equals(red); styled != wantStyled {
			t.Errorf("after %s the box is styled: %v, want %v", step, styled, wantStyled)
		}
		var want *ui.UI
		if wantFocus != nil {
			want = wantFocus.UI
		}
		if got := doc.FocusedUI(); got != want {
			t.Errorf("after %s the focus is on %p, want %p", step, got, want)
		}
	}
	check("the first frames", false, nil)
	click(box)
	check("a click on the box", true, nil)
	click(space)
	check("a click elsewhere", false, nil)
	click(button)
	check("a click on the button", false, button)
	click(space)
	check("a second click elsewhere", false, nil)
	click(box)
	click(button)
	check("a click on the box, then the button", false, button)
	click(box)
	check("a click back on the box", true, nil)
	pointer(space, press)
	check("a press elsewhere", false, nil)
	pointer(space, release)
}
