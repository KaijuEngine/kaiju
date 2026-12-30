/******************************************************************************/
/* ui_pointer_test.go                                                         */
/******************************************************************************/
/* MIT License, Copyright (c) 2015-present Brent Farris, (John 4:13-14)       */
/******************************************************************************/

package ui

import (
	"fmt"
	"runtime"
	"slices"
	"strings"
	"testing"

	"kaijuengine.com/engine"
	"kaijuengine.com/matrix"
	"kaijuengine.com/platform/hid"
	"kaijuengine.com/platform/windowing"
)

// Equivalence tests for the targeted updates of frames with pointer input.
//
// Each test drives one script of input through two copies of a scene: one
// whose manager updates every element on every frame (see
// Manager.fullUpdates), as frames with button and wheel input used to, and
// one that updates only the elements the input can reach (see
// Manager.updateTargets). Both record the events their elements get and,
// after every frame, the pointer state of every element, the hovered
// elements, the focus and the scroll position. The records must match.
//
// The scene has fewer elements than an update chunk, so both managers update
// their elements on one thread in a fixed order, and the events reach the
// group in the same order.

// pointerScene is one copy of the scene, at the top left of the window:
//
//	root (1200x800, no background)
//	├── button, with doomed inside it, in front
//	├── outer, with inner inside it
//	├── overA and overB, overlapping at the same depth, and overTop in
//	│   front of both
//	├── list, which scrolls six rows vertically
//	├── fieldA and fieldB, which take the focus when clicked
//	├── source, which starts a drag, and target, which takes the drop
//	├── disabled, a disabled element
//	├── hidden, an element shown only by some scripts
//	├── inputA and inputB, text inputs
//	├── select, whose list of three options opens below it
//	├── text, a selectable label
//	├── styled, which a click styles and a press elsewhere unstyles, like a
//	│   markup element's :focus rules outside standards mode
//	├── owner, which takes the focus when pressed and gives it up when a
//	│   press lands elsewhere, like a markup button
//	└── card, styled like styled, with inputC inside it
//
// The controls after hidden have only state miss handlers (see
// AddStateMissEvent), so a press updates them only while they are in the
// state their handlers undo.
type pointerScene struct {
	host  *engine.Host
	man   *Manager
	root  *Panel
	elems map[string]*UI
	names map[*UI]string
	log   []string
	frame int
	// styled records which of styled and card are styled.
	styled map[string]bool
	// targetedButtonFrames counts the frames with button or wheel input that
	// updated only some elements.
	targetedButtonFrames int
}

// pointerStep sets the input of one frame, and may change the scene.
type pointerStep func(sc *pointerScene)

// pointerTestDrag is the drag data that source sets when its drag starts.
type pointerTestDrag struct{}

func (pointerTestDrag) DragUpdate() {}

// pointerEventNames are the events the scene records, by type.
var pointerEventNames = map[EventType]string{
	EventTypeEnter: "enter", EventTypeMove: "move", EventTypeExit: "exit",
	EventTypeDown: "down", EventTypeUp: "up", EventTypeClick: "click",
	EventTypeDoubleClick: "double-click", EventTypeRightDown: "right-down",
	EventTypeRightUp: "right-up", EventTypeRightClick: "right-click",
	EventTypeMiss: "miss", EventTypeDragStart: "drag-start",
	EventTypeDragEnd: "drag-end", EventTypeDrop: "drop",
	EventTypeDropEnter: "drop-enter", EventTypeDropExit: "drop-exit",
	EventTypeScroll: "scroll", EventTypeFocus: "focus", EventTypeBlur: "blur",
}

// pointerClickEvents are the events of an element that is clicked.
var pointerClickEvents = []EventType{EventTypeEnter, EventTypeExit, EventTypeDown,
	EventTypeUp, EventTypeClick}

func newPointerScene(t *testing.T, fullUpdates bool) *pointerScene {
	t.Helper()
	t.Cleanup(func() { windowing.SetDragData(nil) })
	host := newHeadlessUIHost(t)
	sc := &pointerScene{
		host:   host,
		man:    &Manager{Host: host, fullUpdates: fullUpdates},
		elems:  map[string]*UI{},
		names:  map[*UI]string{},
		styled: map[string]bool{},
	}
	t.Cleanup(sc.man.Group.ClearFocus)
	sc.root = sc.panel(nil, "root", 0, 0, 1200, 800)

	button := sc.panel(sc.root, "button", 20, 20, 160, 40)
	sc.watch("button", EventTypeEnter, EventTypeMove, EventTypeExit, EventTypeDown,
		EventTypeUp, EventTypeClick, EventTypeDoubleClick, EventTypeRightDown,
		EventTypeRightUp, EventTypeRightClick, EventTypeMiss, EventTypeDragStart,
		EventTypeDragEnd)
	sc.panel(button, "doomed", 100, 5, 40, 30)
	sc.watch("doomed", EventTypeDown, EventTypeUp, EventTypeClick, EventTypeMiss)

	outer := sc.panel(sc.root, "outer", 20, 100, 300, 200)
	sc.watch("outer", append(pointerClickEvents, EventTypeMiss)...)
	sc.panel(outer, "inner", 50, 50, 100, 60)
	sc.watch("inner", pointerClickEvents...)

	sc.panel(sc.root, "overA", 400, 20, 120, 80)
	sc.watch("overA", pointerClickEvents...)
	sc.panel(sc.root, "overB", 460, 40, 120, 80)
	sc.watch("overB", pointerClickEvents...)
	sc.panel(sc.root, "overTop", 480, 50, 30, 30).layout.SetZ(1)
	sc.watch("overTop", pointerClickEvents...)

	list := sc.panel(sc.root, "list", 400, 200, 200, 150)
	list.SetScrollDirection(PanelScrollDirectionVertical)
	sc.watch("list", EventTypeEnter, EventTypeExit, EventTypeScroll)
	for i := range 6 {
		row := sc.man.Add().ToPanel()
		row.Init(nil, ElementTypePanel)
		row.DontFitContent()
		row.layout.Scale(180, 60)
		setTestBackground(row)
		list.AddChild(row.Base())
		sc.name(row.Base(), fmt.Sprintf("row%d", i))
		sc.watch(sc.names[row.Base()], EventTypeEnter, EventTypeExit, EventTypeClick)
	}

	for _, name := range []string{"fieldA", "fieldB"} {
		y := float32(20)
		if name == "fieldB" {
			y = 70
		}
		field := sc.panel(sc.root, name, 700, y, 150, 30).Base()
		sc.watch(name, EventTypeClick, EventTypeMiss, EventTypeFocus, EventTypeBlur)
		field.AddEvent(EventTypeClick, func() { sc.man.Group.Focus(field) })
		field.AddEvent(EventTypeMiss, func() {
			if sc.man.Group.Focused() == field {
				sc.man.Group.Focus(nil)
			}
		})
	}

	source := sc.panel(sc.root, "source", 700, 200, 80, 80).Base()
	sc.watch("source", EventTypeDown, EventTypeUp, EventTypeClick, EventTypeDragStart, EventTypeDragEnd)
	source.AddEvent(EventTypeDragStart, func() { windowing.SetDragData(pointerTestDrag{}) })
	source.AddEvent(EventTypeDragEnd, func() { windowing.SetDragData(nil) })
	sc.panel(sc.root, "target", 900, 200, 120, 120)
	sc.watch("target", EventTypeEnter, EventTypeExit, EventTypeUp, EventTypeDrop,
		EventTypeDropEnter, EventTypeDropExit)

	sc.panel(sc.root, "disabled", 20, 400, 100, 40).Base().SetDisabled(true)
	sc.watch("disabled", append(pointerClickEvents, EventTypeMiss)...)
	sc.panel(sc.root, "hidden", 20, 460, 100, 40)
	sc.watch("hidden", append(pointerClickEvents, EventTypeMiss)...)

	sc.addControls()

	for range uiPerfWarmupFrames {
		sc.step(nil)
	}
	// Hidden once laid out, so showing it again needs no layout.
	sc.elems["hidden"].entity.Deactivate()
	sc.step(nil)
	sc.log = sc.log[:0]
	return sc
}

