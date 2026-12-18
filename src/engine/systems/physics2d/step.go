package physics2d

import "kaijuengine.com/matrix"

func (b *Body) record(c Contact) bool {
	for i, other := range b.contacts {
		if other.Other == c.Other && (c.Trigger || dot(other.Normal, c.Normal) > .999) {
			b.contacts[i] = c
			return false
		}
	}
	b.contacts = append(b.contacts, c)
	return true
}

func (w *World) solve() bool {
	adjusted := false
	for _, a := range w.bodies {
		if !a.Enabled || a.Kind == "static" || len(a.shapes) == 0 {
			continue
		}
		for _, b := range w.bodies {
			if a == b || !b.Enabled || a.Mask&b.Layer == 0 || b.Mask&a.Layer == 0 || len(b.shapes) == 0 {
				continue
			}
			// Dynamic bodies lead each pair. Kinematics can still enter triggers.
			if a.Kind == b.Kind && a.ID > b.ID || a.Kind == "kinematic" && (b.Kind == "dynamic" || !(a.Trigger || b.Trigger)) {
				continue
			}
			if !a.bounds.at(a.Position).overlaps(b.bounds.at(b.Position)) {
				continue
			}
			w.stats.Pairs++
			h, ok := collide(a, b)
			if !ok {
				continue
			}
			trigger := a.Trigger || b.Trigger
			if a.record(Contact{Other: b.ID, Point: h.point, Normal: h.normal, Trigger: trigger}) {
				if trigger {
					w.stats.Triggers++
				} else {
					w.stats.Contacts++
				}
			}
			b.record(Contact{Other: a.ID, Point: h.point, Normal: h.normal.Scale(-1), Trigger: trigger})
			if !trigger && resolve(a, b, h) {
				adjusted = true
			}
		}
	}
	return adjusted
}

// Step runs a single fixed tick. Subdivide fast travel up to a bounded
// budget. Contacts include transient crossings during this tick.
func (w *World) Step(dt matrix.Float) {
	if !finite(dt) || dt <= 0 {
		return
	}
	w.stats = Stats{Ticks: w.stats.Ticks + 1, Substeps: 1}
	gravity := w.Gravity()
	for _, b := range w.bodies {
		b.contacts = b.contacts[:0]
		if b.BeforeStep != nil {
			b.BeforeStep()
		}
		if !b.Enabled || b.Kind == "static" || len(b.shapes) == 0 {
			continue
		}
		size := b.bounds.hi.Subtract(b.bounds.lo)
		speed := b.Velocity.Length()
		if b.Kind == "dynamic" {
			speed += gravity.Length() * matrix.Abs(b.GravityScale) * dt
		}
		limit := max(.001, min(size[0], size[1])*.4)
		w.stats.Substeps = max(w.stats.Substeps, int(min(32, matrix.Ceil(speed*dt/limit))))
	}
	sub := dt / scalar(w.stats.Substeps)
	for range w.stats.Substeps {
		for _, b := range w.bodies {
			if !b.Enabled {
				continue
			}
			b.previous = b.Position
			if b.Kind == "dynamic" {
				b.Velocity.AddAssign(gravity.Scale(b.GravityScale * sub))
			}
			if b.Kind != "static" {
				b.Position.AddAssign(b.Velocity.Scale(sub))
			}
		}
		for range 4 {
			if !w.solve() {
				break
			}
		}
	}
	for _, b := range w.bodies {
		if b.Enabled && b.AfterStep != nil {
			b.AfterStep()
		}
	}
}
