package navigation

import (
	"fmt"
	"maps"
	"slices"

	"kaijuengine.com/matrix"
)

// WaterWalkways reclassifies covered water as walkable, at the physical surface height.
type WaterWalkways interface {
	SetWaterWalkway(id string, faces [][3]Position) error
	WaterWalkways() []string
}

func (w *StreamRuntime) SetWaterWalkway(id string, f [][3]Position) error {
	if m, ok := w.Runtime.(WaterWalkways); ok {
		return m.SetWaterWalkway(id, f)
	}
	return ErrUnavailable
}
func (w *StreamRuntime) WaterWalkways() []string {
	if m, ok := w.Runtime.(WaterWalkways); ok {
		return m.WaterWalkways()
	}
	return nil
}
func (w *WorldMesh) WaterWalkways() []string { return slices.Sorted(maps.Keys(w.walkways)) }
func validateWalkway(id string, faces [][3]Position) error {
	if id == "" || len(id) > 256 || len(faces) > 8192 {
		return fmt.Errorf("invalid walkable water patch")
	}
	for _, f := range faces {
		for _, v := range f {
			if !validPoint(v) {
				return fmt.Errorf("invalid water patch vertex")
			}
		}
	}
	return nil
}

func (w *WorldMesh) SetWaterWalkway(id string, faces [][3]Position) error {
	if err := validateWalkway(id, faces); err != nil {
		return err
	}
	old := w.walkways[id]
	if slices.Equal(old, faces) {
		return nil
	}
	w.metrics.Edits++
	w.captureHeader = nil
	mark := func(f [][3]Position, add bool) {
		if len(f) == 0 {
			return
		}
		b := bounds{f[0][0], f[0][0]}
		for _, tri := range f {
			for _, p := range tri {
				b.add(p)
			}
		}
		for _, g := range w.ordered {
			g.visitBounds(b, 0, func(l *layerState) {
				if add {
					if l.walkways == nil {
						l.walkways = map[string][][3]Position{}
					}
					l.walkways[id] = f
				} else {
					delete(l.walkways, id)
				}
				if !w.dirty[l] {
					w.dirty[l] = true
					w.pending = append(w.pending, layerWork{g, l})
				}
			})
		}
	}
	mark(old, false)
	if len(faces) == 0 {
		delete(w.walkways, id)
	} else {
		if w.walkways == nil {
			w.walkways = map[string][][3]Position{}
		}
		w.walkways[id] = slices.Clone(faces)
		mark(w.walkways[id], true)
	}
	return nil
}
func (l *layerState) paintWalkways(h, a []byte, p Profile) {
	origin := l.baked.Origin
	for _, id := range slices.Sorted(maps.Keys(l.walkways)) {
		for _, t := range l.walkways[id] {
			v, u := t[1].Subtract(t[0]), t[2].Subtract(t[0])
			den := v[0]*u[2] - v[2]*u[0]
			if matrix.Abs(den) < 1e-8 {
				continue
			}
			b := bounds{t[0], t[0]}
			for _, pt := range t[1:] {
				b.add(pt)
			}
			lo, hi := b.lo, b.hi
			for z := max(0, int((lo[2]-origin[2])/cellSize)-1); z <= min(width-1, int((hi[2]-origin[2])/cellSize)); z++ {
				for x := max(0, int((lo[0]-origin[0])/cellSize)-1); x <= min(width-1, int((hi[0]-origin[0])/cellSize)); x++ {
					i := x + z*width
					if a[i] != Walk && a[i] != Swim {
						continue
					}
					dx, dz := origin[0]+(float32(x)+.5)*cellSize-t[0][0], origin[2]+(float32(z)+.5)*cellSize-t[0][2]
					s, r := (dx*u[2]-dz*u[0])/den, (v[0]*dz-v[2]*dx)/den
					if s < -.0001 || r < -.0001 || s+r > 1.0001 {
						continue
					}
					y := t[0][1] + s*v[1] + r*u[1]
					dy := y - (origin[1] + float32(h[i])*cellHeight)
					if dy >= -2*cellHeight && dy <= .75*p.Height+2*cellHeight {
						a[i] = Walk
						h[i] = uint8(matrix.Clamp(matrix.Round((y-origin[1])/cellHeight), 0, 254))
					}
				}
			}
		}
	}
}
