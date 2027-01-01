package vfx

import (
	"kaijuengine.com/localization"
	"kaijuengine.com/matrix"
)

// ResampleField returns an independent cubic grid with side points per
// dimension. The old and new grids include both boundaries of the volume.
// This is an authoring operation, separate from allocation-free playback.
func ResampleField(points []matrix.Vec3, side int) ([]matrix.Vec3, error) {
	if side < 2 || side > 16 {
		return nil, localization.Errorf("field side must be in [2,16]")
	}
	ops, err := compileMotion([]Motion{{Type: "field", Radius: 1, Points: points}})
	if err != nil {
		return nil, err
	}
	p := &ops[0]
	if side == p.side {
		return p.points, nil
	}
	coord := func(i int) matrix.Float {
		return 2*matrix.Float(i)/matrix.Float(side-1) - 1
	}
	result := make([]matrix.Vec3, side*side*side)
	for i := range result {
		result[i] = p.sampleField(matrix.Vec3{coord(i % side), coord(i / side % side), coord(i / (side * side))})
	}
	return result, nil
}

// Catmull-Rom passes through each authored point. Extrapolate the two
// endpoint tangents so a two-point path moves at constant speed.
func (p *motionPlan) splinePoint(t matrix.Float) matrix.Vec3 {
	last := len(p.points) - 1
	x := t * matrix.Float(last)
	i := min(int(x), last-1)
	u := x - matrix.Float(i)
	a, b := p.points[i], p.points[i+1]
	d := b.Subtract(a)
	m0, m1 := d, d
	if i > 0 {
		m0 = b.Subtract(p.points[i-1]).Scale(.5)
	}
	if i+1 < last {
		m1 = p.points[i+2].Subtract(a).Scale(.5)
	}
	return a.Add(d.Scale(u * u * (3 - 2*u))).Add(m0.Scale(u * (1 - u) * (1 - u))).Subtract(m1.Scale(u * u * (1 - u)))
}

// Trilinear acceleration samples, X varying fastest, over [-radius,+radius]³.
// Do not extrapolate past the volume or read beyond the last grid plane.
func (p *motionPlan) sampleField(position matrix.Vec3) matrix.Vec3 {
	base, stride := 0, 1
	var f matrix.Vec3
	for i, x := range position {
		if !(matrix.Abs(x) <= p.radius) {
			return matrix.Vec3{}
		}
		u := (x/p.radius + 1) * (.5 * matrix.Float(p.side-1))
		cell := min(int(u), p.side-2)
		f[i] = u - matrix.Float(cell)
		base += stride * cell
		stride *= p.side
	}
	slice := func(j int) matrix.Vec3 {
		a := matrix.Vec3Lerp(p.points[j], p.points[j+1], f[0])
		j += p.side
		b := matrix.Vec3Lerp(p.points[j], p.points[j+1], f[0])
		return matrix.Vec3Lerp(a, b, f[1])
	}
	return matrix.Vec3Lerp(slice(base), slice(base+p.side*p.side), f[2])
}

// Differentiate the smoothstep weights of a scalar lattice potential in
// cell space. This keeps the force scale independent of frequency.
func noiseGradient(x, y matrix.Float, seed uint32) (matrix.Float, matrix.Float) {
	const dx, dy = 0x8da6b343, 0xd8163841
	i, j := matrix.Floor(x), matrix.Floor(y)
	u, v := x-i, y-j
	h := seed + uint32(int64(i))*dx + uint32(int64(j))*dy
	a, b := noiseValue(h), noiseValue(h+dx)
	c, d := noiseValue(h+dy), noiseValue(h+dy+dx)
	du := 6 * u * (1 - u) * matrix.Lerp(b-a, d-c, v*v*(3-2*v))
	dv := 6 * v * (1 - v) * matrix.Lerp(c-a, d-b, u*u*(3-2*u))
	return du, dv
}

// Curl of A=(f(y,z),g(z,x),h(x,y)). The mixed partials cancel in the
// divergence, producing eddies without artificial sinks or sources.
func (p *motionPlan) curlNoise(b *Sprite, seconds matrix.Float, seed uint32) {
	t := seconds * p.speed
	x := b.Position[0]*p.frequency + .48*t
	y := b.Position[1]*p.frequency - .80*t
	z := b.Position[2]*p.frequency + .36*t
	seed ^= p.seed
	fy, fz := noiseGradient(y, z, seed)
	gz, gx := noiseGradient(z, x, seed+0x9e3779b9)
	hx, hy := noiseGradient(x, y, seed+0x3c6ef372)
	b.Velocity.AddAssign(matrix.Vec3{hy - gz, fz - hx, gx - fy}.Scale(p.gain))
}

type flockSample struct {
	pos, velocity matrix.Vec3
}

func (sim *simulation) prepareMotion(s *stream, l *layerPlan, origin matrix.Vec3) {
	sim.stream, sim.layer = s, l
	if len(l.motion) == 0 {
		return
	}
	sim.center = origin.Add(l.offset)
	sim.seconds = matrix.Float(s.tickIndex%(1<<23)) * Tick
	for i := range l.motion {
		if l.motion[i].kind == flock {
			sim.sampleFlock(s)
			break
		}
	}
}

// Read only a frozen pre-step snapshot in workers. Small flocks see all
// neighbors. Larger flocks share a rotating, stratified sample, bounding
// work to 32 distance checks per particle even with coincident positions.
func (sim *simulation) sampleFlock(s *stream) {
	sim.neighborCount = 0
	n := len(s.life)
	k := min(n, len(sim.neighbors))
	if k == 0 {
		return
	}
	offset := int(s.tickIndex % uint64(n))
	for j := range k {
		i := (j*n/k + offset) % n
		lt := s.life[i]
		if matrix.Float(uint32(s.tickIndex)-lt.born) >= lt.duration {
			continue
		}
		b := &s.sprites[i]
		sim.neighbors[sim.neighborCount] = flockSample{b.Position, b.Velocity}
		sim.neighborCount++
	}
}

func (sim *simulation) steer(b *Sprite, p *motionPlan) {
	var force matrix.Vec3
	count := 0
	for i := range sim.neighborCount {
		other := &sim.neighbors[i]
		d := other.pos.Subtract(b.Position)
		r2 := d.LengthSquared()
		if r2 == 0 || r2 >= p.radius*p.radius {
			continue
		}
		r := matrix.Sqrt(r2)
		// Separation inside the closest quarter of the neighborhood,
		// cohesion farther away, and velocity alignment throughout.
		force.AddAssign(d.Shrink(r).Scale(min(1, 4*r/p.radius-1)))
		force.AddAssign(other.velocity.Subtract(b.Velocity).Scale(.5))
		count++
	}
	if count > 0 {
		// Clamp steering acceleration to the authored strength.
		b.Velocity.AddAssign(force.Scale(p.gain / max(matrix.Float(count), force.Length())))
	}
}
