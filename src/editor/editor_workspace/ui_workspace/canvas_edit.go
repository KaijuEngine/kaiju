package ui_workspace

import (
	"fmt"
	"slices"
	"strconv"
	"strings"

	"kaijuengine.com/editor/authoring"
	"kaijuengine.com/localization"
	"kaijuengine.com/matrix"
)

// Gestures calculate a ghost and an insertion/guide line while dragging. No
// document change (or render worker) is started until the gesture commits.
type canvasGesture struct {
	rect, insertion            canvasRect
	snap                       canvasSnap
	label, before, name, value string
}

func (w *UIWorkspace) canvasPreview(d canvasDrag) canvasGesture {
	c := &w.canvas
	g := canvasGesture{rect: d.box.canvasRect}
	a, b := c.point(d.start), c.point(d.point)
	delta := b.Subtract(a)
	for i := range 2 {
		delta[i] = matrix.Round(delta[i])
		a[i] = matrix.Round(matrix.Clamp(a[i], 0, c.viewport[i]))
		b[i] = matrix.Round(matrix.Clamp(b[i], 0, c.viewport[i]))
	}
	switch d.mode {
	case "viewport":
		g.rect = canvasRect{size: c.viewport}
		g.rect.size[0] = matrix.Clamp(c.viewport[0]+delta[0], 64, 4096)
		g.label = fmt.Sprintf("%s    %.0f × %.0f", w.studioMessages().Label("editor.studio.reportViewport", "Viewport"), g.rect.size[0], g.rect.size[1])
	case "drawPanel", "marquee":
		g.rect.at = matrix.Vec2Min(a, b)
		g.rect.size = matrix.Vec2Max(a, b).Subtract(g.rect.at)
		g.label = fmt.Sprintf("%.0f × %.0f", g.rect.size[0], g.rect.size[1])
	case "move", "resize":
		radius := matrix.Float(0)
		if c.snap && !d.alt {
			radius = 5 * c.dpi / c.scale
		}
		g.snap = canvasAlign(d.box, delta, d.handle, c.boxes, w.selected, c.viewport, radius)
		if d.mode == "resize" {
			g.rect.size = matrix.Vec2Max(matrix.Vec2{1, 1}, g.rect.size.Add(g.snap.delta))
		} else {
			g.rect.at = g.rect.at.Add(g.snap.delta)
		}
		g.label = fmt.Sprintf("%.0f × %.0f    X %.0f   Y %.0f", g.rect.size[0], g.rect.size[1], g.rect.at[0], g.rect.at[1])
	case "flow":
		g.rect.at = g.rect.at.Add(delta)
		g.before, g.insertion = canvasFlow(c.boxes, d.box, b, w.selected, c.box(d.box.parent), 2*c.dpi/c.scale)
		if g.before != "" {
			g.label = w.studioMessages().Format("editor.studio.infoMoveBeforeLayer", localization.Args{"layer": g.before})
		} else if g.insertion.size[0] > 0 {
			g.label = w.studioMessages().Label("editor.studio.infoMoveToEnd", "Move to end")
		} else {
			g.label = w.studioMessages().Label("editor.studio.infoDragAcrossSiblingsToReorder", "Drag across siblings to reorder")
		}
	default:
		amount := matrix.Round(delta.Length())
		px := func(v matrix.Float) string { return fmt.Sprintf("%.0fpx", v) }
		switch d.mode {
		case "drawGradient":
			angle := (int(matrix.Round(matrix.Rad2Deg(matrix.Atan2(delta[0], -delta[1])))) + 360) % 360
			g.name, g.value = "background-image", w.gradient(angle)
			g.label = fmt.Sprintf("%s    %d°", w.studioMessages().Label("editor.studio.reportGradient", "Gradient"), angle)
		case "drawBorder":
			g.name, g.value = "border", px(max(1, amount))+" solid currentColor"
		case "drawRadius":
			g.name, g.value = "border-radius", px(min(amount, min(g.rect.size[0], g.rect.size[1])/2))
		case "drawShadow":
			g.name, g.value = "box-shadow", px(delta[0])+" "+px(delta[1])+" 0px 0px #00000066"
			g.rect.at = g.rect.at.Add(delta)
		case "drawGap":
			g.name, g.value = "gap", px(amount)
		}
		if g.label == "" {
			g.label = g.name + "    " + g.value
		}
	}
	return g
}

