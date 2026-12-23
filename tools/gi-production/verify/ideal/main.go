// Copyright (c) 2015-present Brent Farris. MIT License.

// Command ideal integrates an isolated first-bounce contribution on Afterlight's
// authored geometry. It reads boxes on stdin and never loads engine packages.
package main

import (
	"encoding/json"
	"flag"
	"fmt"
	"log"
	"math"
	"math/rand/v2"
	"os"
	"sort"
)

type vec [3]float64
type signal [3]float64 // One scalar integral for each lamp position.
type box struct {
	name   string
	lo, hi vec
}

const (
	maxN      = 13
	eps       = 1e-10 // Open segment in parametric units.
	tolerance = .005
	black     = 1e-12
	luminance = .96 * (.2126*.91 + .7152*.065 + .0722*.022)
)

var lampZ = [3]float64{2.10, .85, 3.35}
var n int
var bilinear = flag.Bool("bilinear", false, "test one hardware-filtered square for each coplanar triangle pair")

type region struct {
	name         string
	axis, nx, ny int
	open         bool
}

var regions = []region{
	{"Plinth", 2, 20, 20, false},
	{"EastPier", 2, 28, 40, false},
	{"Atrium", 1, 40, 50, false},
	{"Control", 2, 20, 20, false},
	{"Control", 2, 20, 20, true},
}

func geometry() map[string]box {
	var parts []struct {
		Name         string
		Center, Size vec
	}
	if err := json.NewDecoder(os.Stdin).Decode(&parts); err != nil {
		log.Fatal(err)
	}
	scene := make(map[string]box)
	for _, p := range parts {
		b := box{name: p.Name}
		for k, c := range p.Center {
			b.lo[k], b.hi[k] = c-p.Size[k]/2, c+p.Size[k]/2
		}
		scene[p.Name] = b
	}
	if len(scene) != 23 {
		log.Fatal("expected 23 distinct Gallery boxes")
	}
	for _, name := range []string{"Vermilion", "Partition", "Plinth", "EastPier", "Atrium", "Control"} {
		if _, ok := scene[name]; !ok {
			log.Fatalf("missing %s", name)
		}
	}
	return scene
}

// Restrict t on a segment p + t*d to one closed slab.
func clip(p, d, lo, hi float64, a, b *float64) bool {
	if d == 0 {
		return lo <= p && p <= hi
	}
	l, r := (lo-p)/d, (hi-p)/d
	*a = max(*a, min(l, r))
	*b = min(*b, max(l, r))
	return *a <= *b
}

func clear(p, q vec, boxes []box) bool {
	for _, b := range boxes {
		a, z := eps, 1-eps
		if clip(p[0], q[0]-p[0], b.lo[0], b.hi[0], &a, &z) &&
			clip(p[1], q[1]-p[1], b.lo[1], b.hi[1], &a, &z) &&
			clip(p[2], q[2]-p[2], b.lo[2], b.hi[2], &a, &z) {
			return false
		}
	}
	return true
}

// A fixed panel row has constant X and Y. After clipping the first two
// slabs, each blocker covers an interval of the remaining Z coordinates.
// Project the near and far limits onto that row and mark the covered indices.
// The prefix sum at each node is the number of intersected opaque boxes.
type slab struct {
	box
	a, b float64
}

func candidates(p vec, panel box, boxes []box) []slab {
	var result []slab
	for _, b := range boxes {
		if b.name == panel.name || b.hi[1] < min(p[1], panel.lo[1]) || b.lo[1] > max(p[1], panel.hi[1]) ||
			b.hi[2] < min(p[2], panel.lo[2]) || b.lo[2] > max(p[2], panel.hi[2]) {
			continue
		}
		a, z := eps, 1-eps
		if clip(p[0], panel.hi[0]-p[0], b.lo[0], b.hi[0], &a, &z) {
			result = append(result, slab{b, a, z})
		}
	}
	return result
}

func blockedRow(p vec, y float64, nodes []float64, blocks []slab, delta []int) {
	for i := range delta {
		delta[i] = 0
	}
	for _, b := range blocks {
		a, t := b.a, b.b
		if !clip(p[1], y-p[1], b.lo[1], b.hi[1], &a, &t) {
			continue
		}
		l, r := b.lo[2]-p[2], b.hi[2]-p[2]
		lo := p[2] + min(l/a, l/t)
		hi := p[2] + max(r/a, r/t)
		if lo > nodes[len(nodes)-1] || hi < nodes[0] {
			continue
		}
		delta[sort.SearchFloat64s(nodes, lo)]++
		delta[sort.Search(len(nodes), func(i int) bool { return nodes[i] > hi })]--
	}
}

type rule struct {
	size  int
	gauss bool
}

