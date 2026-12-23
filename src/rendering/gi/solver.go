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

// Solver owns a snapshot of the triangles and their diffuse visibility.
// Rebuild it after geometry or albedo edits. No camera data is needed.
// Call Update serially. The solver has no resources requiring disposal.
type Solver struct {
	tree              *tinybvh.BVH
	faces             []surface
	origins           []matrix.Vec3
	directions        int
	donors            []uint32
	samples           []Sample
	filtered          []Sample
	edges             []filterEdge
	filterValid       bool
	a, b              []matrix.Vec3
	last              Light
	orders, processed int
}

type surface struct {
	normal, albedo matrix.Vec3
	lift           matrix.Vec3
}

func validPosition(v matrix.Vec3) bool {
	for _, x := range v {
		if !(x >= -1e6 && x <= 1e6) {
			return false
		}
	}
	return true
}

func validRGB(v matrix.Vec3, limit matrix.Float) bool {
	for _, x := range v {
		if !(x >= 0 && x <= limit) {
			return false
		}
	}
	return true
}

// New builds an oriented triangular lattice and traces its transfer links.
// Front faces reflect, both sides block. Albedo is linear RGB in [0,1].
// Use local world coordinates (absolute components <= 1e6), 1..128 intervals
// per edge and 1..4096 directions. Reject oversized requests before allocation.
func New(triangles []Triangle, subdivisions, directions int) (*Solver, error) {
	if len(triangles) == 0 || subdivisions < 1 || subdivisions > 128 || directions < 1 || directions > 4096 {
		return nil, errors.New("gi: invalid lattice or empty scene")
	}
	stride := Stride(subdivisions)
	if len(triangles) > (1<<18)/stride || len(triangles) > (1<<24)/directions/stride {
		return nil, errors.New("gi: lattice exceeds 262144 sites or 16777216 links")
	}
	vertices := make([]matrix.Vec3, 0, len(triangles)*3)
	faces := make([]surface, len(triangles))
	for f, t := range triangles {
		var scale matrix.Float
		for _, v := range t.P {
			if !validPosition(v) {
				return nil, errors.New("gi: invalid vertex")
			}
			for _, c := range v {
				scale = max(scale, matrix.Abs(c))
			}
		}
		normal := t.P[1].Subtract(t.P[0]).Cross(t.P[2].Subtract(t.P[0]))
		if normal.LengthSquared() < 1e-20 || !validRGB(t.Albedo, 1) {
			return nil, errors.New("gi: invalid albedo or degenerate face")
		}
		normal = normal.Normal()
		faces[f] = surface{normal, t.Albedo, normal.Scale(max(1e-6, scale*16*matrix.FloatEpsilon))}
		vertices = append(vertices, t.P[:]...)
	}
	tree, err := tinybvh.New(vertices, nil, tinybvh.Options{Layout: tinybvh.Wide8})
	if err != nil {
		return nil, err
	}
	count := len(triangles) * stride
	s := &Solver{tree: tree, faces: faces, origins: make([]matrix.Vec3, count),
		directions: directions, donors: make([]uint32, count*directions),
		samples: make([]Sample, count), a: make([]matrix.Vec3, count+1), b: make([]matrix.Vec3, count+1)}
	for f, t := range triangles {
		p := t.P[0]
		u, v := t.P[1].Subtract(p), t.P[2].Subtract(p)
		for i := 0; i <= subdivisions; i++ {
			for j := 0; j <= subdivisions-i; j++ {
				// Move boundary sites slightly inside the face to avoid launching
				// directly along the adjoining wall.
				x, y := matrix.Float(i), matrix.Float(j)
				n := matrix.Float(subdivisions)
				if i == 0 || j == 0 || i+j == subdivisions {
					x += .01
					y += .01
					n += .03
				}
				s.origins[f*stride+Index(subdivisions, i, j)] = p.Add(u.Scale(x / n)).Add(v.Scale(y / n)).Add(faces[f].lift)
			}
		}
	}
	var workers sync.WaitGroup
	parallel := min(4, runtime.GOMAXPROCS(0), len(faces))
	for worker := range parallel {
		workers.Go(func() {
			for f := worker; f < len(faces); f += parallel {
				s.buildLinks(f, subdivisions, stride)
			}
		})
	}
	workers.Wait()
	s.buildFilter(subdivisions, stride)
	return s, nil
}

