package material_workspace

import (
	"slices"
	"time"

	studio "kaijuengine.com/editor/authoring/materialstudio"
	"kaijuengine.com/localization"
	m "kaijuengine.com/materials"
	"kaijuengine.com/matrix"
	"kaijuengine.com/platform/hid"
)

func (v *graphView) Update() {
	if v.w == nil {
		return
	}
	e := v.w.el("canvas")
	if e == nil || !e.UI.IsActive() {
		return
	}
	sz := e.UI.Layout().PixelSize()
	// Avoid unbounded backing textures on very large displays.
	size := sz.Scale(min(1, 2048/max(sz[0], sz[1])))
	size[0], size[1] = matrix.Round(size[0]), matrix.Round(size[1])
	if size[0] < 60 || size[1] < 60 {
		return
	}
	if v.size != size {
		v.size = size
		v.fit, v.dirty = true, true
	}
	if v.fit {
		v.fitAll()
	}
	win := v.w.Host.Window
	if pt, ok := e.UI.CursorPositionInBox(); ok {
		inside := e.UI.PaintContainsPoint(win.NavigationCenteredPosition())
		if v.drag == "" {
			if g, ok := win.Navigation.Take(v, inside); ok {
				if g.Scale != 1 {
					anchor := pt.Multiply(v.size)
					if g.Direct {
						anchor.SubtractAssign(g.Pan.Scale(v.size[0] / sz[0]))
					}
					v.zoomAt(anchor, g.Scale)
				}
				v.pan.AddAssign(g.Pan.Scale(v.size[0] / sz[0]))
				v.dirty = true
			}
		}
		if inside || v.drag != "" {
			if inside && !v.w.IsFocusedOnInput() {
				v.keys(&win.Keyboard)
			}
			v.pointer(pt.Multiply(v.size), &win.Mouse, &win.Keyboard)
			if win.Mouse.Moved() || v.dirty {
				h := v.hit(pt.Multiply(v.size))
				if h != v.hover {
					v.hover = h
					v.dirty = true
				}
			}
		} else if v.hover.id != "" {
			v.hover = graphHit{}
			v.dirty = true
		}
	}
	if v.dirty {
		v.draw()
		v.present()
		v.dirty = false
	}
}

func (v *graphView) keys(k *hid.Keyboard) {
	if k.KeyDown(hid.KeyboardKeyEscape) {
		v.drag = ""
		v.dirty = true
		return
	}
	if v.drag != "" {
		return
	}
	for _, p := range k.KeyPresses() {
		if p.HasCtrlOrMeta() {
			switch p.Key {
			case hid.KeyboardKeyA:
				v.selectIDs(v.model.Order)
				v.w.refresh()
			case hid.KeyboardKeyC:
				v.Copy()
			case hid.KeyboardKeyD:
				v.Duplicate()
			case hid.KeyboardKeyV:
				v.Paste()
			case hid.KeyboardKeyG:
				if p.Shift {
					v.Ungroup()
				} else {
					v.Group("Group")
				}
			default:
				continue
			}
			return
		}
		switch p.Key {
		case hid.KeyboardKeyF:
			v.Frame()
		case hid.KeyboardKeyHome:
			v.Select(outputID)
		case hid.KeyboardKeyDelete:
			v.Delete()
		case hid.KeyboardKeyBackspace:
			v.Up()
		case hid.KeyboardKeyEnter, hid.KeyboardKeyReturn:
			if n := v.model.Nodes[v.w.selected]; n != nil && n.Op == "call" {
				v.Enter(n.Ref)
			}
		default:
			continue
		}
		return
	}
}

func (v *graphView) hit(pt matrix.Vec2) graphHit {
	local := v.world(pt)
	radius := min(11, max(6, 8/v.zoom))
	for _, id := range slices.Backward(v.model.Order) {
		p := local.Subtract(v.position(id))
		if p[0] < -radius || p[0] > cardWidth+radius || p[1] < 0 || p[1] > v.height(id) {
			continue
		}
		if id != outputID && p.Distance(matrix.Vec2{cardWidth, pinStart}) <= radius {
			return graphHit{id, -1}
		}
		if p[0] <= radius {
			for i := range v.model.Pins[id] {
				hit := graphHit{id, i}
				if local.Distance(v.point(hit)) <= radius {
					return hit
				}
			}
		}
		if p[0] >= 0 && p[0] <= cardWidth {
			return graphHit{id, -2}
		}
	}
	return graphHit{}
}

