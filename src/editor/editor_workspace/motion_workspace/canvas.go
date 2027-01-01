package motion_workspace

import (
	"fmt"
	"slices"
	"strconv"
	"time"

	"kaijuengine.com/engine/motion"
	"kaijuengine.com/matrix"
	"kaijuengine.com/platform/hid"
)

type canvasState struct {
	autoKey         bool
	poseCanvas      *motion.Canvas
	poseTime        float64
	pose            fields
	area, size, pan matrix.Vec2
	scale, dpi      matrix.Float
	manual, snap    bool
	sampled         *motion.Canvas
	at              float64
	geometry        *motion.Geometry
	owners          map[string]string
	ownerScope      string
	hover, lastID   string
	lastClick       time.Time
	drag            *canvasDrag
}

type canvasDrag struct {
	mode             string
	start, last, pan matrix.Vec2
	before           *motion.Geometry
	ids              []string
	edits            []edit
	track            fields
	key              int
	playAt, restore  float64
	moved            bool
	ghost            *motion.Output
	guides           matrix.Vec2
}

func (w *Workspace) initCanvas()      { w.canvas.snap = true }
func (w *Workspace) canvasBusy() bool { return w.canvas.drag != nil || w.inspector.pathDrag != nil }

func (c *canvasState) origin() matrix.Vec2 {
	return c.area.Subtract(c.size.Scale(c.scale)).Scale(.5).Add(c.pan)
}
func (c *canvasState) point(p matrix.Vec2) matrix.Vec2 {
	return p.Subtract(c.origin()).Scale(1 / c.scale)
}
func (c *canvasState) pixel(p matrix.Vec2) matrix.Vec2 {
	return c.origin().Add(p.Scale(c.scale))
}
func (c *canvasState) zoom(p matrix.Vec2, factor matrix.Float) {
	if c.scale <= 0 {
		return
	}
	anchor := c.point(p)
	c.scale = matrix.Clamp(c.scale*factor, .005, 32*c.dpi)
	c.pan = c.pan.Add(p.Subtract(c.pixel(anchor)))
	c.manual = true
}
func (w *Workspace) zoomCanvas(factor float32) {
	c := &w.canvas
	c.zoom(c.area.Scale(.5), matrix.Float(factor))
}
func (w *Workspace) fitCanvas() {
	c := &w.canvas
	c.manual = false
	c.pan = matrix.Vec2{}
	if c.size.X() > 0 && c.size.Y() > 0 {
		c.scale = max(.005, min((c.area.X()-48*c.dpi)/c.size.X(), (c.area.Y()-48*c.dpi)/c.size.Y()))
	}
}
func (w *Workspace) frameCanvas(id string) bool {
	c := &w.canvas
	if !w.canvasGeometry() {
		return false
	}
	lo, hi, ok := c.geometry.Bounds(id)
	if !ok {
		return false
	}
	size := hi.Subtract(lo)
	c.scale = matrix.Clamp(min(c.area.X()/max(size.X(), 1), c.area.Y()/max(size.Y(), 1))*.72, .005, 32*c.dpi)
	c.pan = c.size.Subtract(lo.Add(hi)).Scale(.5 * c.scale)
	c.manual = true
	return true
}

func (w *Workspace) cancelCanvas() {
	c := &w.canvas
	if d := c.drag; d != nil {
		w.closeGhost(d)
		c.drag = nil
		if d.mode == "pan" {
			c.pan = d.pan
		} else if d.moved {
			if err := w.previewEdits(); err != nil {
				w.message(w.errorText(err))
			}
			w.seek(d.restore)
		}
	}
	c.sampled, c.geometry = nil, nil
}

