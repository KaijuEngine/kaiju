// Copyright (c) 2015-present Brent Farris. MIT License.

package charts

import (
	"math"
	"os"
	"testing"

	"kaijuengine.com/matrix"
	"kaijuengine.com/rendering/gi/firsthit"
)

// An optimistic CPU capacity screen. An 8x8 or 4x4 patch stores four
// incident colors. A subdivided 4x4 stores all sixteen. Only the 2x2
// leaves that could not certify coverage need pixel assignment. The
// independent audits below never repair a decision or change the counts.
type patchDemand struct {
	clean, mixed, missing, guarded, sky                                                       [3]int // 8, 4 and 2 pixel sides
	hits, certified, fallback, texels, anchors, primary, secondary, private, listed, overflow int
	checks, links, unsafe, blocked, far                                                       int
}

type patchOracle struct {
	r              *visibleRaster
	s              *visibleSupport
	g              *guardProbe
	v              *firsthit.Requests
	mates, entries []uint32
	axes           []primitiveAddress
	base           []int
	fixed          []matrix.Vec3
	used           []bool
	seen           []bool
	left           []int
	d              patchDemand
	inputBytes     int
}

func newPatchOracle(t *testing.T, dir, name string) *patchOracle {
	parts := visibleParts(t, dir, name)
	faces, donors := visibleDonors(t, dir, name, parts)
	layout, err := BuildCompact(parts, 512, 256, 4)
	if err != nil {
		t.Fatal(err)
	}
	p := &patchOracle{r: newVisibleRaster(t, parts, layout), s: newVisibleSupport(t, parts, layout), g: makeGuardProbe(t, parts, layout)}
	p.s.detail = newVisibleDetail(t, parts, layout)
	p.inputBytes = (36*len(faces)+15)&^15 + 64*len(parts)
	p.mates, err = PlanarMates(parts, layout)
	if err != nil {
		t.Fatal(err)
	}
	v, words, err := firsthit.PrepareRequests(faces, firstMaterials(donors), p.g.words, visibleWidth, visibleHeight, 256)
	if err != nil {
		t.Fatal(err)
	}
	if err = v.AnchorRequests(faces, words); err != nil {
		t.Fatal(err)
	}
	p.v = v
	p.entries = words[v.Camera[11]:][:v.Bins]
	p.fixed = make([]matrix.Vec3, v.Bins)
	p.used = make([]bool, v.Bins)
	p.seen = make([]bool, len(p.r.owner))
	for i, f := range p.r.faces {
		a := newPrimitiveAddress(f)
		row := words[int(v.Camera[7])+12*i:]
		if int(row[7]) != a.cols || int(row[11]) != a.rows {
			t.Fatal("grid mismatch", i)
		}
		p.axes = append(p.axes, a)
		p.base = append(p.base, int(row[3])-v.Nearest)
	}
	for i, entry := range p.entries {
		if entry>>16 != 0 {
			p.fixed[i] = anchorExpected(p.r.faces[entry&65535], entry)
		}
	}
	return p
}

func (p *patchOracle) point(j int) matrix.Vec3 {
	r := p.r
	ray := r.x[j%visibleWidth].Add(r.y[j/visibleWidth])
	q := r.view.origin.Add(ray.Scale(r.depth[j]))
	return matrix.NewVec3(q[0], q[1], q[2])
}

