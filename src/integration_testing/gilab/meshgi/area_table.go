package meshgi

import (
	"math"
	"runtime"
	"sync"
	"unsafe"
)

// areaTable keeps the first visible endpoint of each unwarped disk bin.
// Rows belong to a fixed receiver set, screen and geometry revision. Only
// the lamp may change. Relight reuses its radiance workspace, so calls on
// the same table must be serialized.
type areaTable struct {
	Donors []Hit    // ID zero denotes an escaped or blocked direction
	Links  []uint32 // one donor ID per direction, in receiver-major order

	w        *Scene
	s        Screen
	revision uint64
	hits     []Hit
	weights  []scalar // shared across all rows, including escape bins
	direct   []vec
}

func (a *areaTable) Bytes() int {
	return int(unsafe.Sizeof(*a)) + size(a.hits) + size(a.Donors) + size(a.Links) + size(a.weights) + size(a.direct)
}

// Uniform barycentric subdivision. The two triangles of every interior
// parallelogram are distinct. A cell spans at most pitch along any edge,
// including after nonuniform placement scaling.
type areaCell struct {
	instance, triangle, side int
	i, j                     int
	upper                    bool
}

func areaCellAt(h Hit, n int) areaCell {
	u, v := h.U*scalar(n), h.V*scalar(n)
	i := min(n-1, max(0, int(u)))
	j := min(n-1-i, max(0, int(v)))
	upper := i+j+1 < n && (u-scalar(i))+(v-scalar(j)) > 1
	return areaCell{h.Instance, h.Triangle, h.Side, i, j, upper}
}

// Accumulate actual intersections. A centroid of the entire microtriangle
// could lie far from the part which was seen, especially at silhouettes.
type areaMean struct {
	position, rho [3]float64
	u, v          float64
	count         int
}

func (m *areaMean) add(h Hit) {
	for k := range 3 {
		m.position[k] += float64(h.Position[k])
		m.rho[k] += float64(h.Albedo[k])
	}
	m.u += float64(h.U)
	m.v += float64(h.V)
	m.count++
}

func (m *areaMean) write(h *Hit) {
	if m.count <= 1 {
		return
	}
	inv := 1 / float64(m.count)
	for k := range 3 {
		h.Position[k] = scalar(m.position[k] * inv)
		h.Albedo[k] = scalar(m.rho[k] * inv)
	}
	h.U, h.V = scalar(m.u*inv), scalar(m.v*inv)
	h.T = 0 // different receivers, no common ray parameter
}

func compileArea(w *Scene, s Screen, hits []Hit, n int, pitch scalar) *areaTable {
	return compileVisibleArea(w, s, hits, n, pitch, false)
}

func compileVisibleArea(w *Scene, s Screen, hits []Hit, n int, pitch scalar, guard bool) *areaTable {
	if n <= 0 || !(pitch >= 0) || uint64(n)*uint64(len(hits)) > math.MaxUint32 {
		panic("invalid area table dimensions")
	}
	a := &areaTable{w: w, s: s, revision: w.revision, hits: make([]Hit, len(hits)), Links: make([]uint32, len(hits)*n), weights: make([]scalar, n)}
	copy(a.hits, hits)
	d := areaDirectionGrid(&areaField{W: w, S: s}, n, false)
	// Cache subdivision counts only for triangles visited in this build.
	ids := make(map[areaCell]uint32)
	counts := make(map[[2]int]int)
	means := []areaMean{{}}
	a.Donors = []Hit{{}}
	if pitch == 0 {
		a.Donors = make([]Hit, 1, len(a.Links)+1)
	}
	// Bound scratch to 64K ray endpoints or a single longer row. Trace
	// in parallel, then reduce in row order for deterministic donor IDs.
	var original []Hit
	if guard {
		original = make([]Hit, len(a.Links))
	}
	rows := min(len(hits), max(1, 65536/n))
	raw := make([]Hit, rows*n)
	for first := 0; first < len(hits); first += rows {
		count := min(rows, len(hits)-first)
		workers := min(4, runtime.GOMAXPROCS(0), count)
		var group sync.WaitGroup
		for k := range workers {
			group.Go(func() {
				for row := k * count / workers; row < (k+1)*count/workers; row++ {
					d.integrate(hits[first+row], func(j int, b Hit, weight scalar) {
						raw[row*n+j] = b
						if first+row == 0 {
							a.weights[j] = weight
						}
					})
				}
			})
		}
		group.Wait()
		for i, h := range raw[:count*n] {
			if h.Side == 0 {
				continue
			}
			next := uint32(len(a.Donors))
			id := next
			if pitch > 0 {
				face := [2]int{h.Instance, h.Triangle}
				cuts := counts[face]
				if cuts == 0 {
					x, y, z := w.Triangle(h.Instance, h.Triangle)
					length := max(x.Subtract(y).Length(), y.Subtract(z).Length(), z.Subtract(x).Length())
					cuts = max(1, int(math.Ceil(float64(length)/float64(pitch))))
					counts[face] = cuts
				}
				key := areaCellAt(h, cuts)
				if index, ok := ids[key]; ok {
					id = index
				} else {
					ids[key] = id
					means = append(means, areaMean{})
				}
				means[id].add(h)
			}
			if id == next {
				a.Donors = append(a.Donors, h)
			}
			a.Links[first*n+i] = id
			if guard {
				original[first*n+i] = h
			}
		}
	}
	if pitch > 0 {
		for i := 1; i < len(a.Donors); i++ {
			means[i].write(&a.Donors[i])
		}
	}
	if guard {
		// A face may cross a partition. Require line of sight between
		// each original endpoint and its substitute. Keep the actual hit
		// for any rejected merge. No redistribution of mass.
		parallel(len(original), func(i int) {
			id := a.Links[i]
			if id == 0 || means[id].count == 1 {
				return
			}
			h := original[i]
			delta := h.Normal.Scale(offset)
			x, y := h.Position.Add(delta), a.Donors[id].Position.Add(delta)
			if !s.blocks(x, y) && (x == y || !w.Occluded(x, y.Subtract(x), 1)) {
				return
			}
			a.Links[i] = math.MaxUint32
		})
		for i, id := range a.Links {
			if id == math.MaxUint32 {
				a.Links[i] = uint32(len(a.Donors))
				a.Donors = append(a.Donors, original[i])
			}
		}
	}
	if cap(a.Donors) > len(a.Donors) {
		compact := make([]Hit, len(a.Donors))
		copy(compact, a.Donors)
		a.Donors = compact
	}
	a.direct = make([]vec, len(a.Donors))
	return a
}

func (a *areaTable) Relight(l Light, out []vec) {
	if a.w.revision != a.revision {
		panic("geometry changed, recompile area table")
	}
	if len(out) != len(a.hits) {
		panic("receiver count mismatch")
	}
	s := Solver{scene: a.w, Screen: a.s}
	parallel(len(a.Donors)-1, func(i int) { a.direct[i+1] = s.Direct(a.Donors[i+1], l) })
	n := len(a.weights)
	parallel(len(out), func(i int) {
		var sum vec
		for j, id := range a.Links[i*n : (i+1)*n] {
			sum.AddAssign(a.direct[id].Scale(a.weights[j]))
		}
		out[i] = sum.Multiply(a.hits[i].Albedo)
	})
}