// Project a drag onto the nearest sibling's insertion edge, including wrapped
// grids. Movement in flow changes order, never CSS offsets or positioning.
func canvasFlow(boxes []canvasBox, moving canvasBox, point matrix.Vec2, selected []string, parent canvasBox, thickness matrix.Float) (string, canvasRect) {
	dir := parent.css("flex-direction")
	axis := 1
	if strings.Contains(parent.css("display"), "grid") || strings.Contains(parent.css("display"), "flex") && !strings.HasPrefix(dir, "column") {
		axis = 0
	}
	reverse := strings.HasSuffix(dir, "-reverse")
	nearest := -1
	after := false
	var distance matrix.Float
	var mark canvasRect
	for i, b := range boxes {
		if b.owner != "" || b.parent != moving.parent || b.free() || b.size[0] <= 0 || b.size[1] <= 0 || slices.Contains(selected, b.key) {
			continue
		}
		for j := range 2 {
			at := b.at
			at[axis] += matrix.Float(j) * b.size[axis]
			q := at
			q[1-axis] = matrix.Clamp(point[1-axis], at[1-axis], at[1-axis]+b.size[1-axis])
			d := point.Distance(q)
			if nearest < 0 || d < distance {
				distance, nearest, after = d, i, (j == 1) != reverse
				mark = canvasRect{at, b.size}
				mark.size[axis] = thickness
			}
		}
	}
	if nearest < 0 {
		return "", canvasRect{}
	}
	if !after {
		return boxes[nearest].key, mark
	}
	for _, b := range boxes[nearest+1:] {
		if b.owner == "" && b.parent == moving.parent && b.key != boxes[nearest].key && !slices.Contains(selected, b.key) {
			return b.key, mark
		}
	}
	return "", mark
}

func (w *UIWorkspace) canvasCommit(d canvasDrag) {
	c := &w.canvas
	c.lastPath = ""
	g := w.canvasPreview(d)
	switch d.mode {
	case "drawSlices":
		value := c.slices.move(d.handle, d.point, c.sliceArea()).css()
		edits := w.styleEdits([]string{d.box.key}, "border-image-slice", value)
		if d.box.css("border-image-width") == "" {
			edits = append(edits, w.styleEdits([]string{d.box.key}, "border-image-width", "auto")...)
		}
		w.edit(edits)
	case "viewport":
		w.setInput("width", strconv.Itoa(int(g.rect.size[0])))
		w.render()
	case "marquee":
		var keys []string
		end := g.rect.at.Add(g.rect.size)
		for _, b := range c.boxes {
			if b.owner != "" || b.parent == "" || b.size[0] <= 0 || b.size[1] <= 0 || !g.rect.contains(b.at) {
				continue
			}
			hi := b.at.Add(b.size)
			if hi[0] <= end[0] && hi[1] <= end[1] && !slices.Contains(keys, b.key) {
				keys = append(keys, b.key)
			}
		}
		w.selectKeys(keys...)
	case "drawPanel":
		if g.rect.size[0] < 2 || g.rect.size[1] < 2 {
			return
		}
		key := w.newLayerKey("panel")
		edits := []authoring.StudioEdit{{Op: "insert", Parent: w.tree.Nodes[0].Key, Value: fmt.Sprintf("<div key=\"%s\"></div>", key)}}
		add := func(name, value string) {
			edits = append(edits, authoring.StudioEdit{Op: "rule", Key: key, Name: name, Value: value})
		}
		add("position", "absolute")
		add("box-sizing", "border-box")
		add("left", fmt.Sprintf("%.0fpx", g.rect.at[0]))
		add("top", fmt.Sprintf("%.0fpx", g.rect.at[1]))
		add("width", fmt.Sprintf("%.0fpx", g.rect.size[0]))
		add("height", fmt.Sprintf("%.0fpx", g.rect.size[1]))
		add("background-color", "#36536b")
		if w.edit(edits, key) {
			w.setCanvasTool("")
		}
	case "move":
		w.canvasMove(d.box, g.snap.delta)
	case "resize":
		w.canvasResize(d.box, g.rect.size.Subtract(d.box.size))
	case "flow":
		if g.insertion.size[0] == 0 || !c.box(d.box.parent).contains(c.point(d.point)) {
			return
		}
		n := w.node(d.box.key)
		if n == nil {
			return
		}
		var edits []authoring.StudioEdit
		for _, next := range authoring.StudioSelection(w.tree, w.selected) {
			if next.Parent != n.Parent {
				w.status(w.studioMessages().Label("editor.studio.selectSiblingsToReorderThemTogether", "Select siblings to reorder them together."))
				return
			}
			edits = append(edits, authoring.StudioEdit{Op: "move", Key: next.Key, Parent: n.Parent, Before: g.before})
		}
		w.edit(edits)
	default:
		if g.name != "" && w.edit(w.styleEdits([]string{d.box.key}, g.name, g.value)) {
			w.setCanvasTool("")
		}
	}
}

func hasCanvasLength(s string) bool { return s != "" && s != "auto" && s != "initial" && s != "unset" }

