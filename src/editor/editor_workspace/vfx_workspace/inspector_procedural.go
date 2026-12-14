package vfx_workspace

import (
	"fmt"
	"slices"
	"strconv"

	"kaijuengine.com/engine/effects"
	"kaijuengine.com/matrix"
	"kaijuengine.com/vfx"
)

func (s *inspectorState) setSpawn(l *vfx.Layer, shape string) {
	s.point, s.face = 0, 0
	e := &l.Emission
	e.Shape, e.Path, e.Triangles = shape, nil, nil
	switch shape {
	case "surface":
		// One upward-facing face. The mesh picker replaces the entire set.
		e.Triangles = []matrix.Vec3{{-.5, 0, -.5}, {0, 0, .5}, {.5, 0, -.5}}
	case "box":
		if l.Radius == 0 {
			l.Radius = .5
		}
	default:
		e.NormalSpeed = 0
		if shape == "path" {
			e.Path = []matrix.Vec3{{-.5, 0, 0}, {.5, 0, 0}}
		}
	}
}

func (w *Workspace) bakeSurface(id string) {
	if id == "" {
		return
	}
	points, err := effects.BakeSurface(w.Host, id)
	if err != nil {
		w.fail(err)
		return
	}
	w.editLayer(func(l *vfx.Layer) {
		w.inspector.setSpawn(l, "surface")
		l.Emission.Triangles = points
	})
}

func (w *Workspace) refreshProcedural(l *vfx.Layer) {
	s := &w.inspector
	surface := l.Emission.Shape == "surface"
	w.fx("Surface").UI.SetVisibility(surface)
	w.fx("Launch").UI.SetVisibility(surface || l.Emission.Shape == "box")
	if surface {
		n := len(l.Emission.Triangles) / 3
		s.face = w.showPage("Face", s.face, n)
		w.fx("FaceIndex").UI.ToInput().SetTextWithoutEvent(strconv.Itoa(s.face + 1))
		buttons := w.fx("FaceCount").Parent.Value().Children
		buttons[3].UI.SetDisabled(n >= vfx.MaxSurfaceTriangles)
		buttons[4].UI.SetDisabled(n <= 1)
	}
	w.fx("MotionFields").UI.SetVisibility(len(l.Motion) > 0)
	if len(l.Motion) == 0 {
		return
	}
	m := &l.Motion[s.motion]
	noise := m.Type == "turbulence" || m.Type == "curl"
	field := m.Type == "field"
	center := m.Type == "attract" || m.Type == "repel" || field
	w.fx("Vortex").UI.SetVisibility(m.Type == "vortex" || m.Type == "oscillate")
	w.fx("Turbulence").UI.SetVisibility(noise)
	w.fx("RateRow").UI.SetVisibility(noise || m.Type == "oscillate")
	w.fx("ForceCenter").UI.SetVisibility(center)
	w.fx("ForceRadius").UI.SetVisibility(center || m.Type == "flock")
	w.fx("FieldRow").UI.SetVisibility(field)
	w.fx("Nodes").UI.SetVisibility(len(m.Points) > 0)
	if n := len(m.Points); n > 0 {
		s.node = w.showPage("Node", s.node, n)
		w.fx("NodeIndex").UI.ToInput().SetTextWithoutEvent(strconv.Itoa(s.node + 1))
		buttons := w.fx("NodeCount").Parent.Value().Children
		lo, hi := nodeLimits(m.Type)
		buttons[3].UI.SetDisabled(field || n >= hi)
		buttons[4].UI.SetDisabled(field || n <= lo)
		label := "Point XYZ"
		if field {
			side := 2
			for side*side*side < n {
				side++
			}
			w.fx("FieldSide").UI.ToInput().SetTextWithoutEvent(strconv.Itoa(side))
			label = fmt.Sprintf("[%d, %d, %d]", s.node%side, s.node/side%side, s.node/(side*side))
		}
		w.fx("NodeLabel").InnerLabel().SetText(label)
	}
}

func (s *inspectorState) resizeField(m *vfx.Motion, value string) error {
	side, err := strconv.Atoi(value)
	if err != nil {
		return fmt.Errorf("enter a grid side from 2 to 16")
	}
	grid, err := vfx.ResampleField(m.Points, side)
	if err == nil {
		m.Points = grid
		s.node = 0
	}
	return err
}

func nodeLimits(kind string) (int, int) {
	switch kind {
	case "spline":
		return 2, vfx.MaxPathPoints
	case "morph":
		return 1, vfx.MaxMotionPoints
	}
	return 0, 0
}

// Split an interior segment or extend the last one. A single morph
// target has no tangent yet, so give its new neighbor a unit offset.
func resizePoints(dst *[]matrix.Vec3, index *int, lo, hi int, add bool) {
	points, i := *dst, *index
	if hi == 0 || i < 0 || i >= len(points) {
		return
	}
	if !add {
		if len(points) > lo {
			*dst = slices.Delete(points, i, i+1)
		}
		return
	}
	if len(points) >= hi {
		return
	}
	next := points[i].Add(matrix.Vec3Right())
	if i+1 < len(points) {
		next = matrix.Vec3Lerp(points[i], points[i+1], .5)
	} else if i > 0 {
		next = points[i].Add(points[i].Subtract(points[i-1]))
	}
	*index = i + 1
	*dst = slices.Insert(points, *index, next)
}

func (s *inspectorState) resizeFaces(e *vfx.Emission, add bool) {
	p, i := e.Triangles, s.face*3
	if i < 0 || i+3 > len(p) {
		return
	}
	if !add {
		if len(p) > 3 {
			e.Triangles = slices.Delete(p, i, i+3)
		}
		return
	}
	if len(p) >= 3*vfx.MaxSurfaceTriangles {
		return
	}
	// Bisect the face without changing its coverage, weight or winding.
	mid := matrix.Vec3Lerp(p[i], p[i+1], .5)
	e.Triangles = slices.Insert(p, i+3, mid, p[i+1], p[i+2])
	e.Triangles[i+1] = mid
	s.face++
}
