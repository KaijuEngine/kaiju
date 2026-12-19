package authoring

import (
	"context"
	"fmt"
	"math"
	"strings"

	"kaijuengine.com/engine/systems/animation"
	"kaijuengine.com/matrix"
)

func (a *animationAnalysis) evaluate(ctx context.Context, q animation.Check) AnimationCheckResult {
	r := AnimationCheckResult{Name: q.Name, Kind: q.Kind, Tolerance: q.Tolerance, Expected: q.Value, Time: q.Time}
	fail := func(msg string) AnimationCheckResult { r.Message = msg; return r }
	if q.Marker != "" {
		time, ok := a.markers[q.Marker]
		if !ok {
			return fail("missing marker " + q.Marker)
		}
		r.Time = time
	}
	if r.Time > a.report.Duration {
		return fail("time outside the clip")
	}
	op := "="
	switch q.Kind {
	case "loop", "velocity", "value", "min", "max":
		// Omitting the property checks the worst loop seam across every
		// enabled channel on this target. Scalar value checks require a channel.
		tracks := a.report.Tracks
		if q.Property != "" || q.Kind != "loop" && q.Kind != "velocity" {
			i, ok := a.tracks[analysisChannel{q.Target, q.Component, q.Property, q.Axis}]
			if !ok {
				return fail("no matching enabled channel")
			}
			tracks = a.report.Tracks[i : i+1]
		}
		found := false
		for _, tr := range tracks {
			if tr.Target != q.Target || q.Component != "" && q.Component != tr.Component || q.Axis != "" && q.Axis != tr.Axis {
				continue
			}
			found = true
			switch q.Kind {
			case "loop":
				r.Expected = 0
				r.Actual = max(r.Actual, tr.LoopGap)
			case "velocity":
				r.Expected = 0
				r.Actual = max(r.Actual, tr.VelocityGap)
			case "value":
				r.Actual = a.model.Plan().Sample(tr.Index, r.Time)
			case "min":
				r.Actual = tr.Min
				op = ">="
			case "max":
				r.Actual = tr.Max
				op = "<="
			}
		}
		if !found {
			return fail("no matching enabled channel")
		}
	case "cue", "order":
		var event, after *animation.Cue
		for i := range a.report.Cues {
			c := &a.report.Cues[i]
			if c.Target != q.Target || c.Component != q.Component {
				continue
			}
			if c.Event == q.Event && (event == nil || q.Kind == "cue" && math.Abs(c.Time-r.Time) < math.Abs(event.Time-r.Time)) {
				event = c
			}
			if c.Event == q.After && after == nil {
				after = c
			}
		}
		if event == nil {
			return fail("missing event " + q.Event)
		}
		r.Actual, r.Expected = event.Time, r.Time
		if q.Kind == "order" {
			if after == nil {
				return fail("missing predecessor " + q.After)
			}
			r.Expected = after.Time
			op = ">"
		}
		r.Time = event.Time
	case "point", "speed", "clearance":
		axis := 1
		if q.Axis != "" && q.Kind != "speed" && q.Obstacle == "" {
			if len(q.Axis) != 1 || !strings.Contains("xyz", q.Axis) {
				return fail("world axis must be x, y or z")
			}
			axis = strings.Index("xyz", q.Axis)
		}
		if q.Kind == "point" {
			f, err := a.doc.AnimationProbe(a.model, a.links, q.Target, q.Point)
			if err != nil {
				return fail(err.Error())
			}
			pt := f(r.Time)
			if pt.IsNaN() || pt.IsInf(0) {
				return fail("non-finite point")
			}
			r.Actual = float64(pt[axis])
			break
		}
		path := a.report.Path
		if q.Target != a.report.Target || q.Point != a.report.Point || len(path) == 0 {
			var err error
			path, err = a.path(ctx, analysisProbe{q.Target, q.Point})
			if err != nil {
				return fail(err.Error())
			}
		}
		if q.Kind == "speed" {
			op = "<="
			for _, pt := range path {
				if pt.Speed > r.Actual {
					r.Actual, r.Time = pt.Speed, pt.Time
				}
			}
			break
		}
		op = ">="
		var obstacle func(float64) matrix.Vec3MinMax
		if q.Obstacle != "" {
			var err error
			obstacle, err = a.obstacleBounds(q.Obstacle)
			if err != nil {
				return fail(err.Error())
			}
		}
		r.Actual = math.MaxFloat64
		for _, pt := range path {
			v := float64(pt.Position[axis])
			if obstacle != nil {
				b := obstacle(pt.Time)
				if b.Min.IsNaN() || b.Max.IsNaN() || b.Min.IsInf(0) || b.Max.IsInf(0) {
					return fail("non-finite obstacle bounds")
				}
				v = signedPointClearance(pt.Position, b)
			}
			if v < r.Actual {
				r.Actual, r.Time = v, pt.Time
			}
		}
	default:
		return fail("unknown check kind")
	}
	switch op {
	case ">=":
		r.Passed = r.Actual >= r.Expected-r.Tolerance
	case "<=":
		r.Passed = r.Actual <= r.Expected+r.Tolerance
	case ">":
		r.Passed = r.Actual > r.Expected-r.Tolerance
	default:
		r.Passed = math.Abs(r.Actual-r.Expected) <= r.Tolerance
	}
	r.Message = fmt.Sprintf("%s %.6g %s %.6g (tolerance %.4g)", q.Kind, r.Actual, op, r.Expected, r.Tolerance)
	switch q.Kind {
	case "point", "value", "speed", "clearance":
		r.Message += fmt.Sprintf(" at %.6g s", r.Time)
	}
	return r
}