// panel adds a w by h panel with a stand-in background to parent, offset by
// x and y from its top left, and names it. Without a parent the panel is
// the root, which has no background.
func (sc *pointerScene) panel(parent *Panel, name string, x, y, w, h float32) *Panel {
	p := sc.man.Add().ToPanel()
	p.Init(nil, ElementTypePanel)
	p.DontFitContent()
	p.layout.Scale(w, h)
	if parent != nil {
		setTestBackground(p)
		p.layout.SetPositioning(PositioningAbsolute)
		p.layout.SetOffset(x, y)
		parent.AddChild(p.Base())
	}
	sc.name(p.Base(), name)
	return p
}

// addControls adds the controls of the scene that have only state miss
// handlers. None of them gets a handler that the scene records misses with,
// which would make every press update it: their misses show in the states
// that record logs, and in the logs of the state miss handlers below, which
// log only when they change something.
func (sc *pointerScene) addControls() {
	sc.input(sc.root, "inputA", 20, 520)
	sc.input(sc.root, "inputB", 240, 520)

	sel := sc.man.Add().ToSelect()
	sel.Init("Pick", []SelectOption{{Name: "One", Value: "1"},
		{Name: "Two", Value: "2"}, {Name: "Three", Value: "3"}})
	sc.place(sc.root, sel.Base(), 460, 520, 200, 30)
	sc.name(sel.Base(), "select")
	sc.name(sel.OptionsPanel().Base(), "selectList")
	for i := range sel.SelectData().options {
		sc.name(sel.SelectData().options[i].target, fmt.Sprintf("option%d", i))
	}
	sc.watch("select", EventTypeClick)

	text := sc.man.Add().ToLabel()
	text.Init("hello world")
	text.SetSelectable(true)
	sc.place(sc.root, text.Base(), 700, 520, 200, 30)
	sc.name(text.Base(), "text")

	sc.styleOnClick(sc.panel(sc.root, "styled", 920, 520, 100, 30).Base())

	owner := sc.panel(sc.root, "owner", 920, 400, 100, 30).Base()
	sc.watch("owner", EventTypeDown, EventTypeFocus, EventTypeBlur)
	owner.AddEvent(EventTypeDown, func() { sc.man.Group.Focus(owner) })
	owner.AddStateMissEvent(func() {
		if sc.man.Group.Focused() == owner {
			sc.log = append(sc.log, fmt.Sprintf("%d owner gives up the focus", sc.frame))
			sc.man.Group.Focus(nil)
		}
	})

	card := sc.panel(sc.root, "card", 20, 680, 400, 100)
	sc.styleOnClick(card.Base())
	sc.input(card, "inputC", 20, 20)
}

// input adds a 200 by 30 text input to parent, offset by x and y from its
// top left, and names it.
func (sc *pointerScene) input(parent *Panel, name string, x, y float32) {
	input := sc.man.Add().ToInput()
	input.Init(name)
	sc.place(parent, input.Base(), x, y, 200, 30)
	sc.name(input.Base(), name)
	sc.watch(name, EventTypeDown, EventTypeClick)
}

// place sizes elm w by h and adds it to parent, offset by x and y from its
// top left.
func (sc *pointerScene) place(parent *Panel, elm *UI, x, y, w, h float32) {
	elm.layout.Scale(w, h)
	elm.layout.SetPositioning(PositioningAbsolute)
	elm.layout.SetOffset(x, y)
	parent.AddChild(elm)
}

// styleOnClick styles elm when it is clicked and unstyles it when a press
// lands elsewhere, the way markup switches :focus rules outside standards
// mode: through a state miss handler, and watching misses while styled.
func (sc *pointerScene) styleOnClick(elm *UI) {
	name := sc.names[elm]
	sc.watch(name, EventTypeClick)
	elm.AddEvent(EventTypeClick, func() {
		sc.styled[name] = true
		elm.WatchMisses(true)
	})
	elm.AddStateMissEvent(func() {
		if sc.styled[name] {
			sc.log = append(sc.log, fmt.Sprintf("%d %s unstyled", sc.frame, name))
		}
		sc.styled[name] = false
		elm.WatchMisses(false)
	})
}

func (sc *pointerScene) name(elm *UI, name string) {
	sc.elems[name] = elm
	sc.names[elm] = name
}

// watch records the events of types evts that the element called name gets.
func (sc *pointerScene) watch(name string, evts ...EventType) {
	elm := sc.elems[name]
	for _, evt := range evts {
		elm.AddEvent(evt, func() {
			sc.log = append(sc.log, fmt.Sprintf("%d %s %s", sc.frame, name, pointerEventNames[evt]))
		})
	}
}

// step runs one frame like the host: the last frame's input ends, set gives
// this frame's input, then the manager update, the events it requested, and
// the transform updates run. The pointer state is recorded after the frame.
func (sc *pointerScene) step(set pointerStep) {
	w := sc.host.Window
	w.Mouse.EndUpdate()
	if set != nil {
		set(sc)
	}
	w.Cursor.Poll()
	sc.frame++
	sc.man.update(uiPerfFrameDelta)
	if sc.man.updatingTargets && sc.man.readPointerInput().buttons() {
		sc.targetedButtonFrames++
	}
	sc.man.Group.lateUpdate()
	sc.host.WorkGroup().Execute(matrix.TransformWorkGroup, sc.host.Threads())
	sc.host.WorkGroup().Execute(matrix.TransformResetWorkGroup, sc.host.Threads())
	sc.record()
}