// Two Gauss-Legendre nodes per composite cell have equal area weights.
func (q rule) nodes(lo, hi float64) []float64 {
	x := make([]float64, q.size)
	for i := range x {
		t := float64(i) + .5
		if q.gauss {
			t = float64(2*(i/2)+1) + float64(2*(i%2)-1)/math.Sqrt(3)
		}
		x[i] = lo + (hi-lo)*t/float64(q.size)
	}
	return x
}

type integral struct {
	panel     box
	y, z      []float64
	flux      []signal
	obstacles []box
}

// Compute the lamp-to-panel segment independently with full 3D slab tests.
// Cache only quadrature weights for the fixed panel, shared across receivers.
func prepare(q rule, panel box, scene []box, owner string) integral {
	var f integral
	f.panel = panel
	f.y = q.nodes(panel.lo[1], panel.hi[1])
	f.z = q.nodes(panel.lo[2], panel.hi[2])
	var lampBoxes []box
	for _, b := range scene {
		if b.name != panel.name {
			lampBoxes = append(lampBoxes, b)
		}
		if b.name != owner {
			f.obstacles = append(f.obstacles, b)
		}
	}
	area := (panel.hi[1] - panel.lo[1]) * (panel.hi[2] - panel.lo[2]) / float64(q.size*q.size)
	f.flux = make([]signal, q.size*q.size)
	for k, z := range lampZ {
		l := vec{-3, 2.35, z}
		dx := l[0] - panel.hi[0]
		if dx <= 0 || l[1] <= panel.lo[1] || l[1] >= panel.hi[1] || z <= panel.lo[2] || z >= panel.hi[2] {
			log.Fatal("lamp must illuminate only the +X panel face")
		}
		for i, y := range f.y {
			dy := l[1] - y
			for j, u := range f.z {
				point := vec{panel.hi[0], y, u}
				if !clear(l, point, lampBoxes) {
					continue
				}
				dz := l[2] - u
				d2 := dx*dx + dy*dy + dz*dz
				d := math.Sqrt(d2)
				f.flux[i*q.size+j][k] = area * 12 * dx / (d * (1 + .05*d + .45*d2) * math.Pi * math.Pi)
			}
		}
	}
	return f
}

func (f *integral) evaluate(p vec, axis int) signal {
	var sum signal
	dx := p[0] - f.panel.hi[0]
	if dx <= 0 {
		return sum
	}
	blocks := candidates(p, f.panel, f.obstacles)
	delta := make([]int, len(f.z)+1)
	for i, y := range f.y {
		dy := y - p[1]
		if axis == 1 && dy <= 0 {
			continue
		}
		blockedRow(p, y, f.z, blocks, delta)
		row := f.flux[i*len(f.z):]
		depth := 0
		for j, z := range f.z {
			depth += delta[j]
			if depth != 0 {
				continue
			}
			dz := z - p[2]
			facing := dz
			if axis == 1 {
				facing = dy
			}
			if facing <= 0 {
				continue
			}
			d2 := dx*dx + dy*dy + dz*dz
			// Each cosine contributes one distance in the denominator.
			weight := dx * facing / (d2 * d2)
			for k := range sum {
				sum[k] += weight * row[j][k]
			}
		}
	}
	return sum
}

// Compare a sparse selection of the projected shadow intervals against
// scalar segment tests, including boxes rejected by the broad phase.
func (f *integral) checkVisibility(points []sample) {
	delta := make([]int, len(f.z)+1)
	var blockers []box
	for _, b := range f.obstacles {
		if b.name != f.panel.name {
			blockers = append(blockers, b)
		}
	}
	for i := 0; i < len(points); i += 31 {
		p := points[i].p
		blocks := candidates(p, f.panel, f.obstacles)
		for row := 0; row < len(f.y); row += 23 {
			y := f.y[row]
			blockedRow(p, y, f.z, blocks, delta)
			count := 0
			for j, z := range f.z {
				count += delta[j]
				if j%19 == 0 {
					q := vec{f.panel.hi[0], y, z}
					if clear(p, q, blockers) != (count == 0) {
						log.Fatalf("visibility mismatch between %v and %v", p, q)
					}
				}
			}
		}
	}
}

type face struct {
	region
	owner box
}

func (f face) point(u, v float64) vec {
	p := f.owner.hi
	p[0] = f.owner.lo[0] + u*(f.owner.hi[0]-f.owner.lo[0])
	k := 3 - f.axis
	p[k] = f.owner.lo[k] + v*(f.owner.hi[k]-f.owner.lo[k])
	return p
}

type sample struct {
	u, v float64
	p    vec
}

