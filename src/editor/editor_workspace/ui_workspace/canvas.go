package ui_workspace

import (
	"fmt"
	"slices"
	"strconv"

	"kaijuengine.com/engine/ui"
	"kaijuengine.com/matrix"
	"kaijuengine.com/platform/hid"
)

var canvasTools = []string{"drawPanel", "drawGradient", "drawRadius", "drawBorder", "drawShadow", "drawGap", "drawSample", "drawSlices"}

type canvasState struct {
	canvasView
	slices                  canvasSlices
	png                     []byte
	boxes                   []canvasBox
	occurrence, hover, tool string
	drag                    canvasDrag
	snap                    bool
	compact                 bool
	lastPath                string
	lastPoint               matrix.Vec2
	lastTime                float64
}

type canvasDrag struct {
	mode         string
	start, point matrix.Vec2 // host pixels relative to the canvas
	box          canvasBox
	handle       int
	alt          bool
}

func (c *canvasState) box(path string) canvasBox {
	for _, b := range c.boxes {
		if b.path == path {
			return b
		}
	}
	return canvasBox{}
}

func (w *UIWorkspace) initCanvas() {
	c := &w.canvas
	c.snap = true
	click := func(id string, apply func()) {
		w.element(id).UI.AddEvent(ui.EventTypeClick, apply)
	}
	for _, id := range canvasTools {
		click(id, func() {
			if !w.playing {
				w.setCanvasTool(id)
			}
		})
	}
	click("canvasSnap", func() {
		c.snap = !c.snap
		w.activeTab("canvasSnap", c.snap)
	})
	w.activeTab("canvasSnap", true)
	click("canvasFit", w.fitCanvas)
	click("zoomIn", func() { c.zoomAt(c.area.Scale(.5), c.scale*1.25) })
	click("zoomOut", func() { c.zoomAt(c.area.Scale(.5), c.scale*.8) })
	click("canvasZoom", func() { c.zoomAt(c.area.Scale(.5), c.dpi) })
	for _, e := range w.element("canvas").Children {
		if e.HasClass("cvBox") || e.Attribute("id") == "frame" {
			e.UIPanel.DontFitContent()
		}
		e.UI.Hide()
	}
}

func (w *UIWorkspace) setCanvasTool(id string) {
	c := &w.canvas
	if c.tool != "" {
		w.activeTab(c.tool, false)
		if c.tool == id {
			id = ""
		}
	}
	if id != "" && w.brushing() {
		w.clearBrush()
	}
	if id == "drawSlices" && !w.startSlices() {
		id = ""
	}
	c.tool = id
	if id != "" {
		w.activeTab(id, true)
	}
}

func (w *UIWorkspace) fitCanvas() { w.canvas.fit() }

func (w *UIWorkspace) refreshCanvas() {
	w.canvas.drag = canvasDrag{}
	if w.playing && w.canvas.tool != "" || w.canvas.tool == "drawSlices" && w.primary() != w.canvas.slices.key {
		w.setCanvasTool("")
	}
}

func (w *UIWorkspace) frameCanvas() {
	c := &w.canvas
	// A panel starts with a default nine-slice remap. A captured viewport
	// must instead sample the entire texture linearly, including its edges.
	w.element("frame").UI.ShaderData().BorderLen = matrix.Vec2Zero()
	c.viewport = matrix.Vec2{matrix.Float(w.viewport[0]), matrix.Float(w.viewport[1])}
	c.boxes = canvasBoxes(w.nodes, w.metrics, c.viewport)
	c.drag = canvasDrag{}
	if c.tool == "drawSlices" && !w.startSlices() {
		w.setCanvasTool("")
	}
	if !c.manual {
		c.fit()
	}
}

// The active occurrence remains stable if list items change their order.
func (w *UIWorkspace) canvasPath() string {
	key := w.primary()
	c := &w.canvas
	if b := c.box(c.occurrence); b.key == key && b.path != "" {
		return b.path
	}
	for _, b := range c.boxes {
		if b.key == key {
			return b.path
		}
	}
	return ""
}

func (w *UIWorkspace) canvasPointer() (matrix.Vec2, bool) {
	e := w.element("canvas").UI
	p, ok := e.CursorPositionInBox()
	inside := ok && !w.IsBlurred && e.IsActive() && e.PaintContainsPoint(w.Host.Window.NavigationCenteredPosition())
	return p.Multiply(e.Layout().PixelSize()), inside
}

func (w *UIWorkspace) canvasPoint() (x, y float32, inside bool) {
	c := &w.canvas
	if c.scale <= 0 {
		return
	}
	p, inside := w.canvasPointer()
	pt := c.point(p)
	return float32(pt[0]), float32(pt[1]), inside && (canvasRect{size: c.viewport}).contains(pt)
}