// record logs the pointer state of every element after a frame.
func (sc *pointerScene) record() {
	var b strings.Builder
	fmt.Fprintf(&b, "%d state:", sc.frame)
	names := make([]string, 0, len(sc.elems))
	for name := range sc.elems {
		names = append(names, name)
	}
	slices.Sort(names)
	for _, name := range names {
		elm := sc.elems[name]
		if !elm.IsValid() {
			continue
		}
		flags := ""
		for _, f := range []struct {
			bit  uiBits
			mark string
		}{{uiBitsHovering, "h"}, {uiBitsIsDown, "d"}, {uiBitsIsRightDown, "r"},
			{uiBitsDrag, "g"}, {uiBitsCantMiss, "c"}} {
			if elm.flags&f.bit != 0 {
				flags += f.mark
			}
		}
		if flags != "" {
			fmt.Fprintf(&b, " %s=%s", name, flags)
		}
	}
	b.WriteString(" hovered=")
	for _, elm := range sc.man.Hovered() {
		b.WriteString(sc.names[elm] + ",")
	}
	b.WriteString(" focus=" + sc.names[sc.man.Group.Focused()])
	fmt.Fprintf(&b, " scroll=%g", sc.elems["list"].ToPanel().ScrollY())
	for _, name := range []string{"inputA", "inputB", "inputC"} {
		if elm := sc.elems[name]; elm.IsValid() && elm.ToInput().IsFocused() {
			b.WriteString(" editing=" + name)
		}
	}
	if sel := sc.elems["select"]; sel.IsValid() {
		fmt.Fprintf(&b, " open=%v", sel.ToSelect().IsOpen())
	}
	if text := sc.elems["text"]; text.IsValid() {
		ld := text.ToLabel().LabelData()
		fmt.Fprintf(&b, " selection=%d-%d", ld.selStart, ld.selEnd)
	}
	fmt.Fprintf(&b, " styled=%v,%v", sc.styled["styled"], sc.styled["card"])
	fmt.Fprintf(&b, " cursor=%d", sc.host.Window.CursorChanges())
	sc.log = append(sc.log, b.String())
}

// over moves the cursor to the center of the element called name, shifted
// right by dx and up by dy pixels.
func over(name string, dx, dy float32) pointerStep {
	return func(sc *pointerScene) {
		pos := sc.elems[name].entity.Transform.WorldPosition()
		overWindow(float32(pos.X())+dx+uiPerfWindowWidth/2, uiPerfWindowHeight/2-float32(pos.Y())-dy)(sc)
	}
}

// overScrollBar moves the cursor to the middle of the list's vertical scroll
// bar, shifted down by dy pixels.
func overScrollBar(dy float32) pointerStep {
	return func(sc *pointerScene) {
		bar := sc.elems["list"].ToPanel().PanelData().scrollBarY.Base()
		pos := bar.entity.Transform.WorldPosition()
		overWindow(float32(pos.X()+uiPerfWindowWidth/2), uiPerfWindowHeight/2-float32(pos.Y())+dy)(sc)
	}
}

// overWindow moves the cursor to x, y from the top left of the window.
func overWindow(x, y float32) pointerStep {
	return func(sc *pointerScene) {
		sc.host.Window.Mouse.SetPosition(x, y, uiPerfWindowWidth, uiPerfWindowHeight)
	}
}

// outside moves the cursor inside the window but away from every element.
var outside = overWindow(1500, 900)

func press(button int) pointerStep {
	return func(sc *pointerScene) { sc.host.Window.Mouse.SetDown(button) }
}

func release(button int) pointerStep {
	return func(sc *pointerScene) { sc.host.Window.Mouse.SetUp(button) }
}

func wheel(dy float32) pointerStep {
	return func(sc *pointerScene) { sc.host.Window.Mouse.SetScroll(0, dy) }
}

// both runs the steps in one frame.
func both(steps ...pointerStep) pointerStep {
	return func(sc *pointerScene) {
		for _, step := range steps {
			step(sc)
		}
	}
}

var (
	idle      pointerStep = func(*pointerScene) {}
	leftDown              = press(hid.MouseButtonLeft)
	leftUp                = release(hid.MouseButtonLeft)
	rightDown             = press(hid.MouseButtonRight)
	rightUp               = release(hid.MouseButtonRight)
)

// recentClick makes the last click on the element called name count as just
// now, so the next one is a double click: the headless host's clock does not
// advance.
func recentClick(name string) pointerStep {
	return func(sc *pointerScene) { sc.elems[name].lastClick = 1e-9 }
}

// destroy destroys the element called name and its children, the way the
// host does at the start of the next frame.
func destroy(name string) pointerStep {
	return func(sc *pointerScene) {
		elm := sc.elems[name]
		entities := []*engine.Entity{elm.Entity()}
		for i := 0; i < len(entities); i++ {
			entities = append(entities, entities[i].Children...)
		}
		sc.host.DestroyEntity(elm.Entity())
		for _, e := range entities {
			e.ForceCleanup()
		}
	}
}

// show activates the element called name.
func show(name string) pointerStep {
	return func(sc *pointerScene) { sc.elems[name].entity.Activate() }
}

// hide deactivates the element called name.
func hide(name string) pointerStep {
	return func(sc *pointerScene) { sc.elems[name].entity.Deactivate() }
}

// selectText selects all the text of the label called name.
func selectText(name string) pointerStep {
	return func(sc *pointerScene) { sc.elems[name].ToLabel().SelectAll() }
}

// setSelectable makes the text of the label called name selectable or not.
func setSelectable(name string, selectable bool) pointerStep {
	return func(sc *pointerScene) { sc.elems[name].ToLabel().SetSelectable(selectable) }
}

// setDisabled disables or enables the element called name.
func setDisabled(name string, disabled bool) pointerStep {
	return func(sc *pointerScene) { sc.elems[name].SetDisabled(disabled) }
}

// addLate adds a clickable element called late in front of the root,
// overlapping button at the same depth.
func addLate(sc *pointerScene) {
	sc.panel(sc.root, "late", 110, 22, 60, 30)
	sc.watch("late", append(pointerClickEvents, EventTypeMiss)...)
}

