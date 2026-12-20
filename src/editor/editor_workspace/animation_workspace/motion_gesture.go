package animation_workspace

import (
	"fmt"
	"math"

	"kaijuengine.com/editor/editor_controls"
	"kaijuengine.com/engine/cameras"
	"kaijuengine.com/matrix"
	"kaijuengine.com/platform/hid"
)

type motionDrag struct {
	active, moved, release bool
	at                     float64
	start                  matrix.Vec2
	right, up, delta       matrix.Vec3
}

type motionFrame struct {
	size, cursor     matrix.Vec2
	view, projection matrix.Mat4
}

func (f motionFrame) project(world matrix.Vec3) (matrix.Vec2, bool) {
	p, ok := matrix.Mat4ToScreenSpace(world, f.view, f.projection, matrix.Vec4{0, 0, f.size[0], f.size[1]})
	if !ok || p.IsNaN() || p.IsInf(0) {
		return matrix.Vec2{}, false
	}
	if f.projection[matrix.Mat4x1y1] < 0 {
		p[1] = f.size[1] - p[1]
	}
	return matrix.Vec2{p[0], p[1]}, true
}

// Translate in the camera plane at the picked point's depth. An offset on
// a rotating or scaled object can be much closer to the camera than its
// origin, so using the pivot's depth would make a grab slide off the cursor.
func (f motionFrame) beginDrag(cam cameras.Camera, world matrix.Vec3, at float64) motionDrag {
	depth := matrix.Float(1)
	if !cam.IsOrthographic() {
		depth = -matrix.Mat4MultiplyVec4(f.view, world.AsVec4()).Z()
	}
	dx := 2 * depth / (f.size.X() * matrix.Abs(f.projection[matrix.Mat4x0y0]))
	dy := 2 * depth / (f.size.Y() * matrix.Abs(f.projection[matrix.Mat4x1y1]))
	if !(dx > 0 && dy > 0 && dx < matrix.FloatMax && dy < matrix.FloatMax) {
		return motionDrag{}
	}
	return motionDrag{active: true, at: at, start: f.cursor, right: cam.Right().Scale(dx), up: cam.Up().Scale(dy)}
}

type motionPick struct {
	hit      bool
	at       float64
	position matrix.Vec2
	rank     int
	distance matrix.Float
}

// Favor keyed handles. Where several poses coincide, clicking again cycles
// past the current pose in chronological order.
func (p *motionPick) consider(f motionFrame, pos matrix.Vec2, at, current float64, rank int, radius matrix.Float) {
	d := f.cursor.Subtract(pos).Length()
	if d > radius {
		return
	}
	if p.hit {
		if rank < p.rank || rank == p.rank && d > p.distance+.01 {
			return
		}
		if rank == p.rank && matrix.Abs(d-p.distance) <= .01 {
			if (at > current) == (p.at > current) {
				if at >= p.at {
					return
				}
			} else if at <= current {
				return
			}
		}
	}
	*p = motionPick{true, at, pos, rank, d}
}

func (m *motionView) drawPath(f motionFrame, now float64, pick *motionPick, scale matrix.Float) {
	var previous matrix.Vec2
	valid := false
	for _, s := range m.arc.samples {
		p, ok := f.project(s.world)
		if valid && ok {
			heat := s.speed / max(m.arc.peak, .0001)
			color := matrix.Color{float32(.16 + .84*heat), float32(.86 - .22*heat), float32(1 - .76*heat), .93}
			m.overlay.Line(previous, p, 2.25*scale, color)
		}
		previous, valid = p, ok
		if !ok || !s.tick || s.key {
			continue
		}
		m.overlay.Disc(p, 2.25*scale, matrix.Color{.88, .99, 1, .93})
		pick.consider(f, p, s.at, now, 1, 6*scale)
	}
	for _, s := range m.arc.samples {
		if !s.key {
			continue
		}
		p, ok := f.project(s.world)
		if !ok {
			continue
		}
		m.overlay.Disc(p, 6*scale, matrix.Color{.05, .08, .14, .97})
		m.overlay.Disc(p, 4*scale, matrix.Color{.45, .98, .98, 1})
		pick.consider(f, p, s.at, now, 2, 9*scale)
	}
}