func (w *UIWorkspace) canvasKeyAtPointer() string {
	x, y, inside := w.canvasPoint()
	if !inside || w.busy() {
		return ""
	}
	c := &w.canvas
	return c.box(canvasHit(c.boxes, matrix.Vec2{matrix.Float(x), matrix.Float(y)})).key
}

func (w *UIWorkspace) canvasHoverKey() string { return w.canvas.box(w.canvas.hover).key }

func (w *UIWorkspace) updateCanvas(dt float64) {
	c := &w.canvas
	c.lastTime += dt
	area := w.element("canvas").UI
	if !area.IsActive() {
		c.drag = canvasDrag{}
		c.hover = ""
		return
	}
	size, dpi := area.Layout().PixelSize(), w.Host.Window.UIScale()
	if size[0] <= 0 || size[1] <= 0 {
		return
	}
	// Reserve both rows before a preview arrives. At narrower dock widths,
	// the translated tool groups need a row each to keep numeric inputs readable.
	if compact := size[0] < 740*matrix.Float(dpi); compact != c.compact {
		c.compact = compact
		if compact {
			w.Doc.SetElementClasses(w.element("centerDock"), "compact")
		} else {
			w.Doc.SetElementClasses(w.element("centerDock"))
		}
	}
	if c.viewport[0] <= 0 {
		return
	}
	if c.area != size || c.dpi != matrix.Float(dpi) {
		c.area, c.dpi = size, matrix.Float(dpi)
		if !c.manual {
			c.fit()
		}
	}
	p, inside := w.canvasPointer()
	m, k := &w.Host.Window.Mouse, &w.Host.Window.Keyboard
	if w.IsBlurred || (w.busy() || w.playing) && c.drag.mode != "pan" {
		c.drag = canvasDrag{}
	}
	c.hover = ""
	if c.tool != "" && (w.playing || w.brushing() || k.KeyDown(hid.KeyboardKeyEscape)) {
		w.setCanvasTool("")
	}
	if !w.playing && c.drag.mode == "" {
		if g, ok := w.Host.Window.Navigation.Take(c, inside); ok {
			if g.Scale != 1 {
				c.zoomAt(g.BeforePan(p), c.scale*g.Scale)
			}
			c.pan.AddAssign(g.Pan)
			c.manual = true
		}
	}
	if inside && c.drag.mode == "" {
		if m.Scrolled() && !w.playing {
			c.zoomAt(p, c.scale*matrix.Pow(matrix.Float(1.15), matrix.Clamp(m.ScrollY, -4, 4)))
		}
		if m.Pressed(hid.MouseButtonMiddle) || !w.playing && k.KeyHeld(hid.KeyboardKeySpace) && m.Pressed(hid.MouseButtonLeft) {
			c.drag = canvasDrag{mode: "pan", start: p, point: p}
		} else if !w.playing && !w.busy() {
			c.hover = canvasHit(c.boxes, c.point(p))
			if m.Pressed(hid.MouseButtonLeft) {
				w.canvasDown(p, k)
			} else if !w.typing() {
				w.canvasKeys(k)
			}
		}
	}
	if c.drag.mode != "" {
		d := &c.drag
		if d.mode == "pan" {
			c.pan, c.manual = c.pan.Add(p.Subtract(d.point)), true
		}
		d.point, d.alt = p, k.HasAlt()
		if k.KeyDown(hid.KeyboardKeyEscape) {
			c.drag = canvasDrag{}
		} else if !m.Down(hid.MouseButtonLeft) && !m.Down(hid.MouseButtonMiddle) {
			gesture := *d
			c.drag = canvasDrag{}
			if gesture.mode != "pan" && gesture.start.Distance(p) >= 3*matrix.Float(dpi) {
				w.canvasCommit(gesture)
			}
		}
	}
	w.paintCanvas()
}

// A different occurrence of the same authored node can have different
// measurements and winning styles. Promote it without losing other layers.
func (w *UIWorkspace) repickCanvas(b canvasBox) bool {
	if w.canvasPath() == b.path {
		return false
	}
	i := slices.Index(w.selected, b.key)
	if i < 0 {
		return false
	}
	w.canvas.occurrence = b.path
	copy(w.selected[i:], w.selected[i+1:])
	w.selected[len(w.selected)-1] = b.key
	return true
}

