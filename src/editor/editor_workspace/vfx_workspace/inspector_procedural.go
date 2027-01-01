package vfx_workspace

import (
	"fmt"
	"slices"
	"strconv"

	"kaijuengine.com/engine/effects"
	"kaijuengine.com/localization"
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
	w.refreshMotionHelp(m.Type)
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
		label := w.Host.Messages.Label("editor.vfx.inspector.pointXYZ", "Point XYZ")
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

// Several controls keep the same label but change units or meaning with the operation.
func (w *Workspace) refreshMotionHelp(kind string) {
	var strength string
	switch kind {
	case "drag":
		strength = w.Host.Messages.Label("editor.vfx.inspector.setsTheExponentialVelocityDecayRate", "Sets the exponential velocity decay rate per second. Higher values slow particles faster. Zero leaves velocity unchanged.")
	case "vortex":
		strength = w.Host.Messages.Label("editor.vfx.inspector.setsAngularSpeedAroundTheAxis", "Sets angular speed around the axis in radians per second. Negative values reverse rotation.")
		w.fx("Vortex").SetAttribute("title", w.Host.Messages.Label("editor.vfx.inspector.setsTheAxisThroughTheLayer", "Sets the axis through the layer origin that particles orbit. Reversing this direction reverses the spin."))
	case "oscillate":
		strength = w.Host.Messages.Label("editor.vfx.inspector.setsTheAmplitudeOfTheOscillation", "Sets the amplitude of the oscillation in world units, measured from the underlying path to either extreme.")
		w.fx("Vortex").SetAttribute("title", w.Host.Messages.Label("editor.vfx.inspector.setsTheDirectionParticlesMoveBack", "Sets the direction particles move back and forth along. Strength sets the distance."))
		w.fx("RateRow").SetAttribute("title", w.Host.Messages.Label("editor.vfx.inspector.setsTheNumberOfCompleteOscillations", "Sets the number of complete oscillations per second, up to 30."))
	case "turbulence", "curl":
		strength = w.Host.Messages.Label("editor.vfx.inspector.scalesTheAccelerationFromTheNoise", "Scales the acceleration from the noise field. Higher values bend particle paths more strongly.")
		w.fx("RateRow").SetAttribute("title", w.Host.Messages.Label("editor.vfx.inspector.setsNoiseCellsPerWorldUnit", "Sets noise cells per world unit. Higher values make the flow vary over shorter distances."))
	case "attract", "repel":
		strength = w.Host.Messages.Label("editor.vfx.inspector.setsAccelerationTowardTheCenterFor", "Sets acceleration toward the center for Attract or away from it for Repel, in units per second squared.")
		w.fx("ForceRadius").SetAttribute("title", w.Host.Messages.Label("editor.vfx.inspector.setsTheDistanceWhereAccelerationFalls", "Sets the distance where acceleration falls to zero. Zero radius applies full strength at every distance."))
	case "field":
		strength = w.Host.Messages.Label("editor.vfx.inspector.multipliesTheAccelerationSampledFromThe", "Multiplies the acceleration sampled from the vector field. A value of 1 uses the grid vectors at full strength.")
		w.fx("ForceRadius").SetAttribute("title", w.Host.Messages.Label("editor.vfx.inspector.setsHalfTheWidthOfThe", "Sets half the width of the cubic vector field. Particles outside the cube receive no acceleration from it."))
		w.fx("NodeLabel").Parent.Value().SetAttribute("title", w.Host.Messages.Label("editor.vfx.inspector.setsTheXYAndZ", "Sets the X, Y and Z acceleration vector at the displayed grid coordinates. Particles between nodes blend nearby vectors."))
	case "flock":
		strength = w.Host.Messages.Label("editor.vfx.inspector.limitsTheSteeringAccelerationUsedTo", "Limits the steering acceleration used to separate close particles, gather distant neighbors and align their velocities.")
		w.fx("ForceRadius").SetAttribute("title", w.Host.Messages.Label("editor.vfx.inspector.setsHowFarParticlesLookFor", "Sets how far particles look for neighbors. They separate within the nearest quarter of this radius and gather farther out."))
	case "spline":
		strength = w.Host.Messages.Label("editor.vfx.inspector.blendsVelocityTowardThePathPosition", "Blends velocity toward the path position for the particle's age. Zero keeps its velocity and 1 makes it follow the path exactly before other forces.")
		w.fx("NodeLabel").Parent.Value().SetAttribute("title", w.Host.Messages.Label("editor.vfx.inspector.setsAPointOnTheCurved", "Sets a point on the curved path relative to the layer origin. Particles follow the points in order over their lifetime."))
	case "morph":
		strength = w.Host.Messages.Label("editor.vfx.inspector.blendsVelocityTowardTheSpeedNeeded", "Blends velocity toward the speed needed to reach the assigned point by death. Zero keeps the current velocity and 1 fully redirects it.")
		w.fx("NodeLabel").Parent.Value().SetAttribute("title", w.Host.Messages.Label("editor.vfx.inspector.setsADestinationRelativeToThe", "Sets a destination relative to the layer origin. Each particle keeps one destination from this set for its lifetime."))
	}
	w.fx("Strength").Parent.Value().SetAttribute("title", strength)
}

func (s *inspectorState) resizeField(m *vfx.Motion, value string) error {
	side, err := strconv.Atoi(value)
	if err != nil {
		return localization.Errorf("enter a grid side from 2 to 16")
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