func TestTextCursorFollowsHover(t *testing.T) {
	sc := newPointerScene(t, false)
	check := func(step pointerStep, want int) {
		t.Helper()
		sc.step(step)
		if got := sc.host.Window.CursorChanges(); got != want {
			t.Errorf("frame %d: got %d cursor changes, want %d", sc.frame, got, want)
		}
	}
	check(over("inputA", 0, 0), 1)
	check(leftDown, 1)
	check(leftUp, 1)
	check(over("inputB", 0, 0), 1)
	check(leftDown, 1)
	check(leftUp, 1)
	check(hide("inputB"), 0)
	check(show("inputB"), 1)
	check(setDisabled("inputB", true), 0)
	// The label stretches beyond the root. Hover its visible left edge.
	check(overWindow(720, 535), 1)
	check(setSelectable("text", false), 0)
	check(over("inputA", 0, 0), 1)
	check(destroy("inputA"), 0)
	sc.host.Window.CursorHand()
	check(both(outside, leftDown), 1)
	sc.host.Window.CursorStandard()
}

func TestShowingFormKeepsUnfocusedCaretsHidden(t *testing.T) {
	sc := newPointerScene(t, false)
	form := sc.elems["card"]
	input := sc.elems["inputC"].ToInput()
	area := sc.man.Add().ToTextArea()
	area.Init("")
	sc.place(form.ToPanel(), area.Base(), 20, 55, 200, 40)
	sc.step(nil)

	input.SetText("name")
	input.Focus()
	input.SelectAll()
	highlight := input.InputData().highlight.Base()
	if !input.Cursor().Base().IsActive() || !highlight.IsActive() {
		t.Fatal("focused input did not show its caret and selection")
	}
	form.SetCSSDisplayVisible(false)
	form.SetCSSDisplayVisible(true)
	if input.IsFocused() || input.Cursor().Base().IsActive() || highlight.IsActive() {
		t.Error("showing the form restored input focus, caret or selection")
	}
	if area.Data().cursor.Base().IsActive() {
		t.Error("showing the form exposed an unfocused text area's caret")
	}
	area.Focus()
	if !area.Data().cursor.Base().IsActive() {
		t.Fatal("focused text area did not show its caret")
	}
	form.Hide()
	form.Show()
	if area.IsFocused() || area.Data().cursor.Base().IsActive() {
		t.Error("showing the form restored text area focus or caret")
	}
}

func TestInputClipsToContentBox(t *testing.T) {
	sc := newPointerScene(t, false)
	field := sc.elems["inputA"]
	input := field.ToInput()
	field.layout.SetPadding(7, 2, 11, 4)
	field.layout.SetBorder(1, 2, 3, 1)
	sc.step(nil)

	pos, size := field.entity.Transform.WorldPosition(), field.layout.PixelSize()
	left, top := pos.X()-size.X()/2, pos.Y()+size.Y()/2
	want := matrix.Vec4{left + 8, top - size.Y() + 5, left + size.X() - 14, top - 4}
	for name, child := range map[string]*UI{
		"text":        input.Label().Base(),
		"placeholder": input.Placeholder().Base(),
		"selection":   input.InputData().highlight.Base(),
		"caret":       input.Cursor().Base(),
	} {
		if got := sc.man.paintSpace(child).clip; !matrix.Vec4Approx(got, want) {
			t.Errorf("%s clip = %v, want %v", name, got, want)
		}
	}
	// The label moves when scrolling, but the text viewport stays put.
	input.SetText("a long value")
	input.InputData().labelShift = -30
	field.SetDirty(DirtyTypeLayout)
	sc.step(nil)
	if got := input.Label().Base().selfScissor(); !matrix.Vec4Approx(got, want) {
		t.Errorf("scrolled label scissor = %v, want %v", got, want)
	}
	field.ToPanel().EnableCSSPaint()
	padding := matrix.Vec2{left + 3, pos.Y()}
	if !field.PaintContainsPoint(padding) || input.Label().Base().PaintContainsPoint(padding) {
		t.Error("input lost its clickable padding")
	}
	field.ToPanel().SetOverflow(OverflowVisible)
	if !input.Label().Base().PaintContainsPoint(padding) {
		t.Error("explicit visible overflow still clips the shifted label")
	}
}

func TestCaretPlacedOnPressFrame(t *testing.T) {
	sc := newPointerScene(t, false)
	input := sc.elems["inputA"].ToInput()
	input.layout.SetPadding(7, 2, 7, 2)
	input.layout.SetBorder(2, 2, 2, 2)
	sc.step(over("inputA", 0, 0))
	checkCaretOnPress(t, sc, input.Base(), input.Cursor())
}

func TestTextAreaCaretPlacedOnPressFrame(t *testing.T) {
	sc := newPointerScene(t, false)
	area := sc.man.Add().ToTextArea()
	area.Init("")
	sc.place(sc.root, area.Base(), 470, 680, 240, 80)
	sc.name(area.Base(), "area")
	sc.step(nil)
	sc.step(over("area", 0, 0))
	checkCaretOnPress(t, sc, area.Base(), area.Data().cursor)
}

func checkCaretOnPress(t *testing.T, sc *pointerScene, control *UI, cursor *Panel) {
	t.Helper()
	sc.step(leftDown)
	if !cursor.entity.IsActive() || sc.man.Group.Focused() != control {
		t.Fatal("press did not show the caret")
	}
	if sc.host.Window.CursorChanges() != 1 {
		t.Error("press lost the text cursor")
	}
	first := cursor.entity.Transform.WorldPosition()
	clip := cursor.Base().selfScissor()
	sc.step(leftUp)
	if settled := cursor.entity.Transform.WorldPosition(); first != settled {
		t.Errorf("caret moved from %v to %v after press", first, settled)
	}
	if settled := cursor.Base().selfScissor(); clip != settled {
		t.Errorf("caret clip changed from %v to %v after press", clip, settled)
	}
}

