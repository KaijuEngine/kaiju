package ui_workspace

import (
	"slices"
	"strconv"
	"strings"

	"kaijuengine.com/engine/ui/kui"
	"kaijuengine.com/matrix"
)

// All hit testing, snapping and editing is in the worker's logical CSS pixels.
// Only canvasView crosses into the host's physical screen coordinates. In
// particular the worker DPR has no effect on these calculations.
type canvasRect struct {
	at, size matrix.Vec2
}

func (r canvasRect) contains(p matrix.Vec2) bool {
	q := p.Subtract(r.at)
	return q[0] >= 0 && q[1] >= 0 && q[0] < r.size[0] && q[1] < r.size[1]
}

func (r canvasRect) handle(index int) matrix.Vec2 {
	v := r.at.Add(r.size)
	if index < 2 {
		v[1-index] -= r.size[1-index] / 2
	}
	return v
}

type canvasView struct {
	area, viewport, pan matrix.Vec2
	scale, dpi          matrix.Float
	manual              bool
}

func (v *canvasView) fit() {
	if v.viewport[0] == 0 || v.viewport[1] == 0 {
		return
	}
	// Keep space for the rulers above and the readout below the viewport.
	inner := v.area.Subtract(matrix.Vec2{78, 72}.Scale(v.dpi))
	v.scale = max(.025, min(inner[0]/v.viewport[0], inner[1]/v.viewport[1]))
	v.pan, v.manual = matrix.Vec2{}, false
}

func (v canvasView) origin() matrix.Vec2 {
	return v.area.Subtract(v.viewport.Scale(v.scale)).Scale(.5).Add(v.pan)
}
func (v canvasView) point(p matrix.Vec2) matrix.Vec2 {
	return p.Subtract(v.origin()).Scale(1 / v.scale)
}
func (v canvasView) screen(r canvasRect) canvasRect {
	return canvasRect{v.origin().Add(r.at.Scale(v.scale)), r.size.Scale(v.scale)}
}

func (v *canvasView) zoomAt(at matrix.Vec2, scale matrix.Float) {
	if v.scale == 0 {
		return
	}
	anchor := v.point(at)
	v.manual, v.scale = true, matrix.Clamp(scale, .025*v.dpi, 8*v.dpi)
	v.pan = v.pan.Add(at.Subtract(v.origin().Add(anchor.Scale(v.scale))))
}

type canvasBox struct {
	canvasRect
	key, path, parent, owner string
	content                  matrix.Vec2
	style                    map[string]any
	declarations             map[string]any
	grow                     matrix.Float
	clip                     canvasRect
	z                        int
}

func (b canvasBox) css(property string) string {
	v, _ := b.style[property].(string)
	return v
}

// A presentation value may have resolved a custom property to pixels.
// Retain the authored variable expression when offsetting that length.
func (b canvasBox) length(property string) string {
	record, _ := b.declarations[property].(map[string]any)
	if raw, _ := record["value"].(string); strings.HasPrefix(raw, "var(") || strings.HasPrefix(raw, "calc(") {
		return raw
	}
	return b.css(property)
}

func (b canvasBox) free() bool {
	return b.css("position") == "absolute" || b.css("position") == "fixed"
}