func (v *graphView) pointer(pt matrix.Vec2, mouse *hid.Mouse, k *hid.Keyboard) {
	if v.drag == "" {
		if mouse.Scrolled() {
			v.zoomAt(pt, matrix.Pow(matrix.Float(1.15), matrix.Float(max(-4, min(4, mouse.ScrollY)))))
		}
		v.start, v.last = pt, pt
		if mouse.ButtonState(hid.MouseButtonRight) == hid.MousePress ||
			mouse.ButtonState(hid.MouseButtonMiddle) == hid.MousePress {
			v.drag = "pan"
		} else if mouse.Pressed(hid.MouseButtonLeft) {
			v.down(pt, k.HasShift() || k.HasCtrlOrMeta(), k.HasAlt())
			// Keep click actions (selection, navigation, disconnect), but never
			// apply the next frame's pointer position to a completed click.
			if mouse.Released(hid.MouseButtonLeft) {
				v.drag = ""
			}
		}
		return
	}
	if pt != v.last {
		if v.drag == "pan" {
			v.pan = v.pan.Add(pt.Subtract(v.last))
		}
		if v.drag == "map" {
			v.recenter(pt)
		}
		v.last = pt
		v.dirty = true
	}
	if mouse.Held(hid.MouseButtonLeft) || mouse.Held(hid.MouseButtonRight) || mouse.Held(hid.MouseButtonMiddle) {
		return
	}
	drag := v.drag
	v.drag = ""
	v.dirty = true
	switch drag {
	case "wire":
		hit := v.hit(pt)
		src, dst := v.grab, hit
		if src.pin >= 0 {
			src, dst = hit, v.grab
		}
		if src.pin == -1 && dst.pin >= 0 && dst.id != "" {
			v.connect(src.id, dst)
		}
	case "box":
		a, b := matrix.Vec2Min(v.start, pt), matrix.Vec2Max(v.start, pt)
		if pt.Distance(v.start) > 3 {
			for _, id := range v.model.Order {
				if id == outputID {
					continue
				}
				lo := v.screen(v.position(id))
				hi := lo.Add(matrix.Vec2{cardWidth, v.height(id)}.Scale(v.zoom))
				if lo[0] <= b[0] && hi[0] >= a[0] && lo[1] <= b[1] && hi[1] >= a[1] {
					v.selected[id] = true
					v.w.selected = id
				}
			}
		}
		v.w.refresh()
	case "move":
		if pt.Distance(v.start) <= 2 {
			return
		}
		v.edit(func(g *studio.Graph, s *studio.State) error {
			delta := pt.Subtract(v.start).Scale(1 / v.zoom)
			for id := range v.selected {
				if n := g.Nodes[id]; n != nil {
					n.Position = matrix.Vec2(n.Position).Add(delta)
				}
			}
			// Dropping a card onto an existing wire splices it into that edge.
			// Connect only if both ends accept the new node.
			if len(v.selected) == 1 && v.grab.id != "" {
				if h := v.hitWire(pt); h.id != "" && h.id != v.grab.id {
					src := g.Nodes[h.id].Args[h.pin]
					mid := v.grab.id
					if src != mid && g.Accepts(h.id, h.pin, g.Types[mid]) {
						for pin := range g.Pins[mid] {
							if g.Connect(src, mid, pin) == nil {
								fresh, err := studio.OpenGraph(&s.Doc, v.Scope())
								if err != nil {
									return err
								}
								return fresh.Connect(mid, h.id, h.pin)
							}
						}
					}
				}
			}
			return nil
		})
	case "route":
		v.setRoute(v.grab, pt, false)
	case "scrub":
		v.edit(func(g *studio.Graph, s *studio.State) error {
			n := g.Nodes[v.grab.id]
			if n != nil && len(n.Value) == 1 {
				n.Value[0] = v.scrub(n)
			}
			return nil
		})
	}
}