// A buried comparison point is outside the exposed receiver domain.
// A shadowed but exposed point is retained regardless of illumination.
func (f face) samples(scene []box) []sample {
	rng := rand.New(rand.NewPCG(20261223, 1))
	var result []sample
	for j := range f.ny {
	stratum:
		for i := range f.nx {
			u := (float64(i) + rng.Float64()) / float64(f.nx)
			v := (float64(j) + rng.Float64()) / float64(f.ny)
			p := f.point(u, v)
			above := p
			above[f.axis] += 1e-9
			for _, b := range scene {
				if b.name != f.name &&
					b.lo[0] <= above[0] && above[0] <= b.hi[0] &&
					b.lo[1] <= above[1] && above[1] <= b.hi[1] &&
					b.lo[2] <= above[2] && above[2] <= b.hi[2] {
					continue stratum
				}
			}
			result = append(result, sample{u, v, p})
		}
	}
	return result
}

// A positive-Y OBJ face swaps the X and Z local axes. Both fan triangles
// together still form a square lattice with positive-slope cell diagonals.
type lattice [maxN + 1][maxN + 1]signal
type chart struct{ lower, upper lattice }

func (f face) populate(integrator *integral) chart {
	var c chart
	for i := 0; i <= n; i++ {
		for j := 0; j <= n; j++ {
			var a, b vec
			if i >= j {
				e := 0.
				if i == n || j == 0 || i == j {
					e = .01
				}
				a = f.point((float64(i)+2*e)/(float64(n)+3*e), (float64(j)+e)/(float64(n)+3*e))
				c.lower[i][j] = integrator.evaluate(a, f.axis)
			}
			if j >= i {
				e := 0.
				if j == n || i == 0 || i == j {
					e = .01
				}
				b = f.point((float64(i)+e)/(float64(n)+3*e), (float64(j)+2*e)/(float64(n)+3*e))
				c.upper[i][j] = integrator.evaluate(b, f.axis)
			}
			if i == j && clear(a, b, integrator.obstacles) {
				for k := range lampZ {
					mean := .5 * (c.lower[i][j][k] + c.upper[i][j][k])
					c.lower[i][j][k], c.upper[i][j][k] = mean, mean
				}
			}
		}
	}
	return c
}

func (c *chart) at(u, v float64) signal {
	grid := &c.lower
	if u < v {
		grid = &c.upper
	}
	x, y := float64(n)*u, float64(n)*v
	i, j := min(n-1, int(x)), min(n-1, int(y))
	dx, dy := x-float64(i), y-float64(j)
	if *bilinear {
		// Four taps centered on lattice nodes. A blocked seam cannot
		// share a single value and must never silently pick a side.
		tap := func(a, b int) signal {
			if a == b && c.lower[a][b] != c.upper[a][b] {
				log.Fatalf("distinct seam values at (%d,%d) prohibit a shared chart", a, b)
			}
			if a < b {
				return c.upper[a][b]
			}
			return c.lower[a][b]
		}
		a, b, d, e := tap(i, j), tap(i+1, j), tap(i, j+1), tap(i+1, j+1)
		var out signal
		for k := range out {
			out[k] = (1-dy)*((1-dx)*a[k]+dx*b[k]) + dy*((1-dx)*d[k]+dx*e[k])
		}
		return out
	}
	side := grid[i+1][j]
	if dx < dy {
		side = grid[i][j+1]
	}
	var out signal
	for k := range out {
		out[k] = (1-max(dx, dy))*grid[i][j][k] + math.Abs(dx-dy)*side[k] + min(dx, dy)*grid[i+1][j+1][k]
	}
	return out
}

type result struct{ direct, chart signal }

func (f face) solve(q rule, scene []box, panel box, points []sample) []result {
	integral := prepare(q, panel, scene, f.name)
	integral.checkVisibility(points)
	c := f.populate(&integral)
	values := make([]result, len(points))
	for i, s := range points {
		values[i] = result{integral.evaluate(s.p, f.axis), c.at(s.u, s.v)}
	}
	return values
}

type score struct {
	energy, brightness, relative, deficit, excess float64
	peakRGB, p95Y, maxY                           float64
	maeRGB, worst                                 vec
}

func measure(values []result, points []sample, k int) score {
	var s score
	var estimate float64
	errors := make([]float64, len(values))
	for i, p := range values {
		a, b := p.direct[k], p.chart[k]
		if !(min(a, b) >= 0) || math.IsInf(max(a, b), 1) {
			log.Fatal("invalid energy")
		}
		s.energy += a
		estimate += b
		s.peakRGB = max(s.peakRGB, .96*.91*max(a, b))
		s.deficit += max(0, a-b)
		s.excess += max(0, b-a)
		errors[i] = luminance * math.Abs(a-b)
		if errors[i] > s.maxY {
			s.maxY = errors[i]
			s.worst = points[i].p
		}
	}
	sort.Float64s(errors)
	s.p95Y = errors[(95*len(errors)-1)/100]
	s.maeRGB = vec{.91, .065, .022}
	for i := range s.maeRGB {
		s.maeRGB[i] *= .96 * (s.deficit + s.excess) / float64(len(values))
	}
	if s.energy > 0 {
		s.brightness = estimate / s.energy
		s.deficit /= s.energy
		s.excess /= s.energy
		s.relative = s.deficit + s.excess
	}
	return s
}

