package vfx

import (
	"math"
	"slices"

	"kaijuengine.com/localization"
	"kaijuengine.com/matrix"
)

// Motion operations run in list order before acceleration and wind.
// Drag uses an exponential decay rate in inverse seconds. Turbulence uses
// acceleration per axis, cells per world unit and a drift in cells per second.
// Vortex orbits the emitter axis at a signed angular speed in radians per second.
// Attract, repel and field use centers relative to the layer origin. Flock
// steers toward a bounded sample of neighbors. Oscillate uses amplitude
// and Hz. Curl uses the same units as turbulence. Spline and morph blend
// velocity toward layer-relative targets with strengths from zero to one.
type Motion struct {
	Type      string        `json:"type"`
	Strength  matrix.Float  `json:"strength"`
	Frequency matrix.Float  `json:"frequency,omitempty"`
	Speed     matrix.Float  `json:"speed,omitempty"`
	Seed      uint32        `json:"seed,omitempty"`
	Axis      matrix.Vec3   `json:"axis,omitzero"`
	Center    matrix.Vec3   `json:"center,omitzero"` // Relative to the layer in simulation coordinates.
	Radius    matrix.Float  `json:"radius,omitempty"`
	Points    []matrix.Vec3 `json:"points,omitempty"` // Spline controls, morph targets or vector grid.
}

const maxMotionOps = 16

// MaxMotionPoints bounds both the largest morph cloud and a 16³ grid.
const MaxMotionPoints = 4096

type motionKind uint8

const (
	drag motionKind = iota
	turbulence
	vortex
	attract
	repel
	oscillate
	curl
	spline
	morph
	field
	flock
)

type motionPlan struct {
	kind             motionKind
	gain             matrix.Float
	frequency, speed matrix.Float
	seed             uint32
	axis             matrix.Vec3
	inward           matrix.Float
	center           matrix.Vec3
	radius           matrix.Float
	points           []matrix.Vec3
	side             int
}

func compileMotion(ops []Motion) ([]motionPlan, error) {
	if len(ops) > maxMotionOps {
		return nil, localization.Errorf("motion exceeds %d operations", maxMotionOps)
	}
	plan := make([]motionPlan, len(ops))
	for i, op := range ops {
		p := &plan[i]
		if !finite(op.Strength) {
			return nil, localization.Errorf("motion[%d] needs finite strength", i)
		}
		if op.Type != "vortex" && op.Strength < 0 {
			return nil, localization.Errorf("motion[%d] %s needs nonnegative strength", i, op.Type)
		}
		noise := op.Type == "turbulence" || op.Type == "curl"
		if !noise && (op.Speed != 0 || op.Seed != 0) {
			return nil, localization.Errorf("motion[%d] speed and seed require turbulence or curl", i)
		}
		if !noise && op.Type != "oscillate" && op.Frequency != 0 {
			return nil, localization.Errorf("motion[%d] frequency requires turbulence, curl or oscillate", i)
		}
		if op.Type != "vortex" && op.Type != "oscillate" && op.Axis != (matrix.Vec3{}) {
			return nil, localization.Errorf("motion[%d] axis requires vortex or oscillate", i)
		}
		centered := op.Type == "attract" || op.Type == "repel" || op.Type == "field"
		if !centered && op.Center != (matrix.Vec3{}) {
			return nil, localization.Errorf("motion[%d] center requires attract, repel or field", i)
		}
		if !centered && op.Type != "flock" && op.Radius != 0 {
			return nil, localization.Errorf("motion[%d] radius requires attract, repel, field or flock", i)
		}
		if !validVector(op.Center) || !finite(op.Radius) || op.Radius < 0 {
			return nil, localization.Errorf("motion[%d] center and radius must be finite with nonnegative radius", i)
		}
		if op.Type != "field" && op.Type != "morph" && op.Type != "spline" && len(op.Points) > 0 {
			return nil, localization.Errorf("motion[%d] points require field, morph or spline", i)
		}
		if len(op.Points) > MaxMotionPoints {
			return nil, localization.Errorf("motion[%d] points exceeds %d entries", i, MaxMotionPoints)
		}
		for j, point := range op.Points {
			if !validVector(point) {
				return nil, localization.Errorf("motion[%d] points[%d] must be finite", i, j)
			}
		}
		p.center, p.radius = op.Center, op.Radius
		switch op.Type {
		case "drag":
			p.kind = drag
		case "turbulence", "curl":
			if !finite(op.Frequency) || op.Frequency <= 0 || !finite(op.Speed) {
				return nil, localization.Errorf("motion[%d] %s needs positive frequency and finite speed", i, op.Type)
			}
			p.kind = turbulence
			if op.Type == "curl" {
				p.kind = curl
			}
			p.frequency, p.speed, p.seed = op.Frequency, op.Speed, op.Seed
		case "attract", "repel":
			p.kind = attract
			if op.Type == "repel" {
				p.kind = repel
			}
		case "oscillate":
			length := op.Axis.Length()
			if !finite(length) || length <= 0 || !(op.Frequency > 0 && op.Frequency <= tickRate/2) {
				return nil, localization.Errorf("motion[%d] oscillate needs a nonzero axis and frequency in (0,30] Hz", i)
			}
			p.kind, p.axis = oscillate, op.Axis.Shrink(length)
			p.frequency = op.Frequency * (2 * math.Pi * Tick)
		case "spline":
			if len(op.Points) < 2 || len(op.Points) > MaxPathPoints || op.Strength > 1 {
				return nil, localization.Errorf("motion[%d] spline needs 2..%d points and strength in [0,1]", i, MaxPathPoints)
			}
			p.kind = spline
		case "morph":
			if len(op.Points) == 0 || op.Strength > 1 {
				return nil, localization.Errorf("motion[%d] morph needs at least one point and strength in [0,1]", i)
			}
			p.kind = morph
		case "field":
			p.kind, p.side = field, 2
			for p.side*p.side*p.side < len(op.Points) {
				p.side++
			}
			if p.side*p.side*p.side != len(op.Points) || op.Radius <= 0 {
				return nil, localization.Errorf("motion[%d] field needs a cubic grid of 2..16 points per side and positive radius", i)
			}
		case "flock":
			if op.Radius <= 0 {
				return nil, localization.Errorf("motion[%d] flock needs positive radius", i)
			}
			p.kind = flock
		case "vortex":
			length := op.Axis.Length()
			if !finite(length) || length <= 0 || op.Strength == 0 || matrix.Abs(op.Strength)*Tick > math.Pi {
				return nil, localization.Errorf("motion[%d] vortex needs a nonzero axis and a nonzero angular speed of at most half a turn per tick", i)
			}
			p.kind, p.axis = vortex, op.Axis.Shrink(length)
		default:
			return nil, localization.Errorf("motion[%d] unknown type %q", i, op.Type)
		}
		p.points = slices.Clone(op.Points)
		p.setStrength(op.Strength)
	}
	return plan, nil
}

