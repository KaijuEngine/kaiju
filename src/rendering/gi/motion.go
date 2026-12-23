// Copyright (c) 2015-present Brent Farris. MIT License.

package gi

import (
	"errors"
	"runtime"
	"sync"
	"unsafe"

	"kaijuengine.com/matrix"
	"kaijuengine.com/tinybvh"
)

// Motion owns the geometry behind a changing diffuse solution. The fixed
// prefix permits albedo edits only. The suffix permits arbitrary changes to
// positions and uses an all-zero position triple for an absent face. Preserve
// slot identity across frames. All operations on one Motion are serial.
type Motion struct {
	s                          *Solver
	sky                        []int
	fixed, n, stride, repaired int
	rebuild                    bool
	tris                       []Triangle
	vertices                   []matrix.Vec3
	changed                    []bool
	paths                      []motionPath
	dirty                      tinybvh.Bounds
	filterOpen                 []bool
}

// NewMotion takes a private copy. Rebuild selects the control which recomputes
// all active transport links on each geometry change, at identical ray seeds.
func NewMotion(tris []Triangle, fixed, n, dirs int, rebuild bool) (*Motion, error) {
	if len(tris) == 0 || fixed < 0 || fixed > len(tris) || n < 1 || n > 128 || dirs < 1 || dirs > 4096 {
		return nil, errors.New("gi: invalid motion configuration")
	}
	stride := Stride(n)
	if len(tris) > (1<<18)/stride || len(tris) > (1<<24)/dirs/stride {
		return nil, errors.New("gi: motion lattice exceeds storage limits")
	}
	for _, t := range tris {
		if !motionValid(t) {
			return nil, errors.New("gi: invalid triangle or reflectance")
		}
	}
	count := len(tris) * stride
	s := &Solver{faces: make([]surface, len(tris)), origins: make([]matrix.Vec3, count), directions: dirs,
		donors: make([]uint32, count*dirs), samples: make([]Sample, count), a: make([]matrix.Vec3, count+1), b: make([]matrix.Vec3, count+1),
		filtered: make([]Sample, count), edges: make([]filterEdge, 0, len(tris)*3*n*(n+1)/2)}
	m := &Motion{s: s, sky: make([]int, count), fixed: fixed, n: n, stride: stride, rebuild: rebuild,
		tris: make([]Triangle, len(tris)), vertices: make([]matrix.Vec3, len(tris)*3), changed: make([]bool, len(tris))}
	// Fall back to the control for larger graphs rather than allocating a
	// second, unbounded visibility store. The cap is on path count.
	if !rebuild && fixed < len(tris) && count*dirs <= 1<<21 {
		m.paths = make([]motionPath, count*dirs)
		m.filterOpen = make([]bool, cap(s.edges))
	}
	for i, t := range tris {
		m.place(i, t)
		m.changed[i] = true
	}
	tree, err := tinybvh.New(m.vertices, nil, tinybvh.Options{Layout: tinybvh.Wide8})
	if err != nil {
		return nil, err
	}
	s.tree = tree
	m.refresh()
	return m, nil
}

func motionValid(t Triangle) bool {
	if !validRGB(t.Albedo, 1) {
		return false
	}
	for _, v := range t.P {
		if !validPosition(v) {
			return false
		}
	}
	return t.P == ([3]matrix.Vec3{}) || t.P[1].Subtract(t.P[0]).Cross(t.P[2].Subtract(t.P[0])).LengthSquared() >= 1e-20
}

// Bytes counts retained solver, visibility, and scratch buffers. Solver.Bytes
// already includes the vertices borrowed by its Wide8 tree.
func (m *Motion) Bytes() int {
	return m.s.Bytes() + int(unsafe.Sizeof(*m)) + cap(m.tris)*int(unsafe.Sizeof(Triangle{})) + cap(m.changed) + cap(m.sky)*int(unsafe.Sizeof(int(0))) + cap(m.paths)*int(unsafe.Sizeof(motionPath{})) + cap(m.filterOpen)
}

// Repaired reports the number of hemisphere links traced on the last edit.
// A material-only edit, no-op, or inactive receiving slot costs no traces.
func (m *Motion) Repaired() int { return m.repaired }

func (m *Motion) blocked(r tinybvh.Ray) bool { return m.s.tree.IsOccluded(r) }