func (v *graphView) scrub(n *m.Node) matrix.Float {
	scale := matrix.Float(.01)
	if n.Type == m.Int {
		scale = .1
	}
	value := n.Value[0] + (v.last[0]-v.start[0])*scale
	if n.Type == m.Int {
		return matrix.Round(value)
	}
	return value
}

func (v *graphView) down(pt matrix.Vec2, multi, alt bool) {
	v.dirty = true
	if v.inMap(pt) {
		v.drag = "map"
		v.recenter(pt)
		return
	}
	h := v.hit(pt)
	v.grab = h
	if h.id == "" {
		for key, p := range v.routes {
			if v.screen(p).Distance(pt) <= 7 {
				if alt {
					v.setRoute(key, pt, true)
				} else {
					v.grab = key
					v.drag = "route"
				}
				return
			}
		}
		if alt {
			if wire := v.hitWire(pt); wire.id != "" {
				v.grab = wire
				v.drag = "route"
				return
			}
		}
		for _, f := range v.w.state.Frames {
			if f.Scope != v.Scope() {
				continue
			}
			lo, hi := v.bounds(f.Nodes)
			p := v.world(pt)
			if p[0] >= lo[0]-12 && p[0] <= hi[0]+12 && p[1] >= lo[1]-35 && p[1] <= lo[1]-10 {
				v.selectIDs(f.Nodes)
				v.drag = "move"
				v.w.refresh()
				return
			}
		}
		if !multi {
			v.selectIDs(nil)
		}
		if multi {
			v.drag = "box"
		} else {
			v.drag = "pan"
			v.w.refresh()
		}
		return
	}
	if h.pin != -2 {
		if h.pin >= 0 && alt {
			v.connect("", h)
			return
		}
		v.drag = "wire"
		return
	}
	if h.id == outputID {
		return
	}
	n := v.model.Nodes[h.id]
	if n.Op == "call" && v.lastClick == h.id && time.Since(v.clickAt) < 350*time.Millisecond {
		v.lastClick = ""
		v.Enter(n.Ref)
		return
	}
	v.lastClick, v.clickAt = h.id, time.Now()
	if multi && v.selected[h.id] {
		delete(v.selected, h.id)
		v.w.selected = ""
		for _, id := range v.model.Order {
			if v.selected[id] {
				v.w.selected = id
			}
		}
		v.w.refresh()
		return
	}
	if !multi && !v.selected[h.id] {
		v.selectIDs(nil)
	}
	v.selected[h.id] = true
	v.w.selected = h.id
	v.w.refresh()
	v.drag = "move"
	if n.Op == "const" && (n.Type == m.Float || n.Type == m.Int) && len(n.Value) == 1 && v.world(pt)[1]-n.Position[1] > 27 {
		v.drag = "scrub"
	}
}

func (v *graphView) connect(src string, h graphHit) {
	if v.edit(func(g *studio.Graph, s *studio.State) error {
		if err := g.Connect(src, h.id, h.pin); err != nil {
			return err
		}
		v.clearRoute(s, h)
		return nil
	}) && src != "" {
		v.w.status(v.w.messages().FormatLabel("editor.material.more.connected", "Connected {source} to {destination}", localization.Args{"source": src, "destination": h.id}))
	}
}

func (v *graphView) clearRoute(s *studio.State, h graphHit) {
	s.Routes = slices.DeleteFunc(s.Routes, func(r studio.GraphRoute) bool { return r.Scope == v.Scope() && r.Target == h.id && r.Pin == h.pin })
}
func (v *graphView) setRoute(h graphHit, pt matrix.Vec2, remove bool) {
	v.edit(func(g *studio.Graph, s *studio.State) error {
		v.clearRoute(s, h)
		if !remove {
			s.Routes = append(s.Routes, studio.GraphRoute{Scope: v.Scope(), Target: h.id, Pin: h.pin, Position: v.world(pt)})
		}
		return nil
	})
}