func (p *motionPlan) setStrength(strength matrix.Float) {
	switch p.kind {
	case drag:
		p.gain = matrix.Pow(matrix.Float(math.E), -strength*Tick)
	case turbulence, curl, attract, field, flock:
		p.gain = strength * Tick
	case repel:
		p.gain = -strength * Tick
	case oscillate:
		// Difference of two sine offsets separated by one tick.
		p.gain = 2 * matrix.Sin(p.frequency*.5) * strength
	case spline, morph:
		p.gain = min(strength, 1)
	case vortex:
		angle := strength * Tick
		halfSin := matrix.Sin(angle * .5)
		p.gain = matrix.Sin(angle) * tickRate
		p.inward = 2 * halfSin * halfSin * tickRate
	}
}

func (sim *simulation) applyMotion(b *Sprite, age, duration matrix.Float) {
	l := sim.layer
	for i := range l.motion {
		p := &l.motion[i]
		switch p.kind {
		case drag:
			b.Velocity.ScaleAssign(p.gain)
		case turbulence:
			p.advect(b, sim.seconds, sim.stream.motionSeed)
		case curl:
			p.curlNoise(b, sim.seconds, sim.stream.motionSeed)
		case attract, repel:
			d := sim.center.Add(p.center).Subtract(b.Position)
			r := d.Length()
			if r > 0 && (p.radius == 0 || r < p.radius) {
				g := p.gain
				if p.radius > 0 {
					g *= 1 - r/p.radius
				}
				b.Velocity.AddAssign(d.Shrink(r).Scale(g))
			}
		case oscillate:
			// Add only this tick's displacement, leaving the velocity that
			// drives the particle's underlying trajectory unmodified.
			angle := (age-.5)*p.frequency + b.Phase*(2*math.Pi)
			b.Position.AddAssign(p.axis.Scale(p.gain * matrix.Cos(angle)))
		case spline:
			t := age / (matrix.Ceil(duration) - 1)
			next := sim.center.Add(p.splinePoint(t))
			b.Velocity = matrix.Vec3Lerp(b.Velocity, next.Subtract(b.Position).Scale(tickRate), p.gain)
		case morph:
			// Each particle keeps its own phase through swaps and compaction.
			// Re-aim at the target over the remaining live ticks.
			pt := p.points[int(b.Phase*matrix.Float(len(p.points)))]
			d := sim.center.Add(pt).Subtract(b.Position)
			b.Velocity = matrix.Vec3Lerp(b.Velocity, d.Scale(tickRate/(matrix.Ceil(duration)-age)), p.gain)
		case field:
			pos := b.Position.Subtract(sim.center).Subtract(p.center)
			b.Velocity.AddAssign(p.sampleField(pos).Scale(p.gain))
		case flock:
			sim.steer(b, p)
		case vortex:
			// Move along the chord of one tick's arc. Pure tangent velocity
			// would slowly expand the orbit with every integration step.
			d := b.Position.Subtract(sim.center)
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
	return matrix.Float(int32(noiseHash(h))) * (1.0 / (1 << 31))
}

func noiseHash(h uint32) uint32 {
	h ^= h >> 16
	h *= 0x7feb352d
	h ^= h >> 15
	h *= 0x846ca68b
	return h ^ (h >> 16)
}