// A layout can run between pointer updates, for example after a resize.
func TestLayoutDoesNotRevealScrollBars(t *testing.T) {
	s := newUIPerfScene(t, 12, false)
	list := s.content
	list.DontFitContent()
	list.layout.Scale(600, 170)
	list.SetScrollDirection(PanelScrollDirectionBoth)
	x, y := list.PanelData().scrollBarX.Base(), list.PanelData().scrollBarY.Base()
	s.root().Base().Clean()
	if extent := list.MaxScroll(); extent.X() <= 0 || extent.Y() <= 0 {
		t.Fatal("list must scroll on both axes", extent)
	}
	if x.IsActive() || y.IsActive() {
		t.Error("layout showed a new scroll bar before its first update", x.Layout().PixelSize(), y.Layout().PixelSize())
	}

	s.pointAt(list.Base(), 0, 0)
	s.frame()
	if !x.IsActive() || !y.IsActive() || x.Layout().PixelSize().X() <= scrollBarWidth || y.Layout().PixelSize().Y() <= scrollBarWidth {
		t.Fatal("hovering did not size and show both bars")
	}
	checkEdges := func() {
		t.Helper()
		firstX, firstY := x.entity.Transform.WorldPosition(), y.entity.Transform.WorldPosition()
		clipX, clipY := x.selfScissor(), y.selfScissor()
		s.settleCursor()
		s.frame()
		if x.entity.Transform.WorldPosition() != firstX || x.selfScissor() != clipX {
			t.Error("horizontal bar moved or changed its clip a frame late")
		}
		if y.entity.Transform.WorldPosition() != firstY || y.selfScissor() != clipY {
			t.Error("vertical bar moved or changed its clip a frame late")
		}
	}
	checkEdges()
	list.SetScrollY(50)
	list.SetScrollX(28)
	s.frame()
	checkEdges()
	list.layout.Scale(580, 140)
	s.frame()
	checkEdges()
	list.layout.Scale(540, 100)
	s.root().Base().Clean()
	checkEdges()
	list.SetScrollX(32)
	list.SetScrollY(73)
	s.root().Base().Clean()
	checkEdges()
	list.layout.Scale(1920, 840)
	s.root().Base().Clean()
	if x.IsActive() || y.IsActive() {
		t.Error("scroll bars remained after the list fit")
	}
	list.layout.Scale(540, 100)
	s.root().Base().Clean()
	if !x.IsActive() || !y.IsActive() {
		t.Error("list started to overflow under the pointer without handles")
	}
	checkEdges()
	s.root().Base().Hide()
	s.root().Base().Show()
	s.root().Base().Clean()
	if !x.IsActive() || !y.IsActive() {
		t.Error("showing the list under the cursor lost its handles")
	}
	checkEdges()
	s.root().Base().Hide()
	s.pointAt(s.root().Base(), 920, 0)
	s.root().Base().Show()
	s.root().Base().Clean()
	if x.IsActive() || y.IsActive() {
		t.Error("showing a list away from the cursor restored a stale hover")
	}
	s.frame()
	if x.IsActive() || y.IsActive() {
		t.Fatal("leaving the list did not hide both bars")
	}
	list.layout.Scale(500, 140)
	s.root().Base().Clean()
	if x.IsActive() || y.IsActive() {
		t.Error("layout revealed a bar after the pointer left")
	}
}

func TestScrollBarPaintKeepsListLayout(t *testing.T) {
	s := newScrollScene(t, 32)
	bar := s.list.PanelData().scrollBarY
	s.giveBackground(bar)
	renders := 0
	s.rows[0].Base().AddEvent(EventTypeRender, func() { renders++ })
	check := func(name string) {
		t.Helper()
		size := bar.layout.PixelSize()
		if !bar.Base().IsActive() || bar.shaderData.Size2D[0] != size.X() || bar.shaderData.Size2D[1] != size.Y() {
			t.Errorf("%s: expected a visible %v handle, got shader size %v", name, size, bar.shaderData.Size2D)
		}
		s.requirePaintMatchesFullWalk(name)
		before := renders
		s.settleCursor()
		s.frame()
		if renders != before {
			t.Errorf("%s: the handle re-rendered a settled row %d times", name, renders-before)
		}
	}
	s.pointAt(s.list.Base(), 0, 0)
	s.frame()
	check("enter")
	s.list.layout.Scale(400, 240)
	s.frame()
	check("resize")
	s.list.layout.Scale(400, 256)
	s.root().Base().Clean()
	s.man.paintFrame()
	check("direct clean")
}

func TestScrollBarDragTracksContent(t *testing.T) {
	for axis, name := range []string{"horizontal", "vertical"} {
		t.Run(name, func(t *testing.T) {
			sc := newPointerScene(t, false)
			list := sc.elems["list"].ToPanel()
			list.EnableCSSPaint() // Keep the list hovered when entering the thumb.
			list.SetScrollDirection(PanelScrollDirectionBoth)
			row := sc.elems["row0"]
			row.Layout().ScaleWidth(400)
			pd := list.PanelData()
			bar, drag := pd.scrollBarX, matrix.Vec2{20, 0}
			if axis == matrix.Vy {
				bar, drag = pd.scrollBarY, matrix.Vec2{0, -20}
			}
			sc.name(bar.Base(), "thumb")
			sc.step(over("list", 0, 0))
			sc.step(over("thumb", 0, 0))
			sc.step(leftDown)

			start := bar.entity.Transform.WorldPosition()[axis]
			rowStart := row.entity.Transform.WorldPosition()[axis]
			sc.step(over("thumb", float32(drag.X()), float32(drag.Y())))
			// Check both the input frame and the frame that applies the scroll.
			check := func() {
				t.Helper()
				moved := bar.entity.Transform.WorldPosition()[axis] - start
				content := row.entity.Transform.WorldPosition()[axis] - rowStart
				want := -content * bar.layout.PixelSize()[axis] / list.layout.PixelSize()[axis]
				if !bar.Base().IsActive() || !matrix.ApproxTo(moved, want, fractionOfPixel) {
					t.Errorf("thumb moved %v pixels, want %v for content movement %v", moved, want, content)
				}
			}
			check()
			sc.step(idle)
			check()
			if moved := bar.entity.Transform.WorldPosition()[axis] - start; !matrix.ApproxTo(moved, drag[axis], fractionOfPixel) {
				t.Errorf("thumb moved %v pixels after a %v pixel drag", moved, drag[axis])
			}
			sc.step(leftUp)
		})
	}
}

func TestDragStartsFromPressedElement(t *testing.T) {
	sc := newPointerScene(t, false)
	sc.step(over("source", 0, 0))
	sc.step(leftDown)
	// A single pointer sample can cross the threshold and land on a
	// different panel before the source receives its drag-start event.
	sc.step(over("target", 0, 0))
	if !windowing.HasDragData() {
		t.Fatal("the drop target blocked the pressed source's drag")
	}
	sc.step(leftUp)

	// Moving away must not start a drag on a panel behind the press.
	started := false
	sc.elems["overA"].AddEvent(EventTypeDragStart, func() { started = true })
	sc.step(over("overTop", 0, 0))
	sc.step(leftDown)
	sc.step(outside)
	if started {
		t.Fatal("a covered panel started a drag")
	}
	sc.step(leftUp)
}

func TestParentTakesDropHoverBack(t *testing.T) {
	t.Run("native", func(t *testing.T) { checkParentDropHover(t, false) })
	t.Run("CSS", func(t *testing.T) { checkParentDropHover(t, true) })
}

