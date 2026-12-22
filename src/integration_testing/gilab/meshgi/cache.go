// Package meshgi contains the Experiment 21–26 GI solvers. Geometry
// belongs to the scene. Lighting storage depends only on the configured
// page and discovery budgets, even for meshes with millions of triangles.
package meshgi

import (
	"math"
	"time"
	"unsafe"

	"kaijuengine.com/matrix"
)

type scalar = matrix.Float
type vec = matrix.Vec3

const (
	side   = 4
	cells  = side * side
	window = 16
	depth  = 5
	offset = .0002
)

// A zero field selects its default. Rays is the maximum per resident
// sample per update. Pages is the hard limit including invisible donors.
type Config struct {
	Spacing                    scalar
	Pages, Rays, Width, Height int
	// DisableHierarchy isolates the contribution of coarse transport.
	DisableHierarchy bool
	// Persistent selects Experiment 22. False preserves Experiment 21.
	Persistent bool
	// Energy selects Experiment 23, with separate irradiance and material.
	Energy bool
	// Differential selects Experiment 24, with E23 irradiance semantics.
	Differential bool
	// Selective selects Experiment 25, including differential transport.
	Selective bool
	// Indexed uses E25 transport with fine ray and camera dependencies (E26).
	Indexed bool
	// DisableDifferentialCorrection retains the learned graph and ray
	// schedule but omits its signed update for controlled measurements.
	DisableDifferentialCorrection bool
}

func DefaultConfig() Config {
	return Config{Spacing: .24, Pages: 768, Rays: 4, Width: 80, Height: 45}
}

type Camera struct {
	Eye, Target, Up vec
	FovY, Aspect    scalar
	// Optional off-axis projection for comparison with the frozen cutaway.
	Right            vec
	CenterX, CenterY scalar
}
type Light struct {
	Position, Power vec
	// Zero area denotes an isotropic point. For an area light use the
	// full edge vectors, emission normal and radiance instead of intensity.
	U, V, Normal vec
	Spot         bool
}

// Screen is the optional moving, absorbing rectangular shutter used in
// the original lab. It does not change the static triangle topology.
// Axis is 1 or 2. The panel moves horizontally along X.
type Screen struct {
	Axis                       int
	Plane, X, Width, Low, High scalar
}

func (s Screen) blocks(a, b vec) bool {
	if s.Width <= 0 || s.Axis < 1 || s.Axis > 2 {
		return false
	}
	d := b.Subtract(a)
	if d[s.Axis] == 0 {
		return false
	}
	t := (s.Plane - a[s.Axis]) / d[s.Axis]
	if t <= 0 || t >= 1 {
		return false
	}
	y := a[3-s.Axis] + t*d[3-s.Axis]
	return matrix.Abs(a[0]+t*d[0]-s.X) < s.Width*.5 && y >= s.Low && y < s.High
}

// Sample is a cache record for inspection and renderer upload. In Energy
// mode Indirect stores irradiance divided by pi and the receiver supplies
// albedo. Lookup returns reflected radiance in every mode. Direct is a
// diagnostic and can be zero on detail that does not supply transport.
type Sample struct {
	Position, Normal, Albedo, Direct, Indirect vec
	Instance                                   int
}

type Stats struct {
	// On single refits, RaySlots counts live fine rays on surviving vertices
	// and RayChecks counts the individual candidates after spatial rejection.
	// CameraChecks counts camera rays traced. IndexBytes is included in Bytes.
	RayChecks, RaySlots, CameraChecks, IndexBytes, IndexFallbacks                      int
	RetainedLinks, InvalidatedLinks, Pruned, ScannedLinks, AffectedJobs                int
	Unmapped, TransferDropped                                                          int
	TransferEdges, ChangedSources, Corrected, TransferRegions, Rebuilt                 int
	LightDiscovery                                                                     int
	Resident, Active, Pages, Parents, Edges, FarEdges                                  int
	Fresh, Replayed, Direct, Discovery, Visible, Misses, Evicted, Dropped, Invalidated int
	Bytes                                                                              int
	DiscoverTime, TraceTime, LightingTime, Total                                       time.Duration
}

type address struct {
	u, v, z  int32
	instance int32
	face     int32
}

func (a address) hash() uint32 {
	h := uint32(a.u)*0x9e3779b1 ^ uint32(a.v)*0x85ebca77 ^ uint32(a.z)*0xc2b2ae3d ^ uint32(a.instance)*0x27d4eb2f ^ uint32(a.face)*0x165667b1
	return h ^ (h >> 16)
}
func (a address) coarse() address {
	a.u >>= 2
	a.v >>= 2
	return a
}