// Keep authored anchors. A right-pinned item moving right decreases its
// right inset. When both sides stretch the box, advance both edges together.
func canvasInsets(b canvasBox, parent canvasRect, delta matrix.Vec2, resizing bool) []authoring.StudioEdit {
	var edits []authoring.StudioEdit
	for axis, near := range []string{"left", "top"} {
		d := delta[axis]
		if d == 0 {
			continue
		}
		far := []string{"right", "bottom"}[axis]
		hasNear, hasFar := hasCanvasLength(b.css(near)), hasCanvasLength(b.css(far))
		pos := b.at[axis] - parent.at[axis]
		if !resizing && (hasNear || !hasFar) {
			edits = append(edits, authoring.StudioEdit{Op: "rule", Key: b.key, Name: near, Value: canvasLength(b.length(near), d, pos)})
		}
		if hasFar {
			edits = append(edits, authoring.StudioEdit{Op: "rule", Key: b.key, Name: far, Value: canvasLength(b.length(far), -d, parent.size[axis]-pos-b.size[axis])})
		}
	}
	return edits
}

func (w *UIWorkspace) canvasMove(moving canvasBox, delta matrix.Vec2) {
	if delta == (matrix.Vec2{}) {
		return
	}
	var edits []authoring.StudioEdit
	for _, node := range authoring.StudioSelection(w.tree, w.selected) {
		b := moving
		if node.Key != b.key {
			i := slices.IndexFunc(w.canvas.boxes, func(b canvasBox) bool { return b.key == node.Key })
			if i < 0 {
				w.status(w.studioMessages().Label("editor.studio.aSelectedLayerIsHidden", "A selected layer is hidden."))
				return
			}
			b = w.canvas.boxes[i]
		}
		if !b.free() {
			w.status(w.studioMessages().Label("editor.studio.moveFreeLayersSeparatelyFromFlow", "Move free layers separately from flow layers."))
			return
		}
		for _, style := range canvasInsets(b, w.canvas.box(b.parent).canvasRect, delta, false) {
			edits = append(edits, w.styleEdits([]string{b.key}, style.Name, style.Value)...)
		}
	}
	if len(edits) > 0 {
		w.edit(edits)
	}
}

func (w *UIWorkspace) canvasResize(b canvasBox, delta matrix.Vec2) {
	parent := w.canvas.box(b.parent)
	var edits []authoring.StudioEdit
	add := func(name, value string) { edits = append(edits, w.styleEdits([]string{b.key}, name, value)...) }
	if b.free() {
		for _, style := range canvasInsets(b, parent.canvasRect, delta, true) {
			add(style.Name, style.Value)
		}
	}
	for i, name := range []string{"width", "height"} {
		if delta[i] == 0 {
			continue
		}
		if b.free() && !hasCanvasLength(b.css(name)) && hasCanvasLength(b.css([]string{"left", "top"}[i])) && hasCanvasLength(b.css([]string{"right", "bottom"}[i])) {
			continue
		}
		if !b.free() && strings.Contains(parent.css("display"), "flex") && (i == 1) == strings.HasPrefix(parent.css("flex-direction"), "column") {
			if w.design.selector == "" {
				if pair := canvasSplit(w.canvas.boxes, b, i, delta[i]); len(pair) > 0 {
					for _, change := range pair {
						edits = append(edits, w.styleEdits([]string{change.Key}, change.Name, change.Value)...)
					}
					continue
				}
			}
			if hasCanvasLength(b.css("flex-basis")) {
				name = "flex-basis"
			}
		}
		basis := b.size[i]
		if b.css("box-sizing") != "border-box" && b.content[i] > 0 {
			basis = b.content[i]
			delta[i] = max(1-basis, delta[i])
		}
		add(name, canvasLength(b.length(name), delta[i], basis))
	}
	if len(edits) > 0 {
		w.edit(edits)
	}
}

// A divider between two flexible, zero-basis panes redistributes their
// combined weight. Other siblings keep exactly the same share of free space.
func canvasSplit(boxes []canvasBox, first canvasBox, axis int, delta matrix.Float) []authoring.StudioEdit {
	if first.grow <= 0 {
		return nil
	}
	var next canvasBox
	cross := 1 - axis
	for _, b := range boxes {
		if b.free() || b.owner != "" || b.parent != first.parent || b.at[axis] <= first.at[axis] || b.size[axis] <= 0 {
			continue
		}
		if b.at[cross] >= first.at[cross]+first.size[cross] || first.at[cross] >= b.at[cross]+b.size[cross] {
			continue
		}
		if next.path == "" || b.at[axis] < next.at[axis] {
			next = b
		}
	}
	if next.grow <= 0 || first.key == next.key {
		return nil
	}
	a, b := first.content[axis], next.content[axis]
	if a < 1 || b < 1 {
		return nil
	}
	total := first.grow + next.grow
	left := total * matrix.Clamp(a+delta, 1, a+b-1) / (a + b)
	edit := func(key string, value matrix.Float) authoring.StudioEdit {
		return authoring.StudioEdit{Op: "rule", Key: key, Name: "flex-grow", Value: strconv.FormatFloat(float64(value), 'f', -1, 32)}
	}
	return []authoring.StudioEdit{edit(first.key, left), edit(next.key, total-left)}
}