func checkParentDropHover(t *testing.T, css bool) {
	sc := newPointerScene(t, false)
	sc.man.Group.SetThreaded()
	parent, child := sc.elems["outer"], sc.elems["inner"]
	if css {
		parent.ToPanel().EnableCSSPaint()
		defer sc.man.paint.release(parent.ToPanel().PanelData().paint)
	}
	entered, exited, childEntered := 0, 0, 0
	parent.AddEvent(EventTypeDropEnter, func() { entered++ })
	parent.AddEvent(EventTypeDropExit, func() { exited++ })
	child.AddEvent(EventTypeDropEnter, func() { childEntered++ })

	sc.step(over("source", 0, 0))
	sc.step(leftDown)
	sc.step(over("source", 15, 0))
	sc.step(over("outer", 100, 0))
	sc.step(over("inner", 0, 0))
	if entered != 1 || exited != 1 || childEntered != 1 {
		t.Fatalf("parent entered %d times and exited %d times, child entered %d times", entered, exited, childEntered)
	}

	sc.step(over("outer", 100, 0))
	if entered != 2 {
		t.Fatalf("returning to the parent produced %d total drop enters, want 2", entered)
	}
	// Leaving both targets at once must not restore the parent's highlight.
	sc.step(over("inner", 0, 0))
	sc.step(outside)
	if entered != 2 {
		t.Fatalf("leaving both targets produced %d total drop enters, want 2", entered)
	}
	sc.step(leftUp)
}

// The list and its scroll bar update in separate chunks. Leaving the list
// before release hides the bar, which must still take the next press.
func TestParallelListScrollBarDrag(t *testing.T) {
	s := newUIPerfScene(t, 50, false)
	s.man.Group.SetThreaded()
	s.man.fullUpdates = true
	list := s.content
	list.EnableCSSPaint()
	defer s.man.paint.release(list.PanelData().paint)
	list.DontFitContent()
	list.layout.Scale(1800, 500)
	list.SetScrollDirection(PanelScrollDirectionVertical)
	bar := list.PanelData().scrollBarY.Base()
	s.frame()
	w := s.host.Window

	for range 2 {
		s.pointAt(list.Base(), 0, 0)
		s.frame()
		s.settleCursor()
		s.frame()
		if !bar.IsActive() {
			t.Fatal("hovering the list did not show the scroll bar")
		}

		s.pointAt(bar, 0, 0)
		w.Mouse.SetDown(hid.MouseButtonLeft)
		w.Cursor.Poll()
		s.frame()
		s.man.Group.lateUpdate()
		before := list.ScrollY()
		s.pointAt(bar, 0, -20)
		s.frame()
		s.man.Group.lateUpdate()
		if list.ScrollY() <= before {
			t.Fatal("dragging the scroll bar did not scroll the list")
		}

		s.pointAt(s.root().Base(), 920, 0)
		s.frame()
		s.man.Group.lateUpdate()
		s.settleCursor()
		w.Mouse.SetUp(hid.MouseButtonLeft)
		w.Cursor.Poll()
		s.frame()
		s.man.Group.lateUpdate()
		if bar.IsActive() || bar.IsDown() || len(s.man.holders) != 0 {
			t.Fatalf("after release, bar active %v, pressed %v, holders %d", bar.IsActive(), bar.IsDown(), len(s.man.holders))
		}
	}
}