func (m *motionView) drawGhosts(f motionFrame, now float64, pick *motionPick, scale matrix.Float) {
	for i, t := range m.arc.neighbors(now) {
		skin := m.skins[i]
		if !m.ghosts || t < 0 {
			if skin != nil {
				skin.Deactivate()
			}
			continue
		}
		world := m.sample(t)
		if skin != nil {
			if skin.Model() != world {
				skin.SetModel(world)
				skin.MarkDataChanged()
			}
			skin.Activate()
		}
		p, ok := f.project(world.TransformPoint(m.point))
		if !ok {
			continue
		}
		color := ghostColors[i]
		color[3] = 1
		m.overlay.Disc(p, 6.5*scale, color)
		m.overlay.Disc(p, 3.5*scale, matrix.Color{.04, .06, .08, 1})
		if origin, ok := f.project(world.ExtractPosition()); ok {
			m.overlay.Line(origin, p, 1.25*scale, color)
		}
		pick.consider(f, p, t, now, 3, 11*scale)
	}
}

func (w *Workspace) drawMotion(active bool) bool {
	m := &w.preview.motion
	v := w.ed.StageView()
	cam := v.Camera().Camera()
	win := w.Host.Window
	cursor := &win.Cursor
	f := motionFrame{v.ViewportSize(), v.ViewportCursorPosition(editor_controls.EditorCameraMode3d, cursor), cam.View(), cam.Projection()}
	scale := w.Host.UIScale()
	m.overlay.Begin(f.size)
	defer m.overlay.End()
	var pick motionPick
	if m.path {
		m.drawPath(f, w.time, &pick, matrix.Float(scale))
	}
	m.drawGhosts(f, w.time, &pick, matrix.Float(scale))
	here := m.sample(w.time).TransformPoint(m.point)
	current, visible := f.project(here)
	if visible && m.path {
		if center, ok := f.project(m.sample(w.time).ExtractPosition()); ok {
			m.overlay.Line(center, current, matrix.Float(1.4*scale), matrix.Color{1, 1, 1, .58})
		}
		m.overlay.Disc(current, matrix.Float(3.3*scale), matrix.ColorWhite())
	}
	d := &m.drag
	if !d.active {
		if !active || !pick.hit || w.playing {
			return false
		}
		// Preserve the regular gizmo at the pivot. Shift lets the user
		// select another time that projects onto the exact same pixel.
		origin, ok := f.project(m.sample(w.time).ExtractPosition())
		if ok && origin.Subtract(f.cursor).Length() < 11*matrix.Float(scale) && !win.Keyboard.HasShift() {
			return false
		}
		if pick.rank == 1 {
			pick.at = w.snapTime(pick.at)
		}
		m.overlay.Label(pick.position.Add(matrix.Vec2{matrix.Float(12 * scale), matrix.Float(20 * scale)}), fmt.Sprintf("%.4g s   ·   %.3g u/s", pick.at, m.speed(pick.at, w.model.Clip().Duration, w.model.Clip().FPS)), matrix.ColorWhite())
		if !cursor.Pressed() {
			return false
		}
		*d = f.beginDrag(cam, m.sample(pick.at).TransformPoint(m.point), pick.at)
		if !d.active {
			return false
		}
		w.seek(pick.at)
	}
	if win.Keyboard.KeyDown(hid.KeyboardKeyEscape) || w.playing || w.time != d.at || (!cursor.Held() && !cursor.Pressed() && !cursor.Released()) {
		*d = motionDrag{}
		return true
	}
	delta := f.cursor.Subtract(d.start)
	d.moved = d.moved || delta.Length() >= 3*matrix.Float(scale)
	d.release = cursor.Released()
	if d.moved {
		d.delta = d.right.Scale(delta.X()).Add(d.up.Scale(delta.Y()))
		if p, ok := f.project(m.sample(d.at).TransformPoint(m.point).Add(d.delta)); ok {
			m.overlay.Line(d.start, p, matrix.Float(1.25*scale), matrix.ColorWhite())
			m.overlay.Disc(p, matrix.Float(5*scale), matrix.ColorWhite())
		}
	}
	return true
}

func (w *Workspace) applyMotionDrag(target Target, tr *matrix.Transform) {
	d := &w.preview.motion.drag
	if !d.active {
		return
	}
	if d.release {
		defer func() { *d = motionDrag{} }()
	}
	if !d.moved {
		return
	}
	start := local(tr)
	tr.SetWorldPosition(tr.WorldPosition().Add(d.delta))
	end := local(tr)
	if end.p.IsInf(0) || end.p.IsNaN() {
		start.set(tr)
		*d = motionDrag{}
		w.message("Cannot move this point through a singular parent transform")
		return
	}
	if d.release && math.Abs(w.time-d.at) < 1e-9 {
		w.commitPose(target, start, end, true)
	}
}