// Each bucket is a linked list in a preallocated page pool. A physical
// cell number only has meaning with the generation of its containing page.
type page struct {
	key                              address
	generation                       uint32
	next, last, seen, parent, pinned int
	mask                             uint16
}
type link struct {
	slot       int32 // -1 is sky, -2 is missing, -3 requires a new query
	generation uint32
	point      vec // endpoint for visibility changes, direction for sky
}
type patch struct {
	Sample
	links                 [window]link
	next                  uint32
	age, visible, touched int
	bounce                [depth]vec
}
type Solver struct {
	graph    *lightGraph
	scene    *Scene
	revision uint64
	cfg      Config
	pages    []page
	tiles    []patch
	buckets  []int
	// Eviction candidates are collected once per frame, oldest first.
	victims      []int
	victimsReady bool
	free, frame  int
	previous     Camera
	lastLight    Light
	lastScreen   Screen
	Screen       Screen
	stats        Stats
	active       []int
	candidates   []candidate
	view         []Hit
	parents      []region
	parentIndex  []int
	fine         []region
	edges        []edge
	weights      []scalar
	work         []task
}

func NewSolver(scene *Scene, cfg Config) *Solver {
	d := DefaultConfig()
	if !(cfg.Spacing > 0) {
		cfg.Spacing = d.Spacing
	}
	if cfg.Pages <= 0 {
		cfg.Pages = d.Pages
	}
	if cfg.Rays <= 0 {
		cfg.Rays = d.Rays
	}
	cfg.Rays = min(window, cfg.Rays)
	if cfg.Width <= 0 {
		cfg.Width = d.Width
	}
	if cfg.Height <= 0 {
		cfg.Height = d.Height
	}
	if cfg.Indexed {
		cfg.Selective = true
	}
	n := cfg.Pages * cells
	if cfg.Persistent || cfg.Energy || cfg.Differential || cfg.Selective {
		return newPersistent(scene, cfg, n)
	}
	s := &Solver{scene: scene, cfg: cfg, pages: make([]page, cfg.Pages), tiles: make([]patch, n),
		buckets: make([]int, 2*cfg.Pages), victims: make([]int, 0, cfg.Pages), active: make([]int, 0, n),
		view: make([]Hit, cfg.Width*cfg.Height), candidates: make([]candidate, n*cfg.Rays),
		parents: make([]region, cfg.Pages), parentIndex: make([]int, 2*cfg.Pages), fine: make([]region, cfg.Pages),
		edges: make([]edge, 0, n*cfg.Rays), weights: make([]scalar, cfg.Pages), work: make([]task, n)}
	s.stats.Bytes = int(unsafe.Sizeof(*s)) + size(s.pages) + size(s.tiles) + size(s.buckets) + size(s.victims) + size(s.active) + size(s.view) + size(s.candidates) + size(s.parents) + size(s.parentIndex) + size(s.fine) + size(s.edges) + size(s.weights) + size(s.work)
	return s
}
func size[T any](v []T) int { var t T; return cap(v) * int(unsafe.Sizeof(t)) }
func axisOf(n vec) int {
	a := 0
	if matrix.Abs(n[1]) > matrix.Abs(n[a]) {
		a = 1
	}
	if matrix.Abs(n[2]) > matrix.Abs(n[a]) {
		a = 2
	}
	return a
}
func floor(x scalar) int32 { return int32(matrix.Floor(x)) }
func (s *Solver) coordinates(h Hit) (address, scalar, scalar) {
	a := axisOf(h.Normal)
	f := int32(a)
	if h.Normal[a] < 0 {
		f += 3
	}
	p := h.Position.Scale(1 / s.cfg.Spacing)
	x, y := p[(a+1)%3], p[(a+2)%3]
	return address{floor(x) >> 2, floor(y) >> 2, floor(p[a] + .5), int32(h.Instance), f}, x, y
}
func (s *Solver) bucket(k address) int { return int(k.hash() % uint32(len(s.buckets))) }
func (s *Solver) find(k address) int {
	for j := s.buckets[s.bucket(k)] - 1; j >= 0; j = s.pages[j].next - 1 {
		if s.pages[j].key == k {
			return j
		}
	}
	return -1
}
func (s *Solver) allocate(k address, visible bool) int {
	i := s.free
	if i == len(s.pages) {
		// The pool can fill halfway through discovery on a camera cut.
		// Build the list on the first overflow, even on that frame.
		if !s.victimsReady {
			s.prepareVictims()
		}
		for {
			if len(s.victims) == 0 {
				return -1
			}
			j := len(s.victims) - 1
			i = s.victims[j]
			s.victims = s.victims[:j]
			p := &s.pages[i]
			if p.seen == s.frame || p.last == s.frame || p.pinned == s.frame {
				continue
			}
			if !visible && p.last >= s.frame-3 {
				return -1
			}
			b := &s.buckets[s.bucket(p.key)]
			for *b != i+1 {
				b = &s.pages[*b-1].next
			}
			*b = p.next
			s.stats.Evicted++
			break
		}
	} else {
		s.free++
	}
	b := &s.buckets[s.bucket(k)]
	s.pages[i] = page{key: k, generation: s.pages[i].generation + 1, next: *b}
	*b = i + 1
	return i
}
func (s *Solver) request(h Hit, visible bool) int {
	k, x, y := s.coordinates(h)
	i := s.find(k)
	if i < 0 {
		i = s.allocate(k, visible)
	}
	if i < 0 {
		s.stats.Dropped++
		return -1
	}
	p := &s.pages[i]
	off := int(floor(x)&3) + side*int(floor(y)&3)
	slot := i*cells + off
	t := &s.tiles[slot]
	if p.mask&(1<<off) == 0 {
		p.mask |= 1 << off
		*t = patch{Sample: Sample{Position: h.Position, Normal: h.Normal, Albedo: h.Albedo, Instance: h.Instance}}
	} else if !s.compatible(h, t) {
		s.stats.Dropped++
		return -1
	}
	p.last = s.frame
	if visible {
		p.seen = s.frame
		t.visible = s.frame
	}
	return slot
}
func (s *Solver) compatible(h Hit, t *patch) bool {
	return t.Normal.Dot(h.Normal) > .85 && matrix.Abs(h.Position.Subtract(t.Position).Dot(t.Normal)) < s.cfg.Spacing*.25
}

