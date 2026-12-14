package vfx

import (
	"fmt"
	"math"

	"kaijuengine.com/matrix"
)

// Motion operations run in list order before acceleration and wind.
// Drag uses an exponential decay rate in inverse seconds. Turbulence uses
// acceleration per axis, cells per world unit and a drift in cells per second.
// Vortex orbits the emitter axis at a signed angular speed in radians per second.
type Motion struct {
	Type      string       `json:"type"`
	Strength  matrix.Float `json:"strength"`
	Frequency matrix.Float `json:"frequency,omitempty"`
	Speed     matrix.Float `json:"speed,omitempty"`
	Seed      uint32       `json:"seed,omitempty"`
	Axis      matrix.Vec3  `json:"axis,omitzero"`
}

const maxMotionOps = 16

type motionKind uint8

const (
	drag motionKind = iota
	turbulence
	vortex
)

type motionPlan struct {
	kind             motionKind
	gain             matrix.Float
	frequency, speed matrix.Float
	seed             uint32
	axis             matrix.Vec3
	inward           matrix.Float
}

func compileMotion(ops []Motion) ([]motionPlan, error) {
	if len(ops) > maxMotionOps {
		return nil, fmt.Errorf("motion exceeds %d operations", maxMotionOps)
	}
	plan := make([]motionPlan, len(ops))
	for i, op := range ops {
		p := &plan[i]
		if !finite(op.Strength) {
			return nil, fmt.Errorf("motion[%d] needs finite strength", i)
		}
		if op.Type != "turbulence" && (op.Frequency != 0 || op.Speed != 0 || op.Seed != 0) {
			return nil, fmt.Errorf("motion[%d] frequency, speed and seed require turbulence", i)
		}
		if op.Type != "vortex" && op.Axis != (matrix.Vec3{}) {
			return nil, fmt.Errorf("motion[%d] axis requires vortex", i)
		}
		switch op.Type {
		case "drag":
			if op.Strength < 0 {
				return nil, fmt.Errorf("motion[%d] drag needs nonnegative strength", i)
			}
			p.kind = drag
		case "turbulence":
			if op.Strength < 0 || !finite(op.Frequency) || op.Frequency <= 0 || !finite(op.Speed) {
				return nil, fmt.Errorf("motion[%d] turbulence needs nonnegative strength, positive frequency and finite speed", i)
			}
			p.kind = turbulence
			p.frequency, p.speed, p.seed = op.Frequency, op.Speed, op.Seed
		case "vortex":
			length := op.Axis.Length()
			if !finite(length) || length <= 0 || op.Strength == 0 || matrix.Abs(op.Strength)*Tick > math.Pi {
				return nil, fmt.Errorf("motion[%d] vortex needs a nonzero axis and a nonzero angular speed of at most half a turn per tick", i)
			}
			p.kind, p.axis = vortex, op.Axis.Shrink(length)
		default:
			return nil, fmt.Errorf("motion[%d] unknown type %q", i, op.Type)
		}
		p.setStrength(op.Strength)
	}
	return plan, nil
}

func (p *motionPlan) setStrength(strength matrix.Float) {
	switch p.kind {
	case drag:
		p.gain = matrix.Pow(matrix.Float(math.E), -strength*Tick)
	case turbulence:
		p.gain = strength * Tick
	case vortex:
		angle := strength * Tick
		halfSin := matrix.Sin(angle * .5)
		p.gain = matrix.Sin(angle) * tickRate
		p.inward = 2 * halfSin * halfSin * tickRate
	}
}

func (l *layerPlan) applyMotion(b *Sprite, seconds matrix.Float, origin matrix.Vec3, seed uint32) {
	for i := range l.motion {
		p := &l.motion[i]
		switch p.kind {
		case drag:
			b.Velocity.ScaleAssign(p.gain)
		case turbulence:
			p.advect(b, seconds, seed)
		case vortex:
			// Move along the chord of one tick's arc. Pure tangent velocity
			// would slowly expand the orbit with every integration step.
			d := b.Position.Subtract(origin)
			tangent := p.axis.Cross(d)
			axial := p.axis.Dot(b.Velocity) + p.inward*p.axis.Dot(d)
			b.Velocity[0] = axial*p.axis[0] + p.gain*tangent[0] - p.inward*d[0]
			b.Velocity[1] = axial*p.axis[1] + p.gain*tangent[1] - p.inward*d[1]
			b.Velocity[2] = axial*p.axis[2] + p.gain*tangent[2] - p.inward*d[2]
		}
	}
}

// Each component depends only on the two perpendicular coordinates, giving
// a divergence-free field. Moving the lattice along an oblique unit vector
// makes neighboring particles follow the same gust regardless of birth time.
func (p *motionPlan) advect(b *Sprite, seconds matrix.Float, seed uint32) {
	t := seconds * p.speed
	x, u := noiseCell(b.Position[0]*p.frequency + .48*t)
	y, v := noiseCell(b.Position[1]*p.frequency - .80*t)
	z, w := noiseCell(b.Position[2]*p.frequency + .36*t)
	seed ^= p.seed
	b.Velocity[0] += p.gain * noisePlane(y, z, v, w, seed)
	b.Velocity[1] += p.gain * noisePlane(z, x, w, u, seed+0x9e3779b9)
	b.Velocity[2] += p.gain * noisePlane(x, y, u, v, seed+0x3c6ef372)
}

func noiseCell(x matrix.Float) (uint32, matrix.Float) {
	i := matrix.Floor(x)
	f := x - i
	return uint32(int64(i)), f * f * (3 - 2*f)
}

func noisePlane(x, y uint32, u, v matrix.Float, seed uint32) matrix.Float {
	const dx, dy = 0x8da6b343, 0xd8163841
	h := seed + x*dx + y*dy
	a, b := noiseValue(h), noiseValue(h+dx)
	c, d := noiseValue(h+dy), noiseValue(h+dy+dx)
	lo := a + (b-a)*u
	hi := c + (d-c)*u
	return lo + (hi-lo)*v
}

// Stateless lattice hash keeps samples independent of traversal order.
func noiseValue(h uint32) matrix.Float {
	h ^= h >> 16
	h *= 0x7feb352d
	h ^= h >> 15
	h *= 0x846ca68b
	h ^= h >> 16
	return matrix.Float(int32(h)) * (1.0 / (1 << 31))
}
