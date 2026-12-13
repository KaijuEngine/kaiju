package jungle

import (
	"kaijuengine.com/engine/geometry"
	"kaijuengine.com/matrix"
)

// PathWindow is a conservative loading volume for a recorded benchmark.
// Extend each plane of the first pose to enclose the corresponding plane of
// every pose inside a sphere enclosing the far corners. Actual visibility
// and choice of detail within that window remain per-frame GPU decisions.
type PathWindow struct {
	eye                        matrix.Vec3
	frustum                    geometry.Frustum
	travel, scale, casterRange matrix.Float
}

func (c Camera) Window(casterRange matrix.Float) PathWindow {
	f := c.Frustum(0)
	p := c.projection()
	w := PathWindow{eye: c.Path[0].Eye, frustum: f, casterRange: casterRange, scale: matrix.Abs(p[5]) * matrix.Float(c.Height) * .5}
	far := c.Far * matrix.Sqrt(1+1/(p[0]*p[0])+1/(p[5]*p[5]))
	for i, pose := range c.Path {
		w.travel = max(w.travel, pose.Eye.Subtract(w.eye).Length())
		current := c.Frustum(i)
		for j, a := range f.Planes {
			b := current.Planes[j]
			diff := b.Normal.Subtract(a.Normal)
			w.frustum.Planes[j].Dot = max(w.frustum.Planes[j].Dot, b.Dot+diff.Dot(pose.Eye)+diff.Length()*far)
		}
	}
	// Include numerical slack for world-space float32 bounds and planes.
	for j := range f.Planes {
		w.frustum.Planes[j].Dot += .1
	}
	w.travel += .1
	return w
}

type InstanceTier struct {
	Models               []matrix.Mat4
	MinPixels, MaxPixels matrix.Float
	Triangles            int
	CastsShadow          bool
}

var tierMinPixels = [...]matrix.Float{0, 12, 40, 128, 420, 1000}

const tierCount = len(tierMinPixels)

// InstanceTiers returns the shared LOD bands for recorded and free cameras.
func InstanceTiers(m Mesh) [tierCount]InstanceTier {
	var tiers [tierCount]InstanceTier
	for i, triangles := range [tierCount]int{2, 12, 96, 1024, 10000, m.Triangles} {
		tiers[i].Triangles = triangles
		tiers[i].MinPixels = tierMinPixels[i]
		if i+1 < tierCount {
			tiers[i].MaxPixels = tierMinPixels[i+1]
		}
	}
	return tiers
}

// Tiers stages neighboring levels only where an object's projected radius
// can cross a threshold during the shot. All material sections use the same
// prototype bounds. Near casters are included outside the camera frustum.
func (w PathWindow) Tiers(m Mesh, models []matrix.Mat4) ([]InstanceTier, int) {
	tiers := InstanceTiers(m)
	bounds := geometry.AABBFromMinMax(m.Low, m.High)
	count := 0
	for _, world := range models {
		box := bounds.Transform(world)
		distance := box.Center.Subtract(w.eye).Length()
		radius := box.Extent.Length()
		casts := distance-radius-w.travel <= w.casterRange
		if !casts && !box.IntersectsFrustum(w.frustum) {
			continue
		}
		count++
		projected := radius * w.scale
		for i := range tiers {
			t := &tiers[i]
			if projected < t.MinPixels*(distance-w.travel) {
				break
			}
			if t.MaxPixels != 0 && projected >= t.MaxPixels*(distance+w.travel) {
				continue
			}
			t.Models = append(t.Models, world)
			t.CastsShadow = t.CastsShadow || casts
		}
	}
	return tiers[:], count
}