// Map every paintable descendant to the next object in the active scope.
// Linked composition contents stay one selectable object.
func (w *Workspace) canvasOwners() {
	if w.canvas.owners != nil && w.canvas.ownerScope == w.scope {
		return
	}
	w.canvas.ownerScope = w.scope
	owners := w.canvas.owners
	if owners == nil {
		owners = make(map[string]string)
	}
	clear(owners)
	var walk func([]any, string, bool)
	walk = func(items []any, owner string, active bool) {
		for _, item := range items {
			s := item.(fields)
			id := s["id"].(string)
			if w.locked[id] || w.hidden[id] {
				continue
			}
			direct := owner
			if active && direct == "" {
				direct = id
			}
			if direct != "" {
				owners[id] = direct
			}
			if children, ok := s["children"].([]any); ok {
				walk(children, direct, active || id == w.scope)
			}
		}
	}
	shapes, _ := w.source["shapes"].([]any)
	walk(shapes, "", w.scope == "")
	w.canvas.owners = owners
}

func (w *Workspace) canvasGeometry() bool {
	c := &w.canvas
	if w.comp == nil {
		return false
	}
	if c.sampled != w.comp.Canvas || c.at != w.time {
		c.sampled, c.at = w.comp.Canvas, w.time
		var err error
		c.geometry, err = c.sampled.GeometryAt(w.Host, c.at)
		if err != nil {
			w.message(w.errorText(err))
		}
	}
	return c.geometry != nil
}

func (c *canvasState) owner(id string) string {
	for id != "" {
		if owner := c.owners[id]; owner != "" {
			return owner
		}
		// Instance IDs prefix linked leaf IDs. Keep slashes in authored IDs.
		for len(id) > 0 && id[len(id)-1] != '/' {
			id = id[:len(id)-1]
		}
		if len(id) > 0 {
			id = id[:len(id)-1]
		}
	}
	return ""
}

func (c *canvasState) handles(id string) (scale, rot, pivot matrix.Vec2, ok bool) {
	lo, hi, ok := c.geometry.Bounds(id)
	if !ok {
		return
	}
	_, p := c.geometry.Origin(id)
	pivot = c.pixel(p)
	scale = c.pixel(hi).Add(matrix.Vec2{3, 3}.Scale(c.dpi))
	rot = c.pixel(matrix.Vec2{(lo.X() + hi.X()) * .5, lo.Y()}).Subtract(matrix.Vec2{0, 18 * c.dpi})
	return
}

// Select menus float outside their controls. The canvas polls the mouse
// directly, so it must yield to the menu even before an option is clicked.
func (w *Workspace) overSelectMenu(point matrix.Vec2) bool {
	for _, e := range w.Doc.GetElementsByTagName("select") {
		s := e.UI.ToSelect()
		if s.IsOpen() && s.OptionsPanel().Base().PaintContainsPoint(point) {
			return true
		}
	}
	return false
}

func (w *Workspace) updateCanvas() {
	c := &w.canvas
	pane := w.el("canvasPane").UI
	if !pane.IsActive() || w.comp == nil || w.inspector.editSource {
		return
	}
	area, dpi := pane.Layout().PixelSize(), matrix.Float(w.Host.Window.UIScale())
	if area.X() <= 0 || area.Y() <= 0 {
		return
	}
	size := matrix.NewVec2(w.comp.Canvas.Size())
	if area != c.area || dpi != c.dpi || size != c.size {
		if size != c.size {
			c.manual = false
		}
		c.area, c.dpi, c.size = area, dpi, size
		if !c.manual {
			w.fitCanvas()
		}
	}
	p, ok := pane.CursorPositionInBox()
	p = p.Multiply(area)
	m, k := &w.Host.Window.Mouse, &w.Host.Window.Keyboard
	cursor := w.Host.Window.NavigationCenteredPosition()
	inside := ok && !w.IsBlurred && pane.PaintContainsPoint(cursor) && !w.overSelectMenu(cursor)
	if w.editPath(p, inside) {
		w.paintCanvas()
		return
	}
	c.hover = ""
	if w.IsBlurred || k.KeyDown(hid.KeyboardKeyEscape) {
		if c.drag != nil {
			w.cancelCanvas()
		}
	} else if c.drag != nil {
		w.canvasMove(p, k, m)
	} else if inside || w.Host.Window.Navigation.Owns(c) && w.Host.Window.Navigation.Pending() {
		if g, ok := w.Host.Window.Navigation.Take(c, inside); ok {
			if g.Scale != 1 {
				c.zoom(g.BeforePan(p), g.Scale)
			}
			c.pan.AddAssign(g.Pan)
			c.manual = true
		}
		if m.Scrolled() {
			c.zoom(p, matrix.Pow(matrix.Float(1.15), matrix.Clamp(m.ScrollY, -4, 4)))
		}
		if m.Pressed(hid.MouseButtonMiddle) || k.KeyHeld(hid.KeyboardKeySpace) && m.Pressed(hid.MouseButtonLeft) {
			c.drag = &canvasDrag{mode: "pan", start: p, pan: c.pan}
		} else if !w.playing && !w.timingBusy() && w.proposal == nil && w.canvasGeometry() {
			w.canvasOwners()
			leaf := c.geometry.HitWhere(c.point(p), func(id string) bool { return c.owner(id) != "" })
			c.hover = c.owner(leaf)
			if m.Pressed(hid.MouseButtonLeft) {
				w.canvasPress(p, k)
			}
		}
		if !m.Down(hid.MouseButtonLeft) && !m.Down(hid.MouseButtonMiddle) {
			c.drag = nil
		}
	}
	w.paintCanvas()
}