func TestPointerFramesMatchFullUpdates(t *testing.T) {
	scripts := []struct {
		name  string
		steps []pointerStep
	}{
		{"click, double click and right click", []pointerStep{
			over("button", 0, 0), leftDown, idle, leftUp,
			both(recentClick("button"), leftDown), leftUp,
			rightDown, idle, rightUp,
			// The right click spares button the miss of the next press.
			both(outside, leftDown), leftUp, leftDown, leftUp,
		}},
		{"nested elements", []pointerStep{
			over("outer", -100, 0), over("inner", 0, 0), leftDown, leftUp,
			over("outer", -100, 0), leftDown, leftUp,
			both(over("inner", 10, 0), leftDown), leftUp,
			both(over("outer", 100, 50), rightDown), rightUp, outside,
		}},
		{"overlapping elements", []pointerStep{
			over("overA", 10, -30), leftDown, leftUp,
			over("overTop", 0, 0), leftDown, leftUp,
			both(over("overB", 40, 0), leftDown), leftUp,
			// overA has no miss handler, so only its right click makes the
			// next press reach it.
			over("overA", 30, 0), rightDown, rightUp, outside, leftDown, leftUp,
		}},
		{"wheel over a scroll container", []pointerStep{
			over("row0", 0, 0), wheel(-1), wheel(-1), idle,
			both(over("row0", 5, 0), wheel(-1)), wheel(1), idle,
			both(outside, wheel(-1)), over("list", 0, 0), wheel(-3), idle,
		}},
		{"scroll bar drag released outside its panel", []pointerStep{
			over("list", 0, 0), idle, overScrollBar(0), leftDown, overScrollBar(20),
			overScrollBar(40), over("target", 0, 0), idle, leftUp,
			over("list", 0, 0), over("list", 0, -30), idle,
		}},
		{"scroll bar drag on a disabled panel", []pointerStep{
			// A disabled panel is never held down, so once the cursor leaves
			// it, only its hold on the pointer gets it the release.
			both(setDisabled("list", true), over("list", 0, 0)), idle,
			overScrollBar(0), leftDown, overScrollBar(20), over("target", 0, 0),
			idle, leftUp, over("list", 0, 0), over("list", 0, -30), idle,
		}},
		{"focus changes", []pointerStep{
			over("fieldA", 0, 0), leftDown, leftUp,
			over("fieldB", 0, 0), leftDown, leftUp,
			outside, leftDown, leftUp,
			both(over("fieldA", 0, 0), leftDown), leftUp,
		}},
		{"drag onto a drop target", []pointerStep{
			over("source", 0, 0), leftDown, over("source", 10, 0), over("source", 30, 0),
			overWindow(-50, 300), over("target", 0, 0), over("target", 10, 10), idle,
			leftUp, over("target", -100, 0),
		}},
		{"presses outside every element", []pointerStep{
			outside, leftDown, leftUp, rightDown, rightUp, wheel(-1),
			over("disabled", 0, 0), leftDown, leftUp, outside, leftDown, idle, leftUp,
		}},
		{"elements added and removed between press and release", []pointerStep{
			over("doomed", 0, 0), leftDown,
			both(destroy("doomed"), addLate), leftUp,
			leftDown, leftUp,
			both(destroy("late"), over("button", 0, 0)), leftDown, leftUp,
			outside, leftDown, leftUp,
		}},
		{"element shown under a still cursor", []pointerStep{
			over("hidden", 0, 0), outside, leftDown, leftUp,
			over("hidden", 0, 0), show("hidden"), idle, leftDown, leftUp,
			rightDown, rightUp,
		}},
		{"element enabled under a still cursor", []pointerStep{
			// Disabling drops the hover, and enabling needs no layout, so
			// the press is the first frame to check the hover again.
			over("overA", -30, 0), setDisabled("overA", true), idle,
			setDisabled("overA", false), idle, leftDown, leftUp,
		}},
		{"button held without moving", []pointerStep{
			over("button", 0, 0), leftDown, idle, idle, idle, over("button", 5, 0),
			idle, leftUp, idle,
		}},
		{"focus in an input, then a press elsewhere", []pointerStep{
			over("inputA", 0, 0), leftDown, leftUp, outside, leftDown, leftUp,
			over("inputA", 0, 0), leftDown, leftUp, over("inputB", 0, 0), leftDown, leftUp,
			over("button", 0, 0), leftDown, leftUp,
			over("inputB", 0, 0), leftDown, idle, leftUp,
			// Focus moves between inputs and elements that use Group.Focus.
			over("fieldA", 0, 0), leftDown, leftUp, over("inputA", 0, 0), leftDown, leftUp,
			over("owner", 0, 0), leftDown, leftUp, over("inputB", 0, 0), leftDown, leftUp,
			// A right press is no miss.
			outside, rightDown, rightUp, leftDown, leftUp,
		}},
		{"an open select, then a press outside it", []pointerStep{
			over("select", 0, 0), leftDown, leftUp, outside, leftDown, leftUp,
			over("select", 0, 0), leftDown, leftUp, over("option1", 0, 0), leftDown, leftUp,
			// A press on the select's own control is a miss to its list.
			over("select", 0, 0), leftDown, leftUp, leftDown, idle, leftUp,
			over("inputA", 0, 0), leftDown, leftUp, over("select", 0, 0), leftDown, leftUp,
			setDisabled("select", true), outside, leftDown, leftUp,
			both(setDisabled("select", false), over("select", 0, 0)), leftDown, leftUp,
			hide("select"), idle, outside, leftDown, leftUp,
		}},
		{"a text selection, then a press elsewhere", []pointerStep{
			selectText("text"), outside, leftDown, leftUp,
			selectText("text"), over("button", 0, 0), leftDown, leftUp,
			// A press on the label itself is no miss to it.
			over("text", 0, 0), leftDown, leftUp, selectText("text"), leftDown, leftUp,
			both(selectText("text"), over("inputA", 0, 0)), leftDown, leftUp,
			setSelectable("text", false), selectText("text"), outside, leftDown, leftUp,
			setSelectable("text", true), leftDown, leftUp,
			both(selectText("text"), setDisabled("text", true)), leftDown, leftUp,
			setDisabled("text", false), leftDown, leftUp,
		}},
		{"a :focus styled element", []pointerStep{
			over("styled", 0, 0), leftDown, leftUp, outside, leftDown, leftUp,
			over("styled", 0, 0), leftDown, leftUp, over("card", 150, 0), leftDown, leftUp,
			over("styled", 0, 0), leftDown, leftUp, leftDown, leftUp,
			hide("styled"), outside, leftDown, leftUp,
			show("styled"), over("styled", 0, 0), leftDown, leftUp,
			both(destroy("styled"), outside), leftDown, leftUp, leftDown, leftUp,
		}},
		{"nested controls", []pointerStep{
			over("inputC", 0, 0), leftDown, leftUp, over("card", 150, 30), leftDown, leftUp,
			over("inputC", 0, 0), leftDown, leftUp, outside, leftDown, leftUp,
			over("card", 150, 30), leftDown, leftUp,
			both(selectText("text"), over("inputC", 0, 0)), leftDown, leftUp,
			over("select", 0, 0), leftDown, leftUp, over("card", 150, 30), leftDown, leftUp,
			hide("card"), outside, leftDown, leftUp,
		}},
		{"a control destroyed while focused", []pointerStep{
			over("inputA", 0, 0), leftDown, leftUp, destroy("inputA"), outside, leftDown, leftUp,
			over("owner", 0, 0), leftDown, leftUp, destroy("owner"),
			over("inputB", 0, 0), leftDown, leftUp, outside, leftDown, leftUp,
			// The select's list is detached from it, so markup destroys both.
			over("select", 0, 0), leftDown, leftUp, both(destroy("select"), destroy("selectList")),
			outside, leftDown, leftUp,
		}},
		{"text cursor after removing or disabling controls", []pointerStep{
			over("inputA", 0, 0), over("inputB", 0, 0), overWindow(720, 535),
			over("inputA", 0, 0), destroy("inputA"), idle,
			outside, leftDown, leftUp,
			both(hide("inputB"), setDisabled("inputC", true)), leftDown, leftUp,
			both(show("inputB"), setDisabled("inputC", false)), leftDown, leftUp,
			setSelectable("text", false), leftDown, leftUp,
			over("inputB", 0, 0), leftDown, leftUp,
		}},
	}
	for _, script := range scripts {
		t.Run(script.name, func(t *testing.T) {
			// One after the other: drag data is shared by every window.
			full := runPointerScript(t, true, script.steps)
			targeted := runPointerScript(t, false, script.steps)
			requireSameLog(t, full.log, targeted.log)
			if targeted.targetedButtonFrames == 0 {
				t.Error("no frame with button or wheel input updated only some elements")
			}
		})
	}
}

// runPointerScript runs steps, one frame each, on a new scene.
func runPointerScript(t *testing.T, fullUpdates bool, steps []pointerStep) *pointerScene {
	sc := newPointerScene(t, fullUpdates)
	for _, step := range steps {
		sc.step(step)
	}
	windowing.SetDragData(nil)
	return sc
}

// requireSameLog fails at the first line where the targeted log differs from
// the full one.
func requireSameLog(t *testing.T, full, targeted []string) {
	t.Helper()
	for i := range max(len(full), len(targeted)) {
		var f, g string
		if i < len(full) {
			f = full[i]
		}
		if i < len(targeted) {
			g = targeted[i]
		}
		if f != g {
			from := max(0, i-4)
			t.Fatalf("the logs differ at line %d:\nfull:     %q\ntargeted: %q\nfull log before it:\n%s",
				i, f, g, strings.Join(full[from:i], "\n"))
		}
	}
}

// TestPointerFramesUpdateOnlyElementsTheyReach checks, on a list of cells,
// that button and wheel frames update the cell under the cursor but not a
// cell far from it, and that only presses update a far cell with a miss
// handler.
func TestPointerFramesUpdateOnlyElementsTheyReach(t *testing.T) {
	s := newUIPerfScene(t, 100, false)
	under, far := s.leaf.Base(), s.cell(90, 2).Base()
	missed := s.cell(80, 1).Base()
	misses := 0
	missed.AddEvent(EventTypeMiss, func() { misses++ })
	press := func(s *uiPerfScene, _ int) { s.setLeftButton(true) }
	release := func(s *uiPerfScene, _ int) { s.setLeftButton(false) }
	frames := []struct {
		name    string
		input   func(s *uiPerfScene, frame int)
		pressed bool // the left button goes down, a miss to missed
	}{
		{"press", press, true},
		{"release", release, false},
		{"second press", press, true},
		{"held button", (*uiPerfScene).holdButton, false},
		{"held button drag", (*uiPerfScene).dragCursor, false},
		{"release after the drag", release, false},
		{"wheel", (*uiPerfScene).turnWheel, false},
	}
	for i, f := range frames {
		f.input(s, i+1)
		s.resetUpdated()
		s.frame()
		s.man.Group.lateUpdate()
		if !s.man.updatingTargets {
			t.Errorf("the %s frame updated every element", f.name)
		}
		if !wasUpdated(under) {
			t.Errorf("the %s frame did not update the cell under the cursor", f.name)
		}
		if wasUpdated(far) {
			t.Errorf("the %s frame updated a cell it cannot reach", f.name)
		}
		if wasUpdated(missed) != f.pressed {
			t.Errorf("the %s frame updated the cell with a miss handler: %v, want %v",
				f.name, wasUpdated(missed), f.pressed)
		}
	}
	if misses != 2 {
		t.Errorf("the cell with a miss handler got %d miss events, want 2", misses)
	}
}