// SetGeometry validates the entire edit before touching the graph. The
// caller must restart light accumulation whenever the result is true.
func (m *Motion) SetGeometry(tris []Triangle) (bool, error) {
	if len(tris) != len(m.tris) {
		return false, errors.New("gi: slot count changed")
	}
	for f, t := range tris {
		if t == m.tris[f] {
			continue
		}
		if f < m.fixed && t.P != m.tris[f].P {
			return false, errors.New("gi: fixed positions changed")
		}
		if !motionValid(t) {
			return false, errors.New("gi: invalid triangle or reflectance")
		}
	}
	m.repaired = 0
	changed, geometry := false, false
	extent := matrix.Vec3One().Scale(matrix.FloatMax)
	m.dirty = tinybvh.Bounds{Min: extent, Max: extent.Negative()}
	for f, t := range tris {
		old := m.tris[f]
		m.changed[f] = old.P != t.P
		if old == t {
			continue
		}
		changed = true
		if m.changed[f] {
			geometry = true
			// A single box includes both old and new endpoint geometry. A wide
			// change or teleport intentionally overestimates the work.
			for _, face := range [2]Triangle{old, t} {
				if face.P == ([3]matrix.Vec3{}) {
					continue
				}
				for _, v := range face.P {
					m.dirty.Min = matrix.Vec3Min(m.dirty.Min, v)
					m.dirty.Max = matrix.Vec3Max(m.dirty.Max, v)
				}
			}
			m.place(f, t)
		} else {
			m.tris[f] = t
			if m.s.faces[f].normal != (matrix.Vec3{}) {
				m.s.faces[f].albedo = t.Albedo
			}
		}
	}
	if changed {
		m.s.processed = 0
		m.s.filterValid = false
	}
	if geometry {
		for axis := range 3 {
			pad := max(matrix.Float(1e-5), 64*matrix.FloatEpsilon*max(matrix.Abs(m.dirty.Min[axis]), matrix.Abs(m.dirty.Max[axis])))
			m.dirty.Min[axis] -= pad
			m.dirty.Max[axis] += pad
		}
		// The vertex array is private, finite and fixed in size. The initial
		// build never uses clipped spatial splits, so refit remains supported.
		if err := m.s.tree.Refit(); err != nil {
			return false, err
		}
		m.refresh()
	}
	return changed, nil
}

func (m *Motion) place(f int, t Triangle) {
	m.tris[f] = t
	copy(m.vertices[f*3:], t.P[:])
	s := m.s
	base := f * m.stride
	if t.P == ([3]matrix.Vec3{}) {
		s.faces[f] = surface{}
		clear(s.origins[base : base+m.stride])
		clear(m.sky[base : base+m.stride])
		for k := base * s.directions; k < (base+m.stride)*s.directions; k++ {
			s.donors[k] = uint32(len(s.samples))
		}
		return
	}
	p := t.P[0]
	u, v := t.P[1].Subtract(p), t.P[2].Subtract(p)
	normal := u.Cross(v).Normal()
	var scale matrix.Float
	for _, point := range t.P {
		for _, x := range point {
			scale = max(scale, matrix.Abs(x))
		}
	}
	lift := normal.Scale(max(1e-6, scale*16*matrix.FloatEpsilon))
	s.faces[f] = surface{normal, t.Albedo, lift}
	for i := 0; i <= m.n; i++ {
		for j := 0; j <= m.n-i; j++ {
			x, y, n := matrix.Float(i), matrix.Float(j), matrix.Float(m.n)
			if i == 0 || j == 0 || i+j == m.n {
				x += .01
				y += .01
				n += .03
			}
			s.origins[base+Index(m.n, i, j)] = p.Add(u.Scale(x / n)).Add(v.Scale(y / n)).Add(lift)
		}
	}
}

func (m *Motion) refresh() {
	var wg sync.WaitGroup
	var totals [4]int
	workers := min(len(m.tris), runtime.GOMAXPROCS(0), len(totals))
	for worker := range workers {
		wg.Go(func() {
			var total int
			for f := worker; f < len(m.tris); f += workers {
				if m.s.faces[f].normal == (matrix.Vec3{}) {
					continue
				}
				if len(m.paths) == 0 || m.changed[f] {
					total += m.traceFace(f)
				} else {
					total += m.repair(f)
				}
			}
			totals[worker] = total
		})
	}
	wg.Wait()
	m.repaired = totals[0] + totals[1] + totals[2] + totals[3]
	m.filter()
}

// Match the E28 cosine disks, site numbering, and barycentric lottery.
// Distinguish sky escape from a blocked or back-facing surface.
func (m *Motion) traceFace(f int) int {
	s := m.s
	normal := s.faces[f].normal
	tangent := normal.Orthogonal().Normal()
	bitangent := normal.Cross(tangent)
	for k := f * m.stride; k < (f+1)*m.stride; k++ {
		m.sky[k] = 0
		for start := 0; start < s.directions; {
			batch := min((s.directions+1)/2, s.directions-start)
			seed := k*s.directions + start
			angle := scramble(uint32(seed)+1) * 6.28318530718
			for ray := range batch {
				radius2 := (matrix.Float(ray) + .5) / matrix.Float(batch)
				radius := matrix.Sqrt(radius2)
				d := tangent.Scale(radius * matrix.Cos(angle)).Add(bitangent.Scale(radius * matrix.Sin(angle))).Add(normal.Scale(matrix.Sqrt(1 - radius2)))
				angle += 2.39996322973
				m.trace(k, seed+ray, d)
			}
			start += batch
		}
	}
	return m.stride * s.directions
}