func (w *Workspace) canvasPress(p matrix.Vec2, k *hid.Keyboard) {
	c := &w.canvas
	mode := w.mode
	if len(w.selection) == 1 && mode == "design" {
		id := w.selection[0]
		if s, r, _, ok := c.handles(id); ok && c.owners[id] != "" {
			if p.Distance(s) <= 8*c.dpi {
				mode, c.hover = "scale", id
			} else if p.Distance(r) <= 8*c.dpi {
				mode, c.hover = "rotation", id
			}
		}
	}
	if c.hover == "" {
		w.selectShapes()
		return
	}
	if c.lastID == c.hover && time.Since(c.lastClick) < 350*time.Millisecond && w.shape(c.hover)["type"] == "group" {
		w.scope = c.hover
		c.lastID = ""
		w.selectShapes()
		w.refresh()
		return
	}
	c.lastID, c.lastClick = c.hover, time.Now()
	i := slices.Index(w.selection, c.hover)
	if k.HasShift() && mode != "scale" && mode != "rotation" {
		ids := slices.Clone(w.selection)
		if i < 0 {
			ids = append(ids, c.hover)
		} else {
			ids = slices.Delete(ids, i, i+1)
		}
		w.selectShapes(ids...)
		return
	}
	if i < 0 {
		w.selectShapes(c.hover)
	}
	if len(w.selection) == 0 {
		return
	}
	ids := slices.Clone(w.selection)
	for _, id := range ids {
		if c.owners[id] == "" {
			w.message(w.messages().Label("editor.motion.selectionContainsLockedObjectsOrCrossesGroup", "Selection contains locked objects or crosses group scope"))
			return
		}
	}
	d := &canvasDrag{before: c.geometry, start: p, last: p, ids: ids, mode: mode, restore: w.time, playAt: w.time, guides: matrix.Vec2{-1, -1}}
	if mode == "motion" && !w.canvas.autoKey {
		if !w.canvasChooseKey(d) {
			return
		}
	}
	c.drag = d
}

func (w *Workspace) canvasPlace(id string, pt, size matrix.Vec2, show bool) {
	e := w.el(id).UI
	if !show {
		e.Hide()
		return
	}
	e.Show()
	e.Layout().Scale(float32(max(1, size.X())), float32(max(1, size.Y())))
	e.Layout().SetOffset(float32(pt.X()), float32(pt.Y()))
}