// A repeated instance is picked by path. It is always edited by its stable
// authored key. Private descendants of a <use> resolve to its public instance,
// but slot children supplied by the caller are independently selectable.
func canvasBoxes(nodes []kui.Node, metrics map[string]any, viewport matrix.Vec2) []canvasBox {
	boxes := make([]canvasBox, 0, len(nodes))
	byPath := make(map[string]int, len(nodes))
	for _, n := range nodes {
		metric, _ := metrics[n.Path].(map[string]any)
		rect, _ := metric["rect"].(map[string]any)
		num := func(s string) matrix.Float {
			x, _ := rect[s].(float64)
			return matrix.Float(x)
		}
		style, _ := metric["styles"].(map[string]any)
		b := canvasBox{
			canvasRect: canvasRect{matrix.Vec2{num("x"), num("y")}, matrix.Vec2{num("width"), num("height")}},
			path:       n.Path, key: n.Key, style: style, clip: canvasRect{size: viewport},
		}
		b.declarations, _ = metric["declarations"].(map[string]any)
		grow, _ := metric["flexGrow"].(float64)
		b.grow = matrix.Float(grow)
		if dims, _ := metric["contentSize"].([]any); len(dims) == 2 {
			for i, d := range dims {
				n, _ := d.(float64)
				b.content[i] = matrix.Float(n)
			}
		}
		if i := strings.LastIndexByte(n.Path, '/'); i >= 0 {
			b.parent = n.Path[:i]
			if idx, ok := byPath[b.parent]; ok {
				parent := boxes[idx]
				b.clip, b.z = parent.clip, parent.z
				for axis, prop := range []string{"overflow-x", "overflow-y"} {
					overflow := parent.css(prop)
					if overflow == "" {
						overflow = parent.css("overflow")
					}
					switch overflow {
					case "hidden", "clip", "auto", "scroll":
						low := max(b.clip.at[axis], parent.at[axis])
						high := min(b.clip.at[axis]+b.clip.size[axis], parent.at[axis]+parent.size[axis])
						b.clip.at[axis], b.clip.size[axis] = low, high-low
					}
				}
				if n.Source != "" {
					b.key = parent.key
					b.owner = parent.owner
					if b.owner == "" {
						b.owner = parent.path
					}
				}
			}
		}
		if z, err := strconv.Atoi(b.css("z-index")); err == nil {
			b.z += z
		}
		byPath[n.Path] = len(boxes)
		boxes = append(boxes, b)
	}
	return boxes
}

func canvasHit(boxes []canvasBox, p matrix.Vec2) string {
	var top *canvasBox
	for i := range boxes {
		b := &boxes[i]
		if (top == nil || b.z >= top.z || top.parent == "") && b.contains(p) && b.clip.contains(p) {
			top = b
		}
	}
	if top != nil {
		if top.owner != "" {
			return top.owner
		}
		return top.path
	}
	return ""
}

type canvasSnap struct {
	delta, line matrix.Vec2
	active      [2]bool
}

// Compare edges and centres to the viewport, the container and siblings.
// handle == -1 moves the entire box. 0, 1 and 2 resize X, Y and XY.
func canvasAlign(box canvasBox, delta matrix.Vec2, handle int, boxes []canvasBox, selected []string, viewport matrix.Vec2, distance matrix.Float) canvasSnap {
	out := canvasSnap{delta: delta}
	for axis := range 2 {
		if handle >= 0 && handle < 2 && handle != axis {
			out.delta[axis] = 0
			continue
		}
		best := distance
		check := func(other canvasRect) {
			if other.size[axis] <= 0 {
				return
			}
			for j := range 3 {
				if handle >= 0 && j != 2 {
					continue
				}
				p := box.at[axis] + box.size[axis]*matrix.Float(j)*.5 + delta[axis]
				for k := range 3 {
					target := other.at[axis] + other.size[axis]*matrix.Float(k)*.5
					if d := matrix.Abs(target - p); d < best {
						best = d
						out.delta[axis], out.line[axis], out.active[axis] = delta[axis]+target-p, target, true
					}
				}
			}
		}
		check(canvasRect{size: viewport})
		for _, other := range boxes {
			if (other.parent == box.parent || other.path == box.parent) && !slices.Contains(selected, other.key) {
				check(other.canvasRect)
			}
		}
	}
	return out
}

// Preserve percentage, theme and expression-based sizing while moving edges.
// The fallback applies only to an intrinsic dimension with no authored length.
func canvasLength(value string, delta, fallback matrix.Float) string {
	px := func(v matrix.Float) string { return strconv.FormatFloat(float64(v), 'f', -1, 32) + "px" }
	if value == "0" {
		return px(delta)
	}
	if n, err := strconv.ParseFloat(strings.TrimSuffix(value, "px"), 32); err == nil && strings.HasSuffix(value, "px") {
		return px(matrix.Float(n) + delta)
	}
	if strings.ContainsAny(value, "0123456789") || strings.HasPrefix(value, "var(") || strings.HasPrefix(value, "calc(") {
		if delta < 0 {
			return "calc(" + value + " - " + px(-delta) + ")"
		}
		return "calc(" + value + " + " + px(delta) + ")"
	}
	return px(fallback + delta)
}