// Bytes reports retained solver storage including triangle positions, the
// acceleration structure and scratch. Excludes build temporaries and allocator
// overhead. The BVH borrows a private flat array of three vertices per face.
func (s *Solver) Bytes() int {
	return int(unsafe.Sizeof(*s)+unsafe.Sizeof(*s.tree)) + s.tree.StorageBytes() +
		cap(s.faces)*int(unsafe.Sizeof(surface{})) +
		(3*len(s.faces)+cap(s.origins)+cap(s.a)+cap(s.b))*int(unsafe.Sizeof(matrix.Vec3{})) +
		cap(s.edges)*int(unsafe.Sizeof(filterEdge{})) + (cap(s.samples)+cap(s.filtered))*int(unsafe.Sizeof(Sample{})) + cap(s.donors)*4
}

// Pick one lattice vertex with the microtriangle's barycentric probabilities.
// A single donor index per ray keeps the live gather compact and nonnegative.
func pickDonor(n int, u, v, r matrix.Float) int {
	x := clampUnit(u) * matrix.Float(n)
	y := min(clampUnit(v)*matrix.Float(n), matrix.Float(n)-x)
	i, j := int(x), int(y)
	a, b := x-matrix.Float(i), y-matrix.Float(j)
	switch {
	case i+j >= n:
		j = n - i
	case a+b <= 1 || i+j == n-1:
		if r < a {
			i++
		} else if r < a+b {
			j++
		}
	default:
		if r < 1-a {
			j++
		} else if r < 2-a-b {
			i++
		} else {
			i++
			j++
		}
	}
	return Index(n, i, j)
}

func clampUnit(x matrix.Float) matrix.Float { return min(matrix.Float(1), max(matrix.Float(0), x)) }

func scramble(x uint32) matrix.Float {
	x ^= x >> 16
	x *= 0x7feb352d
	x ^= x >> 15
	x *= 0x846ca68b
	x ^= x >> 16
	return matrix.Float(x>>8) * (1.0 / (1 << 24))
}

func (s *Solver) buildLinks(f, n, stride int) {
	normal := s.faces[f].normal
	tangent := normal.Orthogonal().Normal()
	bitangent := normal.Cross(tangent)
	for k := f * stride; k < (f+1)*stride; k++ {
		origin := s.origins[k]
		links := s.donors[k*s.directions : (k+1)*s.directions]
		// Two independently rotated Fibonacci disks, each a complete estimate.
		// A cosine-weighted direction has uniform projected disk area.
		for start := 0; start < len(links); {
			batch := min((s.directions+1)/2, len(links)-start)
			seed := uint32(k*s.directions + start)
			angle := scramble(seed+1) * 6.28318530718
			for ray := range batch {
				radius2 := (matrix.Float(ray) + .5) / matrix.Float(batch)
				radius := matrix.Sqrt(radius2)
				d := tangent.Scale(radius * matrix.Cos(angle)).Add(bitangent.Scale(radius * matrix.Sin(angle))).Add(normal.Scale(matrix.Sqrt(1 - radius2)))
				angle += 2.39996322973
				// The extra scratch entry is permanently black for escapes, back
				// faces and unsupported connections. Never renormalize lost energy.
				links[start+ray] = uint32(len(s.samples))
				h, ok := s.tree.Intersect(tinybvh.Ray{Origin: origin, Direction: d, Limit: matrix.FloatMax})
				if !ok || s.faces[h.Prim].normal.Dot(d) >= 0 {
					continue
				}
				donor := int(h.Prim)*stride + pickDonor(n, h.U, h.V, scramble(seed+uint32(ray)+0x6d2b79f5))
				// A divider can cut across a continuous face. Reject a replacement
				// across it, even when the ray and replacement share a triangle ID.
				hit := origin.Add(d.Scale(h.T)).Add(s.faces[h.Prim].lift)
				if !s.tree.IsOccluded(tinybvh.Ray{Origin: hit, Direction: s.origins[donor].Subtract(hit), Limit: 1}) {
					links[start+ray] = uint32(donor)
				}
			}
			start += batch
		}
	}
}

// Update returns a borrowed slice valid until the next call. Do not mutate it.
// Zero bounces disables transport. Positive counts are capped at five indirect
// orders. Invalid light coordinates or power outside [0,1e12] give blackout.
// An edit discards history immediately. A second unchanged frame integrates
// the remaining samples, then the result is reused without further work.
func (s *Solver) Update(light Light, bounces int) []Sample {
	bounces = min(5, max(0, bounces))
	if !validPosition(light.Position) || !validRGB(light.Power, 1e12) {
		light = Light{}
	}
	if s.last != light || s.orders != bounces || s.processed == 0 {
		s.last, s.orders, s.processed = light, bounces, 0
		s.filterValid = false
		clear(s.samples)
		if light.Power == (matrix.Vec3{}) {
			s.processed = s.directions
			return s.samples
		}
		s.direct(light)
		if bounces == 0 {
			s.processed = s.directions
		}
	}
	if s.processed < s.directions {
		s.filterValid = false
		s.gather()
	}
	return s.samples
}