func (w *Workspace) paintCanvas() {
	c := &w.canvas
	for _, id := range []string{"mcMat", "motionImage"} {
		w.canvasPlace(id, c.origin(), c.size.Scale(c.scale), true)
	}
	active := !w.playing && !w.timingBusy() && w.proposal == nil && w.canvasGeometry()
	box := func(name, id string, g *motion.Geometry, show bool) {
		var lo, hi matrix.Vec2
		if show {
			lo, hi, show = g.Bounds(id)
		}
		pad := matrix.Vec2One().Scale(2 * c.dpi)
		w.canvasPlace(name, c.pixel(lo).Subtract(pad), hi.Subtract(lo).Scale(c.scale).Add(pad.Scale(2)), show)
	}
	knob := func(name string, pos matrix.Vec2, sz matrix.Float, show bool) {
		size := matrix.Vec2One().Scale(c.dpi * sz)
		w.canvasPlace(name, pos.Subtract(size.Scale(.5)), size, show)
	}
	box("mcHover", c.hover, c.geometry, active && c.hover != "" && !slices.Contains(w.selection, c.hover))
	for i := range 16 {
		id := ""
		if i < len(w.selection) {
			id = w.selection[i]
		}
		box("mcSel"+strconv.Itoa(i), id, c.geometry, active && id != "")
	}
	var s, r, p matrix.Vec2
	handles := active && len(w.selection) == 1 && w.mode == "design" && c.drag == nil
	if handles {
		s, r, p, handles = c.handles(w.selection[0])
	}
	knob("mcScale", s, 9, handles)
	knob("mcRotation", r, 10, handles)
	knob("mcPivot", p, 5, handles)
	d := c.drag
	ghost := active && d != nil && d.moved && d.mode != "pan"
	showGhost := false
	if ghost && d.ghost != nil {
		if _, err := d.ghost.Refresh(); err != nil {
			w.closeGhost(d)
			w.message(w.errorText(err))
		} else if tex := d.ghost.Texture(); tex != nil {
			showGhost = true
			if e := w.el("mcOrigin").UI; e.ToPanel().Background() != tex {
				e.ToImage().SetTexture(tex)
			}
		}
	}
	w.canvasPlace("mcOrigin", c.origin(), c.size.Scale(c.scale), showGhost)
	var a, b matrix.Vec2
	if ghost {
		id := d.ids[0]
		box("mcGhost", id, d.before, true)
		lo, hi, _ := d.before.Bounds(id)
		a = c.pixel(lo.Add(hi).Scale(.5))
		lo, hi, ok := c.geometry.Bounds(id)
		b = c.pixel(lo.Add(hi).Scale(.5))
		if !ok {
			b = a.Add(d.last.Subtract(d.start))
		}
	} else {
		w.el("mcGhost").UI.Hide()
	}
	for i := range 12 {
		knob("mcDot"+strconv.Itoa(i), matrix.Vec2Lerp(a, b, matrix.Float(i+1)/13), 3, ghost && a.Distance(b) > 40*c.dpi)
	}
	for axis, id := range []string{"mcGuideX", "mcGuideY"} {
		show := ghost && d.guides[axis] >= 0
		var pt matrix.Vec2
		size := c.area
		size[axis] = c.dpi
		if show {
			pt[axis] = c.origin()[axis] + d.guides[axis]*c.scale
		}
		w.canvasPlace(id, pt, size, show)
	}
	w.paintPath()
	if w.playing {
		w.el("mcStatus").UI.Hide()
		return
	}
	w.el("mcStatus").UI.Show()
	tip := w.messages().Label("editor.motion.wheelZoomMiddleDragPanShiftAdd", "Wheel zoom  ·  Middle drag pan  ·  Shift add")
	if w.mode == "enter" || w.mode == "exit" {
		tip = w.messages().Label("editor.motion.pullAStartingOrEndingPoseRelease", "Pull a starting or ending pose  ·  Release to play")
	} else if c.autoKey {
		tip = w.messages().Label("editor.motion.autoKeyDragToRecordAtThis", "Auto Key  ·  Drag to record at this frame")
	} else if w.mode == "motion" {
		tip = w.messages().Label("editor.motion.dragTheSelectedPositionTrackSNearest", "Drag the selected position track’s nearest key")
	} else if handles {
		tip = w.messages().Label("editor.motion.squareScalesCircleRotatesAltBypassesSnap", "Square scales  ·  Circle rotates  ·  Alt bypasses snap")
	}
	if ghost {
		tip = fmt.Sprintf("%.1f × %.1f px   %s", (b.X()-a.X())/c.scale, (b.Y()-a.Y())/c.scale, w.messages().Label("editor.animUI.esc", "Esc cancels"))
	}
	w.label("mcStatus", fmt.Sprintf("%.0f%%   %s", 100*c.scale/c.dpi, tip))
}