// Sample the local tangent grid. Do not borrow from the other side of
// a wall or from a different instance at the same world coordinates.
func (s *Solver) Lookup(h Hit) (vec, bool) {
	if s.graph != nil {
		return s.graph.lookup(h)
	}
	k, x, y := s.coordinates(h)
	u, v := floor(x-.5), floor(y-.5)
	var sum vec
	var mass scalar
	for dy := range int32(2) {
		for dx := range int32(2) {
			a, b := u+dx, v+dy
			k.u, k.v = a>>2, b>>2
			i := s.find(k)
			if i < 0 {
				continue
			}
			off := int(a&3) + side*int(b&3)
			if s.pages[i].mask&(1<<off) == 0 {
				continue
			}
			t := &s.tiles[i*cells+off]
			if t.touched != s.frame || t.age == 0 || !s.compatible(h, t) {
				continue
			}
			w := (1 - matrix.Abs(x-.5-scalar(a))) * (1 - matrix.Abs(y-.5-scalar(b)))
			sum.AddAssign(t.Indirect.Scale(w))
			mass += w
		}
	}
	if mass <= 0 {
		return vec{}, false
	}
	return sum.Scale(1 / mass), true
}
func (s *Solver) Indirect(h Hit) vec { v, _ := s.Lookup(h); return v }
func (s *Solver) Samples(dst []Sample) []Sample {
	if s.graph != nil {
		return s.graph.samples(dst)
	}
	dst = dst[:0]
	for _, i := range s.active {
		if t := &s.tiles[i]; t.touched == s.frame {
			dst = append(dst, t.Sample)
		}
	}
	return dst
}
func (s *Solver) discover(c Camera) {
	s.discoverSubset(c, 1, 0)
}
func (s *Solver) discoverSubset(c Camera, stride, phase int) {
	s.discoverRect(c, stride, phase, 0, 0, s.cfg.Width, s.cfg.Height)
}
func (s *Solver) discoverRect(c Camera, stride, phase, x0, y0, width, height int) {
	w, h := s.cfg.Width, s.cfg.Height
	forward := c.Target.Subtract(c.Eye).Normal()
	right := forward.Cross(c.Up).Normal()
	up := right.Cross(forward)
	cx, cy := scalar(.5), scalar(.5)
	if c.Right != (vec{}) {
		right = c.Right
		up = c.Up
		cx, cy = c.CenterX, c.CenterY
	}
	spread := 2 * matrix.Tan(c.FovY*math.Pi/360)
	aspect := c.Aspect
	if aspect <= 0 {
		aspect = scalar(w) / scalar(h)
	}
	n := (width*height + stride - 1 - phase) / stride
	parallel(n, func(j int) {
		i := j*stride + phase
		if width != w || y0 != 0 {
			i = (i/width+y0)*w + x0 + i%width
		}
		x, y := (scalar(i%w)+.5)/scalar(w), (scalar(i/w)+.5)/scalar(h)
		d := forward.Add(right.Scale((x - cx) * spread * aspect)).Add(up.Scale((cy - y) * spread))
		hit, ok := s.scene.Trace(c.Eye, d, matrix.FloatMax)
		if !ok {
			hit.Instance = -1
		}
		s.view[i] = hit
	})
	s.stats.Discovery = n
}