// Pixel-center rays intersect the same front-facing plane at positive
// depth. Thus the interior points lie in the convex hull of the corners.
// Every possible reconstruction segment lies inside that hull extended
// by its tap. Certify a single separating axis for the *whole* hull for
// each finite cut and a single exterior half-space for each prism.
// Testing only the four segments misses blockers inside the perimeter.
func (p *patchOracle) clearHull(face uint32, h [5]matrix.Vec3) bool {
	if len(p.s.cuts[face]) != 0 {
		c := p.s.layout.Charts[p.s.layout.FaceChart[face]]
		var uv [5]patchPoint
		lo, hi := patchPoint{math.Inf(1), math.Inf(1)}, patchPoint{math.Inf(-1), math.Inf(-1)}
		for i, q := range h {
			x := c.Texel(q)
			for k := range 2 {
				uv[i][k] = float64(x[k])
				lo[k], hi[k] = min(lo[k], uv[i][k]), max(hi[k], uv[i][k])
			}
		}
		// Exceed both the original span margin and packed guard padding.
		const pad = .001
		for _, e := range p.s.cuts[face] {
			if min(e.a[0], e.b[0]) > hi[0]+pad || max(e.a[0], e.b[0]) < lo[0]-pad ||
				min(e.a[1], e.b[1]) > hi[1]+pad || max(e.a[1], e.b[1]) < lo[1]-pad {
				continue
			}
			x, y := e.a[1]-e.b[1], e.b[0]-e.a[0]
			minD, maxD := math.Inf(1), math.Inf(-1)
			for _, q := range uv {
				d := x*(q[0]-e.a[0]) + y*(q[1]-e.a[1])
				minD, maxD = min(minD, d), max(maxD, d)
			}
			margin := pad * (math.Abs(x) + math.Abs(y))
			if !(minD > margin || maxD < -margin) {
				return false
			}
		}
	}
prisms:
	for _, prism := range p.s.detail.rows[face] {
		for i, n := range prism.n {
			all := true
			for _, q := range h {
				if !(visibleWorld(q).Dot(n) > prism.b[i]+.0001) {
					all = false
					break
				}
			}
			if all {
				continue prisms
			}
		}
		return false
	}
	return true
}

func (p *patchOracle) certify(face uint32, bin int, h [5]matrix.Vec3) bool {
	p.d.checks++
	h[4] = p.fixed[bin]
	for _, q := range h[:4] {
		if !(q.Subtract(h[4]).LengthSquared() < .24999*.24999) {
			return false
		}
	}
	other := p.entries[bin] & 65535
	return p.clearHull(face, h) && (face == other || p.mates[face] == other+1 && p.clearHull(other, h))
}

func (p *patchOracle) audit(face, other uint32, x, q matrix.Vec3) {
	if x == q {
		return
	}
	p.d.links++
	if !(x.Subtract(q).LengthSquared() <= .0625) {
		p.d.far++
	}
	if !p.g.canShare(face, x, q) || anchorCrosses(p.s, face, x, q) ||
		(face != other && (p.mates[face] != other+1 || !p.g.canShare(other, x, q) || anchorCrosses(p.s, other, x, q))) {
		p.d.unsafe++
	}
	if secondaryBlocked(p.s, face, x, q) {
		p.d.blocked++
	}
}

func (p *patchOracle) activate(bin int) {
	if !p.used[bin] {
		p.used[bin] = true
		p.d.anchors++
	}
}

// Each published corner uses its own fixed bin and up to three
// same-plane bilinear neighbors. Require the primary even if the other
// taps are clear. Exclude unsupported optional taps before normalization.
// Audit the entire union against every pixel, including zero weights.
func (p *patchOracle) certifyBlock(start, n, level int, face uint32) bool {
	var hull [5]matrix.Vec3
	for i, j := range [4]int{start, start + n - 1, start + (n-1)*visibleWidth, start + (n-1)*(visibleWidth+1)} {
		hull[i] = p.point(j)
	}
	var bins [20]int
	count := 0
	admit := func(bin int) bool {
		if p.entries[bin]>>16 == 0 {
			return false
		}
		for _, b := range bins[:count] {
			if b == bin {
				return true
			}
		}
		if !p.certify(face, bin, hull) {
			return false
		}
		bins[count] = bin
		count++
		return true
	}
	a := p.axes[face]
	for _, q := range hull[:4] {
		b, _ := a.bin(q)
		if p.entries[p.base[face]+b]>>16 == 0 {
			p.d.missing[level]++
			return false
		}
		if !admit(p.base[face] + b) {
			p.d.guarded[level]++
			return false
		}
	}
	for _, q := range hull[:4] {
		d := q.Subtract(a.o)
		y0 := int(math.Floor(float64(4*d.Dot(a.v) - .5)))
		for y := y0; y <= y0+1; y++ {
			f, row := face, y
			if row == -1 && p.mates[f] != 0 {
				f, row = p.mates[f]-1, 0
			}
			b := p.axes[f]
			if row < 0 || row >= b.rows {
				continue
			}
			x0 := int(math.Floor(float64(4*q.Subtract(b.o).Dot(b.u) - .5)))
			for x := x0; x <= x0+1; x++ {
				if x >= 0 && x < b.cols {
					admit(p.base[f] + row*b.cols + x)
				}
			}
		}
	}
	for _, bin := range bins[:count] {
		p.activate(bin)
	}
	for y := range n {
		for x := range n {
			j := start + y*visibleWidth + x
			q := p.point(j)
			for _, bin := range bins[:count] {
				p.audit(face, p.entries[bin]&65535, q, p.fixed[bin])
			}
			p.seen[j] = true
		}
	}
	p.d.clean[level]++
	p.d.certified += n * n
	return true
}