// TestPressesReachStateMissHandlersOnlyWhileWatched gives one cell a state miss
// handler that ends its watch, the way a control leaves the state its handler
// undoes, and another cell one that never watches. Presses update the first
// only while it watches, and the second only while it has the focus.
func TestPressesReachStateMissHandlersOnlyWhileWatched(t *testing.T) {
	s := newUIPerfScene(t, 100, false)
	armed, focused := s.cell(80, 1).Base(), s.cell(70, 1).Base()
	var armedMisses, focusedMisses int
	armed.AddStateMissEvent(func() {
		armedMisses++
		armed.WatchMisses(false)
	})
	focused.AddStateMissEvent(func() { focusedMisses++ })
	press := func(name string, wantArmed, wantFocused bool) {
		t.Helper()
		s.setLeftButton(false)
		s.frame()
		s.man.Group.lateUpdate()
		s.setLeftButton(true)
		s.resetUpdated()
		s.frame()
		s.man.Group.lateUpdate()
		if !s.man.updatingTargets {
			t.Errorf("the %s updated every element", name)
		}
		if wasUpdated(armed) != wantArmed || wasUpdated(focused) != wantFocused {
			t.Errorf("the %s updated the watching cell: %v, want %v; the focused cell: %v, want %v",
				name, wasUpdated(armed), wantArmed, wasUpdated(focused), wantFocused)
		}
	}
	press("press before any watch", false, false)
	armed.WatchMisses(true)
	s.man.Group.Focus(focused)
	press("press while watching and focused", true, true)
	press("press after the handler ended the watch", false, true)
	s.man.Group.Focus(nil)
	press("press after the focus moved away", false, false)
	if armedMisses != 1 || focusedMisses != 2 {
		t.Errorf("the cells got %d and %d miss events, want 1 and 2", armedMisses, focusedMisses)
	}
}

func TestClickBetweenUpdates(t *testing.T) {
	s := newUIPerfScene(t, 5, false)
	setTestBackground(s.leaf)
	var downs, ups, clicks int
	s.leaf.Base().AddEvent(EventTypeDown, func() { downs++ })
	s.leaf.Base().AddEvent(EventTypeUp, func() { ups++ })
	s.leaf.Base().AddEvent(EventTypeClick, func() { clicks++ })
	s.pointerInput(func(m *hid.Mouse) {
		m.SetDown(hid.MouseButtonLeft)
		m.SetUp(hid.MouseButtonLeft)
	})
	s.frame()
	s.man.Group.lateUpdate()
	s.host.Window.EndUpdate()
	s.frame()
	s.man.Group.lateUpdate()
	if downs != 1 || ups != 1 || clicks != 1 {
		t.Fatalf("got %d down, %d up, %d click events, want one of each", downs, ups, clicks)
	}
}

// TestClickEventFramesAllocationFree clicks the first cell every other frame.
// The press is a miss to another cell, and the group dispatches the down, up,
// click and miss events in its late update, which reuses its buffers, so warm
// frames allocate nothing.
func TestClickEventFramesAllocationFree(t *testing.T) {
	s := newUIPerfScene(t, 50, false)
	setTestBackground(s.leaf)
	var downs, ups, clicks, misses int
	s.leaf.Base().AddEvent(EventTypeDown, func() { downs++ })
	s.leaf.Base().AddEvent(EventTypeUp, func() { ups++ })
	s.leaf.Base().AddEvent(EventTypeClick, func() { clicks++ })
	s.cell(40, 1).Base().AddEvent(EventTypeMiss, func() { misses++ })
	frame := 0
	step := func() {
		frame++
		s.click(frame)
		s.frame()
		s.man.Group.lateUpdate()
	}
	for range uiPerfWarmupFrames {
		step()
	}
	if downs == 0 || ups == 0 || clicks == 0 || misses == 0 {
		t.Fatalf("got %d down, %d up, %d click and %d miss events, want each", downs, ups, clicks, misses)
	}
	allocs := testing.AllocsPerRun(20, func() {
		runtime.GC()
		step()
	})
	if allocs != 0 {
		t.Errorf("%v allocations per frame after a GC, want 0", allocs)
	}
}

// Native parents yield hover to interactive children, then receive it back
// even if the cursor stops as soon as it leaves the child.
func TestNativeParentTakesHoverBack(t *testing.T) {
	s := newUIPerfScene(t, 100, false)
	s.man.Group.SetThreaded()
	parent, child := s.root().Base(), s.content.Base()
	setTestBackground(parent.ToPanel())
	setTestBackground(child.ToPanel())
	// Start over the right margin of the root, outside its content.
	s.pointAt(parent, 920, 0)
	s.frame()
	entered, exited, returned := 0, 0, 0
	child.AddEvent(EventTypeEnter, func() { entered++ })
	parent.AddEvent(EventTypeExit, func() { exited++ })
	parent.AddEvent(EventTypeEnter, func() { returned++ })

	// Laying out the whole list puts its content and the root in
	// different update chunks.
	s.pointAt(s.leaf.Base(), 0, 0)
	parent.SetDirty(DirtyTypeLayout)
	s.frame()
	s.man.Group.lateUpdate()
	if entered != 1 || exited != 1 || returned != 0 {
		t.Fatalf("child entered %d times, parent exited %d times and reentered %d times", entered, exited, returned)
	}

	s.pointAt(parent, 920, 0)
	parent.SetDirty(DirtyTypeLayout)
	s.frame()
	s.man.Group.lateUpdate()
	s.settleCursor()
	s.frame()
	s.man.Group.lateUpdate()
	if !parent.flags.hovering() || child.flags.hovering() || returned != 1 {
		t.Fatalf("parent hovered %v, child hovered %v, parent reentered %d times", parent.flags.hovering(), child.flags.hovering(), returned)
	}
}