func (s *Solver) direct(l Light) {
	stride := len(s.samples) / len(s.faces)
	for f, face := range s.faces {
		power := l.Power.Multiply(face.albedo)
		for i := f * stride; i < (f+1)*stride; i++ {
			p := s.origins[i]
			delta := l.Position.Subtract(p)
			projection := delta.Dot(face.normal)
			distance2 := delta.LengthSquared()
			if projection <= 0 || distance2 <= 0 || s.tree.IsOccluded(tinybvh.Ray{Origin: p, Direction: delta, Limit: 1}) {
				continue
			}
			cosine := min(matrix.Float(1), projection/matrix.Sqrt(distance2))
			s.samples[i].Direct = power.Scale(cosine / max(.04, distance2))
		}
	}
}

func (s *Solver) gather() {
	count := min((s.directions+1)/2, s.directions-s.processed)
	total := s.processed + count
	history := matrix.Float(s.processed) / matrix.Float(total)
	weight := matrix.Float(count) / matrix.Float(total)
	src, dst := s.a, s.b
	for i := range s.samples {
		src[i] = s.samples[i].Direct
		s.samples[i].Indirect = s.samples[i].Indirect.Scale(history)
	}
	stride := len(s.samples) / len(s.faces)
	for range s.orders {
		for f, face := range s.faces {
			gain := face.albedo.Scale(1 / matrix.Float(count))
			for i := f * stride; i < (f+1)*stride; i++ {
				offset := i*s.directions + s.processed
				var r, g, b matrix.Float
				for _, link := range s.donors[offset : offset+count] {
					v := src[link]
					r += v[0]
					g += v[1]
					b += v[2]
				}
				dst[i] = matrix.Vec3{r * gain[0], g * gain[1], b * gain[2]}
				s.samples[i].Indirect.AddAssign(dst[i].Scale(weight))
			}
		}
		src, dst = dst, src
	}
	s.processed = total
}

// An edge exchanges a symmetric flux divided by the area represented at
// each endpoint. This preserves the integral under linear interpolation,
// including corners and boundary sites with fewer adjacent microtriangles.
type filterEdge struct {
	a, b             uint32
	weightA, weightB matrix.Float
}

func siteMass(n, i, j int) matrix.Float {
	switch {
	case i == n || j == n || i+j == 0:
		return 1
	case i == 0 || j == 0 || i+j == n:
		return 3
	default:
		return 6
	}
}

func (s *Solver) buildFilter(n, stride int) {
	s.filtered = make([]Sample, len(s.samples))
	s.edges = make([]filterEdge, 0, len(s.faces)*3*n*(n+1)/2)
	for face := range s.faces {
		for i := 0; i < n; i++ {
			for j := 0; j < n-i; j++ {
				edge := func(x, y, u, v int, boundary bool) {
					a, b := face*stride+Index(n, x, y), face*stride+Index(n, u, v)
					p, q := s.origins[a], s.origins[b]
					if s.tree.IsOccluded(tinybvh.Ray{Origin: p, Direction: q.Subtract(p), Limit: 1}) {
						return
					}
					// Each microtriangle contributes 0.42 on its two incident edges
					// at a site. The total weight of neighbors never exceeds 0.84.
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

// Filtered returns an optional, borrowed display reconstruction after Update.
// Two passes exchange indirect light within a single, visibility-connected
// face. Direct shadows and the unfiltered transport history are unchanged.
// Repeated calls reuse the last reconstruction.
func (s *Solver) Filtered() []Sample {
	if s.filterValid {
		return s.filtered
	}
	copy(s.filtered, s.samples)
	s.filterValid = true
	// A dynamic scene can be lit by emissive surfaces or sky alone.
	if s.orders == 0 {
		return s.filtered
	}
	src, dst := s.a, s.b
	for i := range s.samples {
		src[i] = s.samples[i].Indirect
	}
	for range 2 {
		copy(dst, src)
		for _, edge := range s.edges {
			a, b := src[edge.a], src[edge.b]
			// Limit sharing across strong indirect contrast. Exact black has
			// no positive support, and cannot acquire light from its neighbor.
			x, y := a[0]+a[1]+a[2], b[0]+b[1]+b[2]
			if min(x, y) <= 0 {
				continue
			}
			confidence := min(matrix.Float(1), 1.5*min(x, y)/max(x, y))
			for c := range 3 {
				flow := (b[c] - a[c]) * confidence
				dst[edge.a][c] += edge.weightA * flow
				dst[edge.b][c] -= edge.weightB * flow
			}
		}
		src, dst = dst, src
	}
	for i := range s.filtered {
		s.filtered[i].Indirect = src[i]
	}
	return s.filtered
}