func (p *patchOracle) block(start, n, level int) {
	id := p.r.owner[start]
	uniform := true
check:
	for y := range n {
		for x := range n {
			if p.r.owner[start+y*visibleWidth+x] != id {
				uniform = false
				break check
			}
		}
	}
	if !uniform {
		p.d.mixed[level]++
	} else if id == 0 {
		p.d.sky[level]++
		return
	} else if p.certifyBlock(start, n, level, id-1) {
		if n >= 4 {
			p.d.texels += 4
		}
		return
	}
	if n == 4 {
		p.d.texels += 16
	}
	if n > 2 {
		for _, delta := range [4]int{0, n / 2, (n / 2) * visibleWidth, (n / 2) * (visibleWidth + 1)} {
			p.block(start+delta, n/2, level+1)
		}
		return
	}
	for _, j := range [4]int{start, start + 1, start + visibleWidth, start + visibleWidth + 1} {
		if p.r.owner[j] != 0 {
			p.left = append(p.left, j)
		}
	}
}

// Only failed leaves elect nearest covered pixels. Reuse already
// activated fixed anchors, then try a bounded secondary on the rejected
// side, then charge one private solve per remaining pixel.
func (p *patchOracle) exceptions() {
	type candidate struct {
		j, bin int
		score  uint32
	}
	queue := make([]candidate, 0, len(p.left))
	winners := make([]uint32, p.v.Bins)
	for i := range winners {
		winners[i] = requestClear
	}
	for _, j := range p.left {
		p.seen[j] = true
		face := p.r.owner[j] - 1
		b, d := p.axes[face].bin(p.point(j))
		b += p.base[face]
		score := uint32(min(4094, d*8188))<<20 | uint32(j)
		winners[b] = min(winners[b], score)
		queue = append(queue, candidate{j, b, score})
	}
	p.d.fallback = len(queue)
	for pass := range 2 {
		next := queue[:0]
		for _, c := range queue {
			b := c.bin
			j := int(winners[b] & 0xfffff)
			x, q := p.point(c.j), p.point(j)
			face := p.r.owner[c.j] - 1
			fixed := pass == 0 && (p.used[b] || p.entries[b]>>16 != 0 && p.g.canShare(face, q, p.fixed[b]))
			if fixed {
				p.activate(b)
				q = p.fixed[b]
			} else if c.j == j {
				if pass == 0 {
					p.d.primary++
				} else {
					p.d.secondary++
				}
			}
			if x == q || p.g.canShare(face, x, q) {
				p.audit(face, face, x, q)
				continue
			}
			if pass == 0 && p.g.canShare(face, x, x) {
				if len(next) < firsthit.MaxQueries {
					next = append(next, c)
					continue
				}
				p.d.overflow++
			}
			p.d.private++
		}
		if pass == 0 {
			p.d.listed = len(next)
			for i := range winners {
				winners[i] = requestClear
			}
			for _, c := range next {
				winners[c.bin] = min(winners[c.bin], c.score)
			}
			queue = next
		}
	}
}