func (w *UIWorkspace) canvasDown(p matrix.Vec2, k *hid.Keyboard) {
	c := &w.canvas
	primary := c.box(w.canvasPath())
	b := c.box(c.hover)
	start := func(mode string, box canvasBox, handle int) {
		c.drag = canvasDrag{mode: mode, box: box, start: p, point: p, handle: handle}
	}
	if w.brushing() {
		if b.key != "" {
			w.pick(b.key, false)
		}
		return
	}
	if c.tool == "drawSample" {
		value, err := canvasSample(c.png, c.point(p), c.viewport)
		if err != nil {
			w.status(studioDiagnostic(w.Host.Messages, err.Error()))
			return
		}
		name := "background-color"
		if k.HasShift() {
			name = "color"
		}
		if len(w.selected) == 0 {
			w.status(w.Host.Messages.Label("editor.studio.selectADestinationLayerFirst", "Select a destination layer first."))
			return
		}
		if w.edit(w.styleEdits(w.selected, name, value)) {
			w.setCanvasTool("")
		}
		return
	}
	if c.tool == "drawSlices" {
		for i := range 4 {
			r := c.slices.line(i, c.sliceArea(), c.dpi)
			r.at = r.at.Subtract(matrix.Vec2{6, 6}.Scale(c.dpi))
			r.size = r.size.Add(matrix.Vec2{12, 12}.Scale(c.dpi))
			if r.contains(p) {
				start("drawSlices", primary, i)
				break
			}
		}
		return
	}
	if c.grip().contains(p) {
		start("viewport", canvasBox{}, -1)
		return
	}
	if c.tool != "" {
		if c.tool == "drawPanel" {
			if (canvasRect{size: c.viewport}).contains(c.point(p)) {
				start(c.tool, canvasBox{}, -1)
			}
			return
		}
		if primary.contains(c.point(p)) {
			b = primary
		}
		if b.key != "" {
			c.occurrence = b.path
			w.selectKeys(b.key)
			start(c.tool, b, -1)
		}
		return
	}
	if primary.parent != "" {
		rect := c.screen(primary.canvasRect)
		for _, i := range []int{2, 0, 1} {
			if rect.handle(i).Distance(p) <= 8*c.dpi {
				start("resize", primary, i)
				return
			}
		}
	}
	multi := k.HasShift() || k.HasCtrlOrMeta()
	if b.key == "" {
		if !multi {
			w.selectKeys()
		}
		start("marquee", canvasBox{}, -1)
		return
	}
	if !multi && c.lastPath == b.path && c.lastTime < .38 && p.Distance(c.lastPoint) < 5*c.dpi {
		c.lastPath = ""
		if n := w.node(b.key); n != nil {
			if n.Tag == "use" {
				w.enterComponent(n.Attrs["src"])
			} else if layerHasText(n, w.tree) {
				w.editText(b.key)
			}
		}
		return
	}
	c.lastPath, c.lastPoint, c.lastTime = b.path, p, 0
	if b.parent == "" && multi {
		start("marquee", canvasBox{}, -1)
		return
	}
	if multi || !slices.Contains(w.selected, b.key) {
		c.occurrence = b.path
		w.pick(b.key, multi)
	} else if w.repickCanvas(b) {
		w.selectKeys(w.selected...)
	}
	if !slices.Contains(w.selected, b.key) {
		return
	}
	if b.parent == "" {
		start("marquee", canvasBox{}, -1)
	} else if b.free() {
		start("move", b, -1)
	} else {
		start("flow", b, -1)
	}
}

func (w *UIWorkspace) canvasKeys(k *hid.Keyboard) {
	c := &w.canvas
	var delta matrix.Vec2
	shift := false
	for _, p := range k.KeyPresses() {
		if p.HasCtrlOrMeta() {
			continue
		}
		switch p.Key {
		case hid.KeyboardKeyF:
			c.fit()
		case hid.KeyboardKey1:
			c.zoomAt(c.area.Scale(.5), c.dpi)
		case hid.KeyboardKeyR:
			w.setCanvasTool("drawPanel")
		case hid.KeyboardKeyEscape:
			w.setCanvasTool("")
		case hid.KeyboardKeyLeft:
			delta[0] = -1
		case hid.KeyboardKeyRight:
			delta[0] = 1
		case hid.KeyboardKeyUp:
			delta[1] = -1
		case hid.KeyboardKeyDown:
			delta[1] = 1
		default:
			continue
		}
		shift = p.Shift
		break
	}
	if delta == (matrix.Vec2{}) {
		return
	}
	b := c.box(w.canvasPath())
	if b.parent == "" {
		return
	}
	if b.free() {
		if shift {
			delta = delta.Scale(10)
		}
		w.canvasMove(b, delta)
	} else if n := w.node(b.key); n != nil && len(w.selected) == 1 {
		w.stepLayer(n, int(delta[0]+delta[1]))
	}
}

