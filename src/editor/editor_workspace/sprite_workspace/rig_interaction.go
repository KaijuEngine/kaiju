package sprite_workspace

import (
	"fmt"

	v "kaijuengine.com/engine/systems/visual2d"
	"kaijuengine.com/matrix"
	"kaijuengine.com/platform/hid"
)

func (s *rigEditor) preview() bool { return s.page == "rigMotion" || s.page == "rigPoses" }
func (w *Workspace) rigSample(r *v.Rig) v.RigSample {
	if r != nil && w.mode == "rig" && w.rig.preview() && !w.rig.bind {
		// SpriteEditor snapshots are immutable. Build the lookup tables once
		// per revision, including after undo or a source artwork refresh.
		s := &w.rig
		if s.source != r {
			evaluator, err := r.Prepare()
			if err != nil {
				w.report(err)
				return v.RigSample{}
			}
			s.source, s.evaluator = r, evaluator
		}
		sample, err := s.evaluator.Sample(s.options(r))
		w.report(err)
		return sample
	}
	return v.RigSample{}
}
func (w *Workspace) updateRig(dt float64, p matrix.Vec2, inside bool) {
	s, c := &w.rig, &w.view
	m, k := &w.Host.Window.Mouse, &w.Host.Window.Keyboard
	if k.KeyDown(hid.KeyboardKeyEscape) && !w.IsFocusedOnInput() {
		w.stopRigEdit()
		w.refreshRig()
		w.status("Cancelled.")
	}
	if s.playing && w.doc.Rig != nil && s.clip < len(w.doc.Rig.Clips) {
		clip := w.doc.Rig.Clips[s.clip]
		s.time += dt
		if s.time >= clip.Duration {
			if clip.Loop {
				s.time = matrix.Mod(s.time, clip.Duration)
			} else {
				s.playing = false
				s.time = clip.Duration
				w.refreshRig()
			}
		}
		if s.playing {
			w.text("rigChannelsInfo", fmt.Sprintf("Playing %.3f s", s.time))
		}
		c.dirty = true
	}
	if c.drag != "" {
		if c.drag == "pan" {
			c.origin = c.origin.Add(p.Subtract(c.last))
		} else if s.stroke != nil && c.last != p {
			w.rigDrag(c.point(c.last), c.point(p))
		}
		c.last = p
		c.dirty = true
		if !m.Held(hid.MouseButtonLeft) && !m.Held(hid.MouseButtonMiddle) {
			if s.stroke != nil {
				err := w.model.Edit(*s.stroke)
				s.stroke = nil
				w.refresh()
				w.report(err)
			}
			c.drag = ""
		}
	} else if inside {
		switch {
		case m.Scrolled():
			c.zoomAt(p, c.scale*matrix.Pow(1.25, matrix.Clamp(m.ScrollY, -4, 4)))
		case m.Pressed(hid.MouseButtonMiddle):
			c.drag = "pan"
			c.last = p
		case m.Pressed(hid.MouseButtonLeft):
			w.rigPress(p)
			c.last = p
			c.dirty = true
		}
	}
	if c.dirty {
		c.dirty = false
		w.paint()
	}
}

func rigPositions(m *v.RigMesh, sample v.RigSample) []matrix.Vec2 {
	if points := sample.Meshes[m.ID]; len(points) == len(m.Vertices) {
		return points
	}
	return m.Vertices
}

func (w *Workspace) rigPress(p matrix.Vec2) {
	s, c, r := &w.rig, &w.view, w.doc.Rig
	if r == nil {
		return
	}
	m := w.rigMesh(&w.doc)
	drag := ""
	nearest := 10 * w.Host.Window.UIScale()
	sample := w.rigSample(r)
	if w.mode == "rig" && s.page == "rigBones" {
		for i, b := range r.Bones {
			for j, q := range []matrix.Vec2{b.Pivot, b.End} {
				if d := c.screen(q).Distance(p); d < nearest || d == nearest && i == s.bone {
					nearest = d
					s.bone = i
					drag = []string{"pivot", "end"}[j]
				}
			}
		}
		for i, a := range r.Attachments {
			if d := c.screen(a.Position).Distance(p); d <= nearest {
				nearest = d
				s.mount = i
				drag = "mount"
			}
		}
	} else if m != nil {
		if s.painting && len(r.Bones) > 0 {
			i := rigInput{get: w.input}
			strength, radius, err := i.brush()
			if err != nil {
				w.report(err)
				return
			}
			s.strength, s.radius = strength, radius
			drag = "paint"
		} else {
			found := -1
			for i, v := range rigPositions(m, sample) {
				if d := p.Distance(c.screen(m.Origin.Add(v))); d < nearest {
					found = i
					nearest = d
				}
			}
			if found < 0 {
				return
			}
			if s.pick > 0 {
				w.field([]string{"rigA", "rigB", "rigC"}[s.pick-1], found+1)
				s.pick++
				if s.pick == 4 {
					s.pick = 0
					w.active("rigPick", false)
					w.status("Choose Add or Replace to apply this triangle.")
				}
				return
			}
			s.playing = false
			s.vertex = found
			if w.mode == "geometry" {
				drag = "vertex"
			}
		}
	}
	w.refreshRig()
	if drag == "" {
		return
	}
	d := w.model.Document()
	s.stroke = &d
	c.drag = drag
	if drag == "paint" {
		w.rigDrag(c.point(p), c.point(p))
	}
}

func (w *Workspace) rigDrag(from, to matrix.Vec2) {
	s := &w.rig
	r := s.stroke.Rig
	switch w.view.drag {
	case "pivot":
		r.Bones[s.bone].Pivot = r.Bones[s.bone].Pivot.Add(to.Subtract(from))
	case "end":
		r.Bones[s.bone].End = r.Bones[s.bone].End.Add(to.Subtract(from))
	case "mount":
		r.Attachments[s.mount].Position = r.Attachments[s.mount].Position.Add(to.Subtract(from))
	case "vertex":
		m := w.rigMesh(s.stroke)
		m.Vertices[s.vertex] = m.Vertices[s.vertex].Add(to.Subtract(from))
	case "paint":
		m := w.rigMesh(s.stroke)
		w.report(paintWeights(m, r.Bones[s.bone].ID, from, to, s.strength, s.radius))
	}
}

// Test distance to the stroke segment, so low frame rates cannot leave gaps.
func paintWeights(m *v.RigMesh, bone string, a, b matrix.Vec2, strength, radius matrix.Float) error {
	delta := b.Subtract(a)
	length := matrix.Vec2Dot(delta, delta)
	for i, v := range m.Vertices {
		p := v.Add(m.Origin).Subtract(a)
		if length > 0 {
			p = p.Subtract(delta.Scale(matrix.Clamp(matrix.Vec2Dot(p, delta)/length, 0, 1)))
		}
		if matrix.Vec2Dot(p, p) <= radius*radius {
			if err := m.Paint(i, bone, strength); err != nil {
				return err
			}
		}
	}
	return nil
}
