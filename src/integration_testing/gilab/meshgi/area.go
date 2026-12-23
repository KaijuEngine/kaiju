package meshgi

import (
	"kaijuengine.com/matrix"
	"math"
	"sort"
	"strconv"
	"strings"
	"unsafe"
)

// One oriented constant-radiance triangle. N follows winding. Front radiates
// towards N, Back against it. Both are outgoing (donor albedo included).
type areaFace struct{ A, B, C, N, Front, Back vec }
type areaField struct {
	W     *Scene
	S     Screen
	Lamp  Light
	Faces []areaFace
	Start []int // index = Start[instance]+triangle
	Exact bool  // when true use the point-light Direct oracle at the actual sample
}

func (f *areaField) Radiance(h Hit) vec {
	if f.Exact {
		s := Solver{scene: f.W, Screen: f.S}
		return s.Direct(h, f.Lamp)
	}
	a := &f.Faces[f.Start[h.Instance]+h.Triangle]
	if h.Normal.Dot(a.N) > 0 {
		return a.Front
	}
	return a.Back
}

type areaCost struct {
	Rays, Shadows, Checks, Regions, Taps int    // primary hemisphere traces, direct calls, segment tests, regions visited, quadrature samples
	Mass                                 scalar // cosine-weighted projected visible mass evaluated (uniform white output before receiver albedo)
}
type areaQuery interface {
	Query(h Hit) (vec, areaCost) // outgoing, includes receiver albedo once, concurrent, no side effects
	Bytes() int                  // retained bytes beyond field
}

func newAreaField(w *Scene, s Screen, l Light) *areaField {
	f := &areaField{W: w, S: s, Lamp: l, Faces: make([]areaFace, w.Triangles), Start: make([]int, len(w.Instances)+1)}
	var n int
	for i, inst := range w.Instances {
		f.Start[i] = n
		m := inst.Mesh
		count := len(m.Indices)
		if count == 0 {
			count = len(m.Positions)
		}
		for j := range count / 3 {
			a, b, c := w.Triangle(i, j)
			normal := b.Subtract(a).Cross(c.Subtract(a))
			if normal.LengthSquared() > 0 {
				normal = normal.Normal()
			}
			f.Faces[n] = areaFace{A: a, B: b, C: c, N: normal}
			n++
		}
	}
	f.Start[len(w.Instances)] = n
	return f
}

func (f *areaField) Bytes() int { return int(unsafe.Sizeof(*f)) + size(f.Faces) + size(f.Start) }

func (f *areaField) Hit(index int, u, v scalar) Hit {
	i := sort.Search(len(f.Start)-1, func(j int) bool { return f.Start[j+1] > index })
	m := f.W.Instances[i].Mesh
	a := &f.Faces[index]
	p := a.A.Add(a.B.Subtract(a.A).Scale(u)).Add(a.C.Subtract(a.A).Scale(v))
	rho := m.Albedo
	if len(m.Colors) > 0 {
		x, y, z := m.vertices(index - f.Start[i])
		rho = m.Colors[x].Scale(1 - u - v).Add(m.Colors[y].Scale(u)).Add(m.Colors[z].Scale(v))
	}
	return Hit{Instance: i, Triangle: index - f.Start[i], Side: 1, U: u, V: v, Normal: a.N, Albedo: rho, Position: p}
}

func areaUV(seed, j uint32) (scalar, scalar) {
	u := matrix.Sqrt(unit(hash(seed) + 0xc13fa9a9*j))
	v := unit(hash(seed^0xe916574d) + 0x91e10da5*j)
	return u * (1 - v), u * v
}

// Piecewise constant diagnostic and a proposal distribution for exact
// radiance queries. Both sides of a face are sampled independently of
// receiver locations. Dark samples must never remove proposal support.
func (f *areaField) Illuminate(n int) {
	s := Solver{scene: f.W, Screen: f.S}
	parallel(len(f.Faces), func(i int) {
		a := &f.Faces[i]
		var front, back vec
		for j := range n {
			u, v := areaUV(uint32(i)^0x84beff01, uint32(j))
			h := f.Hit(i, u, v)
			front.AddAssign(s.Direct(h, f.Lamp))
			h.Normal = h.Normal.Scale(-1)
			back.AddAssign(s.Direct(h, f.Lamp))
		}
		a.Front = front.Scale(1 / scalar(n))
		a.Back = back.Scale(1 / scalar(n))
	})
}

