// Package engine_entity_data_gameplay supplies editable XZ-plane gameplay data.
// A game chooses when to move its actors and how to respond to a sighting.
package engine_entity_data_gameplay

import (
	"cmp"
	"slices"

	"kaijuengine.com/engine"
	"kaijuengine.com/matrix"
)

// Patrol uses direct Waypoint children, in ascending Order.
//
//kaiju:component
type Patrol struct {
	Speed         float32 `default:"2" tip:"World units per second"`
	Wait          float32 `default:"0.56" tip:"Default seconds at each waypoint"`
	SightRange    float32 `default:"5.2" tip:"Maximum line of sight in world units"`
	SightAngle    float32 `clamp:"73.739795,0,360" tip:"Full field of view in degrees"`
	ContactRadius float32 `default:"0.62" tip:"Detect in all directions within this radius, subject to cover"`
}

// Waypoint is positioned with the Stage move gizmo.
//
//kaiju:component
type Waypoint struct {
	Order int     `tip:"Lower numbers come first"`
	Wait  float32 `default:"-1" tip:"Seconds at this point, negative to use patrol default"`
}

// Cover defines a solid, opaque rectangle in local XZ coordinates.
//
//kaiju:component
type Cover struct {
	Size   matrix.Vec2 `default:"1,1" tip:"Full width and depth before scaling"`
	Offset matrix.Vec2 `tip:"Center relative to the object's origin in local XZ"`
}

// Pickup provides a tag and world-space trigger radius for the game's rules.
//
//kaiju:component
type Pickup struct {
	Kind   string  `default:"ruby" tip:"Game-defined item type"`
	Radius float32 `default:"0.76" tip:"Pickup distance in world units"`
}

func init() {
	engine.RegisterEntityData(Patrol{})
	engine.RegisterEntityData(Waypoint{})
	engine.RegisterEntityData(Cover{})
	engine.RegisterEntityData(Pickup{})
}

// Legacy stage loaders call Init directly. Generated hooks have already
// attached the typed slot before calling Init.
func attach[T any](e *engine.Entity, value T) {
	if !engine.HasComponent[T](e) {
		engine.AddComponent(e, value)
	}
}

func (p Patrol) Init(e *engine.Entity, _ *engine.Host)   { attach(e, p) }
func (w Waypoint) Init(e *engine.Entity, _ *engine.Host) { attach(e, w) }
func (c Cover) Init(e *engine.Entity, _ *engine.Host)    { attach(e, c) }
func (p Pickup) Init(e *engine.Entity, _ *engine.Host)   { attach(e, p) }

type Stop struct {
	Position matrix.Vec2
	Wait     matrix.Float
	Order    int
}

// Route snapshots the path in world space. Call before moving the patrol,
// then reuse the snapshot as the actor traverses it.
func Route(e *engine.Entity) []Stop {
	p, ok := engine.GetComponent[Patrol](e)
	if !ok {
		return nil
	}
	stops := make([]Stop, 0, len(e.Children))
	for _, child := range e.Children {
		if w, ok := engine.GetComponent[Waypoint](child); ok {
			v := child.Transform.WorldPosition()
			wait := w.Wait
			if wait < 0 {
				wait = p.Wait
			}
			stops = append(stops, Stop{matrix.Vec2{v[0], v[2]}, max(0, wait), w.Order})
		}
	}
	slices.SortStableFunc(stops, func(a, b Stop) int { return cmp.Compare(a.Order, b.Order) })
	return stops
}

// Box is a snapshot of a cover footprint. The two normals support rotated
// and non-uniformly scaled objects, including a sheared parent hierarchy.
type Box struct {
	center  matrix.Vec2
	normals [2]matrix.Vec2
	half    matrix.Vec2
	corners [4]matrix.Vec2
}