func (s score) pass() bool {
	return s.energy > 0 && s.relative <= .15 && s.brightness >= .95 && s.brightness <= 1.05
}

func drift(other, fine []result, k int, energy float64) (reference, chart float64) {
	for i, s := range fine {
		reference += math.Abs(s.direct[k] - other[i].direct[k])
		chart += math.Abs(s.chart[k] - other[i].chart[k])
	}
	return reference / energy, chart / energy
}

func report(name string, k int, sealed bool, points []sample, mid, gauss, fine []result) bool {
	m, g, s := measure(mid, points, k), measure(gauss, points, k), measure(fine, points, k)
	fmt.Printf("%s lampZ=%.2f ", name, lampZ[k])
	if sealed {
		ok := max(m.peakRGB, g.peakRGB, s.peakRGB) <= black
		fmt.Printf("maxRGB(mid,gauss,fine)=[%.8g %.8g %.8g] sealedPass=%t\n", m.peakRGB, g.peakRGB, s.peakRGB, ok)
		return ok
	}
	if s.energy == 0 {
		fmt.Println("MISS no positive reference")
		return false
	}
	mr, mc := drift(mid, fine, k, s.energy)
	gr, gc := drift(gauss, fine, k, s.energy)
	status := "PASS"
	if max(mr, mc, gr, gc) > tolerance || m.pass() != s.pass() || g.pass() != s.pass() {
		status = "UNRESOLVED"
	} else if !s.pass() {
		status = "MISS"
	}
	fmt.Printf("%s meanY=%.8g brightness=%.5f absErr=%.5f deficit=%.5f excess=%.5f\n", status,
		s.energy*luminance/float64(len(points)), s.brightness, s.relative, s.deficit, s.excess)
	fmt.Printf("  drift(ref,chart) mid=[%.7g %.7g] gauss=[%.7g %.7g] coarsePass=[%t %t]\n", mr, mc, gr, gc, m.pass(), g.pass())
	fmt.Printf("  maeRGB=%.7g p95Y=%.7g maxY=%.7g at=%.6g\n", s.maeRGB, s.p95Y, s.maxY, s.worst)
	return status == "PASS"
}

func main() {
	flag.IntVar(&n, "n", 6, "uniform triangle subdivisions for the ideal chart")
	adaptive := flag.Bool("adaptive", false, "derive each box face's level from triangle area")
	flag.Parse()
	if n != 6 && n != maxN {
		log.Fatal("choose the original or maximum budgeted chart")
	}
	fmt.Println("subdivisions", n)
	data := geometry()
	panel := data["Vermilion"]
	failures := 0
	for _, r := range regions {
		f := face{r, data[r.name]}
		if *adaptive {
			// Each exposed box side has a pair of matching right triangles.
			// Compute their area independently of the renderer's mesh order.
			area := .5
			for axis := range 3 {
				if axis != r.axis {
					area *= data[r.name].hi[axis] - data[r.name].lo[axis]
				}
			}
			switch {
			case area < .25:
				n = 2
			case area < 2:
				n = 4
			case area <= 12:
				n = 6
			default:
				n = maxN
			}
			fmt.Printf("adaptive %s triangle area %.5f n=%d\n", r.name, area, n)
		}
		name := r.name
		if r.open {
			name += "Open"
		}
		var scene []box
		for _, obj := range data {
			if r.open && obj.name == "Partition" {
				obj.lo[1] += 10
				obj.hi[1] += 10
			}
			scene = append(scene, obj)
		}
		points := f.samples(scene)
		if len(points) == 0 {
			log.Fatalf("no exposed samples on %s", name)
		}
		fmt.Printf("%s samples=%d buried=%d\n", name, len(points), r.nx*r.ny-len(points))
		mid := f.solve(rule{256, false}, scene, panel, points)
		gauss := f.solve(rule{256, true}, scene, panel, points)
		fine := f.solve(rule{512, false}, scene, panel, points)
		for k := range lampZ {
			if !report(name, k, r.name == "Control" && !r.open, points, mid, gauss, fine) {
				failures++
			}
		}
	}
	fmt.Printf("Missed or unresolved cases: %d / %d\n", failures, len(regions)*len(lampZ))
	if failures != 0 {
		os.Exit(1)
	}
}