// Signed point distance to a world-axis box. Negative means inside.
func signedPointClearance(p matrix.Vec3, b matrix.Vec3MinMax) float64 {
	outside, inside := 0., -math.MaxFloat64
	for i, v := range p {
		delta := max(float64(b.Min[i])-float64(v), float64(v)-float64(b.Max[i]))
		outside = math.Hypot(outside, max(0, delta))
		inside = max(inside, delta)
	}
	return outside + min(0, inside)
}

// Transform the eight corners of each local mesh box and union the world
// bounds at each sample. This stays conservative for rotated meshes and
// follows animated child transforms without resampling every vertex.
func (a *animationAnalysis) obstacleBounds(name string) (func(float64) matrix.Vec3MinMax, error) {
	id := a.links[animation.NormalizeTarget(name)]
	if id == "" {
		id = name
	}
	loc, err := a.doc.find(id)
	if err != nil {
		return nil, err
	}
	type item struct {
		bounds    matrix.Vec3MinMax
		transform func(float64) matrix.Mat4
	}
	var items []item
	var walk func(*entity) error
	walk = func(e *entity) error {
		if e.Mesh != "" {
			if (len(items)+1)*a.samples > 1<<20 {
				return fmt.Errorf("reduce samples or choose a smaller obstacle subtree")
			}
			b, err := a.fitter.meshBounds(e, false, nil)
			if err != nil {
				return err
			}
			f, err := a.doc.animationMatrixFor(a.model, a.links, e.Id)
			if err != nil {
				return err
			}
			items = append(items, item{b, f})
		}
		for i := range e.Children {
			if err := walk(&e.Children[i]); err != nil {
				return err
			}
		}
		return nil
	}
	if err = walk(loc.get()); err != nil {
		return nil, err
	}
	if len(items) == 0 {
		return nil, fmt.Errorf("obstacle %q has no mesh", name)
	}
	return func(t float64) matrix.Vec3MinMax {
		b := matrix.NewVec3MinMax()
		for _, node := range items {
			m := node.transform(t)
			for mask := range 8 {
				v := node.bounds.Min
				for j := range 3 {
					if mask&(1<<j) != 0 {
						v[j] = node.bounds.Max[j]
					}
				}
				p := m.TransformPoint(v)
				b.Min = matrix.Vec3Min(b.Min, p)
				b.Max = matrix.Vec3Max(b.Max, p)
			}
		}
		return b
	}, nil
}
