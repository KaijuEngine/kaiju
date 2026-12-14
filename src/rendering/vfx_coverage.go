package rendering

import (
	"kaijuengine.com/engine/cameras"
	"kaijuengine.com/matrix"
)

// VFXDensity applies the same authored response to frame-time and coverage
// requests. TargetCoverage is measured in viewport areas, including overlaps.
type VFXDensity struct {
	Priority       string
	MinPercent     int
	TargetCoverage matrix.Float
}

// Percent splits the available range at its midpoint. A background/high
// pair with equal populations has the same candidate target as two normal
// layers before rounding. Both reach the floor at full load.
func (d *VFXDensity) Percent(request int) int {
	floor := max(1, d.MinPercent)
	request = max(floor, request)
	switch d.Priority {
	case "background":
		return max(floor, 2*request-100)
	case "high":
		return min(100, 2*request-floor)
	case "critical":
		return 100
	default:
		return request
	}
}

// Shared with adaptive resolution. scaleSquared maps one unit square to
// pixels for resolution selection or to viewport fractions for density.
type vfxProjection struct {
	eye, forward       matrix.Vec3
	scaleSquared, near matrix.Float
	ortho              bool
}

func (p *vfxProjection) area(pos matrix.Vec3, width, height matrix.Float) matrix.Float {
	a := width * height * p.scaleSquared
	if p.ortho {
		return a
	}
	depth := max(.001, p.near, pos.Subtract(p.eye).Dot(p.forward))
	return a / (depth * depth)
}

// A pool shares this projection, but leases can be at different depths.
// Camera-less captures and critical layers keep the pool request.
func (b *SpriteBatch) coverageProjection(camera any) vfxProjection {
	return b.Density.projection(camera)
}

func (d *VFXDensity) projection(camera any) vfxProjection {
	if d == nil || d.TargetCoverage <= 0 || d.Priority == "critical" {
		return vfxProjection{}
	}
	var c geometryCamera
	if snapshot, ok := camera.(*cameras.SnapshotCamera); ok {
		c = snapshot
	} else if cam, ok := camera.(geometryCamera); ok {
		c = cam
	} else {
		return vfxProjection{}
	}
	// NDC spans two units per axis. Divide projected area by four to
	// normalize to the full viewport independently of render resolution.
	m := c.Projection()
	return vfxProjection{eye: c.Position(), forward: c.Forward(), ortho: c.IsOrthographic(),
		near: matrix.Float(c.NearPlane()), scaleSquared: matrix.Abs(m[0]*m[5]) * .25}
}

// Estimate the capped population before density reduction. Never feed a
// previous view's selected count into the next view or mutate the stream.
func (b *SpriteBatch) coveragePercent(view *vfxProjection, sprites int) int {
	a, z := b.GPU.History()
	length := len(a) + len(z)
	if length == 0 {
		return 100
	}
	var area matrix.Float
	curve := &b.GPU.Plan.Curve
	count := min(64, sprites)
	for i := range count {
		key := &curve[(2*i+1)*len(curve)/(2*count)]
		idx := i * length / count
		var origin matrix.Vec3
		if idx < len(a) {
			origin = a[idx].Origin
		} else {
			origin = z[idx-len(a)].Origin
		}
		area += view.area(origin, key.Width, key.Height)
	}
	total := area * matrix.Float(sprites) / matrix.Float(count)
	d := b.Density
	if !(total > d.TargetCoverage) {
		return 100
	}
	return d.Percent(int(100 * (d.TargetCoverage / total)))
}