func TestVisiblePatches(t *testing.T) {
	const budget = 32_000_000 // BUDGET.md uses decimal MB.
	dir := os.Getenv("KAIJU_GI_CHART_INPUT")
	if dir == "" || matrix.FloatBits != 32 {
		t.Skip("requires public FP32 chartcheck inputs")
	}
	ticks := []int{12, 61}
	if os.Getenv("KAIJU_GI_PATCH_FULL") == "1" {
		ticks = visibleTourSparse[:]
	}
	for _, name := range []string{"nocturne", "gallery", "textured"} {
		t.Run(name, func(t *testing.T) {
			p := newPatchOracle(t, dir, name)
			var results []patchDemand
			var peak, peakTick, maxFallback, maxBytes int
			for _, tick := range ticks {
				p.r.project(t, visibleTourView(name, tick))
				clear(p.used)
				clear(p.seen)
				p.left = p.left[:0]
				p.d = patchDemand{}
				for y := 0; y < visibleHeight; y += 8 {
					for x := 0; x < visibleWidth; x += 8 {
						p.block(y*visibleWidth+x, 8, 0)
					}
				}
				p.exceptions()
				for j, id := range p.r.owner {
					if (id != 0) != p.seen[j] {
						t.Fatal("coverage mismatch", tick, j, id)
					}
					if id != 0 {
						p.d.hits++
					}
				}
				d := p.d
				sites := d.anchors + d.primary + d.secondary + d.private
				if sites > peak {
					peak, peakTick = sites, tick
				}
				maxFallback = max(maxFallback, d.fallback)
				// One R32 directory entry per 4x4, one RGBA16F sample per
				// published texel. Model a separate R32_UINT owner image,
				// D32 depth and same expanded vertex stream. Retain both
				// old working planes for exception metadata, ID lists and
				// scratch. Excludes allocator alignment, pipeline, lifetime
				// overlap, CPU mirrors and tile-generation temporaries.
				pixels := len(p.r.owner)
				publication := 4*(pixels/16) + 8*d.texels
				total := 4*p.v.Size + 8*pixels + p.inputBytes + publication
				maxBytes = max(maxBytes, total)
				t.Logf("tick %d [8 4 2] certified %v mixed %v absent anchor %v guarded %v sky %v. pixels certified %d fallback %d/%d (%.3f%%), hull checks %d", tick, d.clean, d.mixed, d.missing, d.guarded, d.sky, d.certified, d.fallback, d.hits, 100*float64(d.fallback)/float64(max(d.hits, 1)), d.checks)
				t.Logf("tick %d sites %d fixed %d covered %d secondary %d private %d list %d overflow %d. %d links unsafe %d blocked %d distant %d, texels %d publication %d B modeled GPU %d B", tick, sites, d.anchors, d.primary, d.secondary, d.private, d.listed, d.overflow, d.links, d.unsafe, d.blocked, d.far, d.texels, publication, total)
				if total > budget {
					// This is a retained negative capacity control. The test
					// verifies coverage and reports the architecture verdict separately.
					t.Logf("reject patch storage at tick %d: modeled %d B exceeds %d B by %d B before excluded costs", tick, total, budget, total-budget)
				}
				if d.hits == 0 || d.certified+d.fallback != d.hits || d.unsafe+d.blocked+d.far != 0 || sites > firsthit.MaxQueries {
					t.Errorf("reject patch screen at %d", tick)
				}
				results = append(results, d)
			}
			if len(results) == len(visibleTourSparse) {
				for i := range 3 {
					if results[i] != results[len(results)-3+i] {
						t.Error("inconsistent return", i)
					}
				}
			}
			t.Logf("peak sites %d at %d, fallback %d, modeled %d B, excess %d B", peak, peakTick, maxFallback, maxBytes, max(0, maxBytes-budget))
		})
	}
}