func (m *Motion) trace(k, e int, d matrix.Vec3) {
	s := m.s
	origin := s.origins[k]
	s.donors[e] = uint32(len(s.samples))
	h, ok := s.tree.Intersect(tinybvh.Ray{Origin: origin, Direction: d, Limit: matrix.FloatMax})
	if len(m.paths) > 0 {
		m.paths[e] = motionPath{dir: d, limit: h.T, donor: noMotionDonor}
		if !ok {
			m.paths[e].limit = matrix.FloatMax
		}
	}
	if !ok {
		m.sky[k]++
		return
	}
	face := s.faces[h.Prim]
	if face.normal.Dot(d) >= 0 {
		return
	}
	donor := int(h.Prim)*m.stride + pickDonor(m.n, h.U, h.V, scramble(uint32(e)+0x6d2b79f5))
	if len(m.paths) > 0 {
		m.paths[e].donor = uint32(donor)
	}
	hit := origin.Add(d.Scale(h.T)).Add(face.lift)
	if !m.blocked(tinybvh.Ray{Origin: hit, Direction: s.origins[donor].Subtract(hit), Limit: 1}) {
		s.donors[e] = uint32(donor)
	}
}

// motionPath stores the previous finite segment, or a half-ray if it
// escaped. Keep the candidate donor even after a failed guard. Removing a
// wall across the guard must restore that donor without touching the ray.
type motionPath struct {
	dir   matrix.Vec3
	limit matrix.Float
	donor uint32
}

const noMotionDonor = ^uint32(0)

func (m *Motion) repair(f int) int {
	repaired := 0
	for k := f * m.stride; k < (f+1)*m.stride; k++ {
		origin := m.s.origins[k]
		edges := m.paths[k*m.s.directions : (k+1)*m.s.directions]
		for i, p := range edges {
			if !m.touches(origin, p) {
				continue
			}
			if p.limit == matrix.FloatMax {
				m.sky[k]--
			}
			m.trace(k, k*m.s.directions+i, p.dir)
			repaired++
		}
	}
	return repaired
}

// Closed slab intervals count grazing touches. The guard has different
// endpoints than the original ray and must be tested separately.
func (m *Motion) touches(o matrix.Vec3, p motionPath) bool {
	lower, upper := matrix.Float(0), p.limit
	for axis, d := range p.dir {
		a, b := m.dirty.Min[axis]-o[axis], m.dirty.Max[axis]-o[axis]
		if d == 0 {
			if a > 0 || b < 0 {
				upper = -1
				break
			}
			continue
		}
		if d < 0 {
			a, b = b, a
		}
		lower = max(lower, a/d)
		upper = min(upper, b/d)
		if lower > upper {
			break
		}
	}
	if lower <= upper {
		return true
	}
	if p.donor == noMotionDonor {
		return false
	}
	face := int(p.donor) / m.stride
	if m.changed[face] {
		return true
	}
	a := o.Add(p.dir.Scale(p.limit)).Add(m.s.faces[face].lift)
	return m.overlap(a, m.s.origins[p.donor])
}

func (m *Motion) overlap(a, b matrix.Vec3) bool {
	for i := range 3 {
		if min(a[i], b[i]) > m.dirty.Max[i] || max(a[i], b[i]) < m.dirty.Min[i] {
			return false
		}
	}
	return true
}

// Revalidate the E28 diffusion edges against the current geometry, including
// edges belonging to static receivers. Inactive faces have no edges.
func (m *Motion) filter() {
	s, n := m.s, m.n
	s.edges = s.edges[:0]
	for f, face := range s.faces {
		idx := f * 3 * n * (n + 1) / 2
		if face.normal == (matrix.Vec3{}) {
			continue
		}
		for i := 0; i < n; i++ {
			for j := 0; j < n-i; j++ {
				edge := func(x, y, u, v int, boundary bool) {
					a, b := f*m.stride+Index(n, x, y), f*m.stride+Index(n, u, v)
					p, q := s.origins[a], s.origins[b]
					if len(m.filterOpen) == 0 {
						if m.blocked(tinybvh.Ray{Origin: p, Direction: q.Subtract(p), Limit: 1}) {
							return
						}
					} else {
						id := idx
						idx++
						if m.changed[f] || m.overlap(p, q) {
							m.filterOpen[id] = !m.blocked(tinybvh.Ray{Origin: p, Direction: q.Subtract(p), Limit: 1})
						}
						if !m.filterOpen[id] {
							return
						}
					}
					flux := matrix.Float(.84)
					if boundary {
						flux *= .5
					}
					s.edges = append(s.edges, filterEdge{uint32(a), uint32(b), flux / siteMass(n, x, y), flux / siteMass(n, u, v)})
				}
				edge(i, j, i+1, j, j == 0)
				edge(i, j, i, j+1, i == 0)
				edge(i+1, j, i, j+1, i+j == n-1)
			}
		}
	}
}