func (c Cover) Box(t *matrix.Transform) Box {
	m := t.WorldMatrix()
	transform := func(x, z matrix.Float) matrix.Vec2 {
		v := m.TransformPoint(matrix.Vec3{c.Offset[0] + x, 0, c.Offset[1] + z})
		return matrix.Vec2{v[0], v[2]}
	}
	x, z := c.Size[0]/2, c.Size[1]/2
	b := Box{center: transform(0, 0), corners: [4]matrix.Vec2{transform(-x, -z), transform(x, -z), transform(x, z), transform(-x, z)}}
	for i := range 2 {
		edge := b.corners[i+1].Subtract(b.corners[i])
		if edge.Length() <= matrix.FloatSmallestNonzero {
			return Box{}
		}
		b.normals[i] = matrix.Vec2{-edge[1], edge[0]}.Normal()
		b.half[i] = matrix.Abs(matrix.Vec2Dot(b.normals[i], b.corners[i].Subtract(b.center)))
	}
	return b
}

func (b *Box) Corners() [4]matrix.Vec2 { return b.corners }

// Contains expands each face by padding world units. A point exactly on
// the boundary is free to slide along it.
func (b *Box) Contains(p matrix.Vec2, padding matrix.Float) bool {
	d := p.Subtract(b.center)
	for i, n := range b.normals {
		if b.half[i] <= 0 || matrix.Abs(matrix.Vec2Dot(n, d)) >= b.half[i]+padding {
			return false
		}
	}
	return true
}

// Clip returns the first point on the segment that hits cover, or the
// original endpoint when the segment is unobstructed.
func Clip(origin, end matrix.Vec2, walls []Box) (matrix.Vec2, bool) {
	ray := end.Subtract(origin)
	nearest := matrix.Float(1)
	hit := false
nextWall:
	for i := range walls {
		b := &walls[i]
		d := b.center.Subtract(origin)
		near, far := matrix.Float(0), nearest
		for j, n := range b.normals {
			offset, speed := matrix.Vec2Dot(n, d), matrix.Vec2Dot(n, ray)
			h := b.half[j]
			if h <= 0 {
				continue nextWall
			}
			if matrix.Abs(speed) < .000001 {
				if matrix.Abs(offset) > h {
					continue nextWall
				}
				continue
			}
			a, z := (offset-h)/speed, (offset+h)/speed
			near = max(near, min(a, z))
			far = min(far, max(a, z))
			if near > far {
				continue nextWall
			}
		}
		hit = true
		nearest = near
	}
	if !hit {
		return end, false
	}
	return origin.Add(ray.Scale(nearest)), true
}

// Sees applies the same segment clipping as Fan. Contact detection is
// omnidirectional, even behind the actor, but cannot see through cover.
func (p Patrol) Sees(origin, forward, target matrix.Vec2, walls []Box) bool {
	d := target.Subtract(origin)
	r := d.Length()
	if p.SightRange <= 0 || r > p.SightRange {
		return false
	}
	if r > max(0, p.ContactRadius) {
		threshold := matrix.Cos(matrix.Deg2Rad(matrix.Clamp(p.SightAngle, 0, 360) / 2))
		length := forward.Length()
		if p.SightAngle <= 0 || length == 0 || matrix.Vec2Dot(d, forward) < threshold*r*length {
			return false
		}
	}
	_, blocked := Clip(origin, target, walls)
	return !blocked
}

// Fan appends segments+1 clipped outer points in increasing yaw, suitable
// for a triangle fan from origin. The proximity radius is a separate circle.
func (p Patrol) Fan(dst []matrix.Vec2, origin, forward matrix.Vec2, walls []Box, segments int) []matrix.Vec2 {
	if segments < 1 || p.SightRange <= 0 || p.SightAngle <= 0 || forward.Length() == 0 {
		return dst
	}
	yaw := matrix.Atan2(forward[0], forward[1])
	angle := matrix.Deg2Rad(min(360, p.SightAngle))
	for i := 0; i <= segments; i++ {
		a := yaw + angle*(matrix.Float(i)/matrix.Float(segments)-.5)
		end := origin.Add(matrix.Vec2{matrix.Sin(a), matrix.Cos(a)}.Scale(p.SightRange))
		v, _ := Clip(origin, end, walls)
		dst = append(dst, v)
	}
	return dst
}