func (c *canvasState) grip() canvasRect {
	p := c.screen(canvasRect{size: c.viewport}).handle(0)
	return canvasRect{p.Add(matrix.Vec2{9, -18}.Scale(c.dpi)), matrix.Vec2{6, 36}.Scale(c.dpi)}
}

func (w *UIWorkspace) canvasPlace(id string, r canvasRect, show bool) {
	e := w.element(id).UI
	if !show || r.size[0] <= 0 || r.size[1] <= 0 {
		e.Hide()
		return
	}
	e.Show()
	e.Layout().Scale(float32(r.size[0]), float32(r.size[1]))
	e.Layout().SetOffset(float32(r.at[0]), float32(r.at[1]))
}

func (w *UIWorkspace) paintCanvas() {
	c := &w.canvas
	view := c.screen(canvasRect{size: c.viewport})
	w.canvasPlace("frame", view, w.texture != "")
	w.label("canvasZoom", fmt.Sprintf("%.0f%%", 100*c.scale/c.dpi))
	w.canvasPlace("viewportGrip", c.grip(), !w.playing)
	w.drawRulers()
	active := !w.playing && !w.busy()
	primary := c.box(w.canvasPath())
	rect := primary.canvasRect
	detail := ""
	var insertion canvasRect
	var snap canvasSnap
	show := primary.path != ""
	dragging := c.drag.mode != "" && c.drag.mode != "pan"
	if dragging {
		g := w.canvasPreview(c.drag)
		snap, rect, insertion, detail = g.snap, g.rect, g.insertion, g.label
		show = true
	}
	v := c.screen(rect)
	w.canvasPlace("activePick", v, active && show)
	w.canvasPlace("insertMark", c.screen(insertion), active && dragging)
	w.canvasPlace("hoverPick", c.screen(c.box(c.hover).canvasRect), active && c.hover != "" && c.hover != primary.path && !dragging)
	for i := range 3 {
		p := v.handle(i)
		r := canvasRect{p.Subtract(matrix.Vec2{4, 4}.Scale(c.dpi)), matrix.Vec2{8, 8}.Scale(c.dpi)}
		w.canvasPlace("resizeHandle"+strconv.Itoa(i), r, active && primary.parent != "" && c.tool == "" && (!dragging || c.drag.mode == "resize") && !w.brushing())
	}
	for i, id := range []string{"guideX", "guideY"} {
		line := view
		line.at[i] += snap.line[i] * c.scale
		line.size[i] = max(1, c.dpi)
		w.canvasPlace(id, line, active && snap.active[i])
	}
	extras := 0
	if active && !dragging && primary.key != "" {
		for _, box := range c.boxes {
			if box.owner == "" && box.path != primary.path && slices.Contains(w.selected, box.key) && box.size[0] > 0 && box.size[1] > 0 {
				w.canvasPlace("extraPick"+strconv.Itoa(extras), c.screen(box.canvasRect), true)
				extras++
				if extras == 12 {
					break
				}
			}
		}
	}
	for ; extras < 12; extras++ {
		w.element("extraPick" + strconv.Itoa(extras)).UI.Hide()
	}
	if detail == "" && show {
		detail = fmt.Sprintf("%s    %.0f × %.0f    X %.0f   Y %.0f", primary.key, rect.size[0], rect.size[1], rect.at[0], rect.at[1])
	}
	if slices := w.drawSliceGuides(); slices != "" {
		detail = slices
	}
	if c.tool == "drawSample" {
		detail = w.Host.Messages.Label("editor.studio.reportSample", "Sample fill   /   Shift for text   /   Esc to exit")
	}
	if active && detail != "" {
		w.label("canvasReadout", detail)
		w.element("canvasReadout").UI.Show()
	} else {
		w.element("canvasReadout").UI.Hide()
	}
}

func (w *UIWorkspace) drawRulers() {
	c := &w.canvas
	origin := c.origin()
	step := matrix.Float(8)
	for step*c.scale < 68*c.dpi {
		step *= 2
	}
	for axis, prefix := range []string{"tickX", "tickY"} {
		offset := matrix.Vec2{0, -18}
		if axis == 1 {
			offset = matrix.Vec2{-34, 0}
		}
		pos := origin.Add(offset.Scale(c.dpi))
		for i := range 12 {
			id := prefix + strconv.Itoa(i)
			tick := w.element(id)
			value := matrix.Float(i) * step
			if value > c.viewport[axis] || pos[1-axis] < 0 || w.playing {
				tick.UI.Hide()
				continue
			}
			pos[axis] = origin[axis] + value*c.scale
			tick.UI.Show()
			tick.UI.Layout().SetOffset(float32(pos[0]), float32(pos[1]))
			w.label(id, strconv.Itoa(int(value)))
		}
	}
}