func newAreaQuery(name string, f *areaField) areaQuery {
	family := strings.TrimRight(name, "0123456789")
	n, err := strconv.Atoi(name[len(family):])
	if err != nil || n < 1 {
		panic("invalid area budget " + name)
	}
	switch family {
	case "area", "mix":
		return newSampledArea(f, n, family == "mix")
	case "full":
		return newAreaFull(f, n)
	case "poly":
		return newAreaPolygon(f, n)
	case "dir":
		return newAreaDirection(f, n)
	case "focus":
		return newAreaFocus(f, n)
	}
	panic("unknown area integrator " + name)
}

type sampledArea struct {
	f        *areaField
	count    int
	mix      bool
	cdf, pdf []float64
}

func newSampledArea(f *areaField, count int, mix bool) *sampledArea {
	b := &sampledArea{f: f, count: count, mix: mix, cdf: make([]float64, len(f.Faces)), pdf: make([]float64, len(f.Faces))}
	var power, total float64
	for i, a := range f.Faces {
		area := float64(a.B.Subtract(a.A).Cross(a.C.Subtract(a.A)).Length()) * .5
		flux := float64(luminance(a.Front.Add(a.Back)))
		total += area
		power += area * flux
		b.cdf[i] = area
		b.pdf[i] = flux
	}
	if total == 0 {
		return b
	}
	if power == 0 {
		power = total
	}
	var sum float64
	for i, x := range b.pdf {
		b.pdf[i] = .98*x/power + .02/total
		sum += b.cdf[i] * b.pdf[i]
		b.cdf[i] = sum
	}
	for i := range b.pdf {
		b.pdf[i] /= sum
		b.cdf[i] /= sum
	}
	return b
}
func (b *sampledArea) Bytes() int { return int(unsafe.Sizeof(*b)) + size(b.pdf) + size(b.cdf) }

func areaKey(h Hit) uint32 {
	x := uint32(h.Instance)*0xf93ae331 + uint32(h.Triangle)
	for _, v := range h.Position {
		x = hash(x ^ math.Float32bits(float32(v)))
	}
	return x
}

// Sample the entire surface by emitted flux. The hybrid stratifies the
// proposals between this measure and projected area at the actual receiver.
// Balance both techniques in area measure. Never renormalize blocked rays.
func (b *sampledArea) Query(h Hit) (vec, areaCost) {
	seed := areaKey(h)
	origin := h.Position.Add(h.Normal.Scale(offset))
	var sum vec
	var st areaCost
	nc := 0
	if b.mix {
		nc = b.count / 2
	}
	na := b.count - nc
	f := b.f
	for j := range b.count {
		st.Taps++
		var q Hit
		var face int
		if j < na {
			xi := (float64(j) + float64(unit(seed))) / float64(na)
			face = sort.Search(len(b.cdf), func(k int) bool { return b.cdf[k] > xi })
			if face >= len(b.cdf) {
				continue
			}
			u, v := areaUV(seed^0x4bf06a9d, uint32(j))
			q = f.Hit(face, u, v)
			d := q.Position.Subtract(origin)
			if h.Normal.Dot(d) <= 0 {
				continue
			}
			if q.Normal.Dot(d) > 0 {
				q.Side = -1
				q.Normal = q.Normal.Scale(-1)
			}
			st.Checks++
			if f.S.blocks(origin, q.Position) || f.W.Occluded(origin, d, .99999) {
				continue
			}
		} else {
			st.Rays++
			var ok bool
			q, ok = f.W.Trace(origin, direction(h.Normal, seed^0x649c9e7f, uint32(j-na)), matrix.FloatMax)
			if !ok || f.S.blocks(origin, q.Position) {
				continue
			}
			face = f.Start[q.Instance] + q.Triangle
		}
		pc := bridgePDF(origin, h.Normal, q.Position, q.Normal) / math.Pi
		if pc <= 0 {
			continue
		}
		weight := scalar(pc / (float64(na)*b.pdf[face] + float64(nc)*pc))
		st.Mass += weight
		if f.Exact {
			st.Shadows++
		}
		sum.AddAssign(f.Radiance(q).Scale(weight))
	}
	return h.Albedo.Multiply(sum), st
}
