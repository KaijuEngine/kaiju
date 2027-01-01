package motion_workspace

import (
	"slices"
	"strconv"

	"kaijuengine.com/engine/motion"
	"kaijuengine.com/engine/motion/motiondoc"
	"kaijuengine.com/matrix"
	"kaijuengine.com/platform/hid"
)

type pathDrag struct {
	geometry    *motion.Geometry
	start, last matrix.Vec2
	handle      int
	change      edit
}

func (w *Workspace) pathGuide(commands []any) *motion.Path {
	resolved := keyUnbound(commands, w.comp.Parameters).([]any)
	guide, _ := motiondoc.Path(resolved)
	return guide
}

func (w *Workspace) insertCommand(a []any, at int, op string) []any {
	var x, y float64
	for j := at - 1; j >= 0; j-- {
		cmd := list(a[j])
		if len(cmd) < 3 {
			continue
		}
		x, _ = keyUnbound(cmd[len(cmd)-2], w.comp.Parameters).(float64)
		y, _ = keyUnbound(cmd[len(cmd)-1], w.comp.Parameters).(float64)
		break
	}
	width, _ := w.comp.Canvas.Size()
	d := float64(width) / 12
	cmd := []any{op}
	switch op {
	case "Q":
		cmd = append(cmd, x+d/2, y-d)
	case "C":
		cmd = append(cmd, x+d/3, y-d, x+2*d/3, y+d)
	}
	if op != "Z" {
		cmd = append(cmd, x+d, y)
	}
	return slices.Insert(a, at, any(cmd))
}

func (w *Workspace) pathCommands() []any {
	i := &w.inspector
	if i.pathDrag != nil && i.pathDrag.change.Values != nil {
		return list(i.pathDrag.change.Values[i.detail])
	}
	return list(w.detailSource())
}
func (w *Workspace) pathHandles() (pts [3]matrix.Vec2, count int) {
	i := &w.inspector
	if i.page != "properties" || (i.detail != "commands" && i.detail != "path") || w.playing || w.proposal != nil || w.timingBusy() || w.canvas.drag != nil || !w.canvasGeometry() {
		return
	}
	a := w.pathCommands()
	if i.index < 0 || i.index >= len(a) {
		return
	}
	cmd := list(a[i.index])
	for j := 1; j+1 < len(cmd); j += 2 {
		x, _ := keyUnbound(cmd[j], w.comp.Parameters).(float64)
		y, _ := keyUnbound(cmd[j+1], w.comp.Parameters).(float64)
		pt, ok := w.canvas.geometry.PathPoint(i.detailID, matrix.Vec2{matrix.Float(x), matrix.Float(y)}, i.detail == "path")
		if !ok {
			return
		}
		pts[count] = w.canvas.pixel(pt)
		count++
	}
	return
}

func (w *Workspace) paintPath() {
	i := &w.inspector
	pts, n := w.pathHandles()
	place := func(name string, p matrix.Vec2, sz matrix.Float, show bool) {
		size := matrix.Vec2One().Scale(sz * w.canvas.dpi)
		w.canvasPlace(name, p.Subtract(size.Scale(.5)), size, show)
	}
	for j := range pts {
		place("moHandle"+strconv.Itoa(j), pts[j], 10, j < n)
	}
	for j := range 24 {
		var pt matrix.Vec2
		ok := n > 0 && i.guide != nil
		if ok {
			local := i.guide.PointAt(matrix.Float(j) / 23)
			pt, ok = w.canvas.geometry.PathPoint(i.detailID, local, i.detail == "path")
			pt = w.canvas.pixel(pt)
		}
		place("moCurve"+strconv.Itoa(j), pt, 3, ok)
	}
}

func (w *Workspace) cancelPath() {
	i := &w.inspector
	if i.pathDrag == nil {
		return
	}
	w.endPreview()
	i.pathDrag = nil
	w.refresh()
}

func (w *Workspace) editPath(p matrix.Vec2, inside bool) bool {
	i := &w.inspector
	d := i.pathDrag
	m := &w.Host.Window.Mouse
	if d == nil {
		if !inside || !m.Pressed(hid.MouseButtonLeft) {
			return false
		}
		pts, n := w.pathHandles()
		for j := range n {
			if p.Distance(pts[j]) > 8*w.canvas.dpi {
				continue
			}
			if m.Released(hid.MouseButtonLeft) {
				return true
			}
			cmd := list(w.pathCommands()[i.index])
			if keyBound(cmd[1+2*j]) || keyBound(cmd[2+2*j]) {
				w.message(w.messages().Label("editor.motion.thisPointUsesAnInputEditIt", "This point uses an input • edit it in Inputs"))
				return true
			}
			i.pathDrag = &pathDrag{geometry: w.canvas.geometry, start: p, last: p, handle: j}
			return true
		}
		return false
	}
	if w.IsBlurred || w.Host.Window.Keyboard.KeyDown(hid.KeyboardKeyEscape) {
		w.cancelPath()
		return true
	}
	if d.last != p {
		d.last = p
		delta, ok := d.geometry.PathDelta(i.detailID, p.Subtract(d.start).Scale(1/w.canvas.scale), i.detail == "path")
		if !ok {
			w.cancelPath()
			return true
		}
		a := slices.Clone(list(w.detailSource()))
		cmd := slices.Clone(list(a[i.index]))
		for axis := range 2 {
			index := 1 + 2*d.handle + axis
			cmd[index] = cmd[index].(float64) + float64(delta[axis])
		}
		a[i.index] = cmd
		d.change = w.detailEdit(a)
		if err := w.previewEdits(d.change); err != nil {
			w.cancelPath()
			w.message(w.errorText(err))
			return true
		}
		i.guide = w.pathGuide(a)
	}
	if !m.Held(hid.MouseButtonLeft) {
		w.cancelPath()
		if d.change.Values != nil && d.start.Distance(p) > 1 {
			w.apply(d.change)
		}
	}
	return true
}
