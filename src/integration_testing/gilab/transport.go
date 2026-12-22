package gilab

import (
	"context"
	"math"
	"runtime"
	"sync"
	"time"

	"kaijuengine.com/matrix"
)

const bounces = 5

type layers [bounces + 1]vec

func (l layers) sum(n int, only bool) vec {
	c := l[n]
	if !only {
		for i := 0; i < n; i++ {
			c = c.Add(l[i])
		}
	}
	return c
}
func luminance(c vec) scalar { return c.Dot(vec{.2126, .7152, .0722}) }

func (l emitter) sample(u, v scalar) vec {
	q := l.center
	q[l.u] += (u - .5) * l.width
	q[l.v] += (v - .5) * l.height
	return q
}

// Uniform area sampling with explicit visibility. The returned radiance
// already includes the receiver's Lambertian reflectance / pi.
func (w *world) direct(h hit, u, v scalar) vec {
	f := &w.faces[h.face]
	p := f.offset(h.pos)
	value, _ := w.directSegment(f, p, w.light.sample(u, v).Subtract(p))
	return value
}

// Return the blocking rectangle as a hint. The reference tracer never
// consults a hint and still traces every eligible segment independently.
func (w *world) directSegment(f *face, p, d vec) (vec, int) {
	l := w.light
	a := d[f.axis] * f.sign
	b := -d.Dot(l.normal)
	if a <= .001 || b <= 0 {
		return vec{}, -1
	}
	// A moving shadow must never seed a static face hint.
	if w.shutter.active && w.shutter.blocks(p, d, .99999) {
		return vec{}, -1
	}
	if id := w.trace(p, d, .99999).face; id >= 0 {
		return vec{}, id
	}
	r2 := d.Dot(d)
	gain := a * b * l.width * l.height / (math.Pi * r2 * r2)
	if l.spot {
		gain *= min(1, max(0, (b/matrix.Sqrt(r2)-.96)*40))
	}
	return l.power.Multiply(f.rho).Scale(gain), -1
}

func (w *world) emitted(h hit) vec {
	l := w.light
	d := h.pos.Subtract(l.center)
	if matrix.Abs(d[l.u]) < l.width/2 && matrix.Abs(d[l.v]) < l.height/2 && matrix.Abs(d[3-l.u-l.v]) < .002 {
		return l.power
	}
	return vec{}
}

// Stratify across both axes to avoid bands in penumbrae. Rotate the
// pattern per pixel, retaining fixed patch samples for the inspector.
func areaUV(i, samples int, a, b scalar) (scalar, scalar) {
	return (scalar(i) + a) / scalar(samples), (scalar((i*19)%samples) + b) / scalar(samples)
}
func (w *world) area(h hit, samples int, seed uint32) vec {
	var sum vec
	a, b := scalar(.5), scalar(.5)
	if seed != 0 {
		r := rng(seed * 2654435769)
		a, b = r.next(), r.next()
	}
	for i := range samples {
		u, v := areaUV(i, samples, a, b)
		sum = sum.Add(w.direct(h, u, v))
	}
	return sum.Scale(1 / scalar(samples))
}

// Cosine sampling cancels the cosine and pi in diffuse transport, so
// each ray has weight 1/N. Escapes still count in the denominator.
func hemisphere(f face, u, v scalar) vec {
	r := matrix.Sqrt(u)
	phi := 2 * math.Pi * v
	var d vec
	d[f.axis] = f.sign * matrix.Sqrt(1-u)
	d[f.u] = r * matrix.Cos(phi)
	d[f.v] = r * matrix.Sin(phi)
	return d
}

type solution struct {
	*world
	transport            *world
	opts                 settings
	values               []layers
	targets              []int32
	origins              []hit
	covered              []bool
	buildTime, solveTime time.Duration
}

func (s *solution) directionSample(i, k int) (vec, vec) {
	h := s.origins[i]
	f := s.faces[h.face]
	p := f.offset(h.pos)
	// A rotated golden-angle spiral. Replay exactly the same sample for inspection.
	rot := scalar(uint32(i)*2654435769) / 4294967296
	d := hemisphere(f, (scalar(k)+.5)/scalar(s.opts.samples), rot+scalar(k)*.61803399)
	return p, d
}

func (s *solution) ray(i, k int) (vec, hit) {
	p, d := s.directionSample(i, k)
	end := s.world
	if s.doorStart >= 0 && s.origins[i].face < s.doorStart {
		end = s.transport
	}
	q := end.trace(p, d, 100)
	if q.face < 0 {
		t := scalar(4)
		if d[2] < 0 {
			t = -p[2] / d[2]
		}
		q.pos = p.Add(d.Scale(t))
	}
	return p, q
}
func (s *solution) links(i int) []int32 {
	return s.targets[i*s.opts.samples : (i+1)*s.opts.samples]
}

func parallel(n int, fn func(int)) {
	var group sync.WaitGroup
	workers := min(n, 12, runtime.GOMAXPROCS(0))
	for j := range workers {
		group.Go(func() {
			for i := j; i < n; i += workers {
				fn(i)
			}
		})
	}
	group.Wait()
}
func patchLayout(o settings) *solution {
	w := fixture(o)
	s := &solution{world: w, transport: w, opts: o, values: make([]layers, w.count), origins: make([]hit, w.count)}
	if o.stale && w.doorStart >= 0 {
		open := o
		open.closed = false
		s.transport = fixture(open)
	}
	s.covered = make([]bool, w.count)
	for j, f := range w.faces {
		for k := range f.cols * f.rows {
			i := f.base + k
			s.origins[i] = hit{j, f.center(i)}
			s.covered[i] = w.covered(s.origins[i])
		}
	}
	return s
}

func solve(o settings) *solution {
	start := time.Now()
	s := patchLayout(o)
	w := s.world
	s.targets = make([]int32, w.count*o.samples)
	parallel(w.count, func(i int) {
		if s.covered[i] {
			for k := range s.links(i) {
				s.links(i)[k] = -1
			}
			return
		}
		for k := range s.links(i) {
			_, q := s.ray(i, k)
			s.links(i)[k] = int32(w.patch(q))
		}
	})
	s.buildTime = time.Since(start)
	s.relight(w)
	return s
}

// Changing paint or moving the source leaves all surface IDs and links valid.
func (s *solution) relight(w *world) {
	start := time.Now()
	s.world = w
	parallel(w.count, func(i int) {
		if !s.covered[i] {
			s.values[i][0] = w.area(s.origins[i], 64, 0)
		}
	})
	for n := 1; n <= bounces; n++ {
		parallel(w.count, func(i int) {
			var sum vec
			for _, j := range s.links(i) {
				if j >= 0 {
					sum = sum.Add(s.values[j][n-1])
				}
			}
			s.values[i][n] = sum.Multiply(w.faces[s.origins[i].face].rho).Scale(1 / scalar(s.opts.samples))
		})
	}
	s.solveTime = time.Since(start)
}

// A path starts at the lamp (patch -1). Each subsequent vertex records
// which sample at this receiver found the previous vertex. Its share is
// relative to all samples for this receiver at this depth, in linear light.
type vertex struct {
	pos           vec
	patch, sample int
	share         scalar
}

// lightPath walks genuine graph edges, choosing one bright incoming
// sample at each depth. The complete solution sums all routes.
func (s *solution) lightPath(id, n int) []vertex {
	if luminance(s.values[id][n]) == 0 {
		return nil
	}
	points := make([]vertex, n+2)
	for k := n; k >= 0; k-- {
		h := s.origins[id]
		stop := &points[k+1]
		stop.patch, stop.pos = id, h.pos
		total := luminance(s.values[id][k])
		var best scalar
		if k == 0 {
			for i := range 64 {
				u, v := areaUV(i, 64, .5, .5)
				if e := luminance(s.direct(h, u, v)); e > best {
					best = e
					stop.sample = i
					points[0] = vertex{pos: s.light.sample(u, v), patch: -1}
				}
			}
			stop.share = best / (64 * total)
			break
		}
		for sample, j := range s.links(id) {
			if j < 0 {
				continue
			}
			if e := luminance(s.faces[h.face].rho.Multiply(s.values[j][k-1])); e > best {
				best = e
				stop.sample = sample
				id = int(j)
			}
		}
		stop.share = best / (scalar(s.opts.samples) * total)
	}
	return points
}

// Check the sampled segment, not the line joining tile centers. A cached
// hit behind a newly closed door is no longer reachable.
func (s *solution) blocker(p vec, q hit) (hit, bool) {
	if !s.opts.stale {
		return hit{}, false
	}
	h := s.trace(p, q.pos.Subtract(p), .99999)
	return h, h.face >= 0
}

// The reference shares geometry and emitter evaluation only. It traces
// continuous paths without consulting the patch graph or its samples.
type rng uint32

func (r *rng) next() scalar {
	x := *r
	x ^= x << 13
	x ^= x >> 17
	x ^= x << 5
	*r = x
	return scalar(x>>8) / 16777216
}
func (w *world) path(h hit, r *rng) layers {
	var l layers
	throughput := vec{1, 1, 1}
	for n := range l {
		if h.face < 0 {
			break
		}
		l[n] = w.direct(h, r.next(), r.next()).Multiply(throughput)
		if n == bounces {
			break
		}
		f := w.faces[h.face]
		throughput = throughput.Multiply(f.rho)
		p, d := f.offset(h.pos), hemisphere(f, r.next(), r.next())
		h = w.trace(p, d, 100)
		if w.shutter.active && h.face >= 0 && w.shutter.blocksHit(p, d, &w.faces[h.face]) {
			// Trace the remaining geometric path with zero weight so a
			// moving shadow never shifts subsequent reference RNG samples.
			throughput = vec{}
		}
	}
	return l
}

type reference struct {
	pixels  []layers
	samples int
}

func (w *world) refine(ctx context.Context, points []hit, out chan<- reference) {
	sums := make([]layers, len(points))
	for start, end := 0, 4; end <= 256; start, end = end, end*4 {
		result := reference{make([]layers, len(points)), end}
		parallel(len(points), func(i int) {
			if points[i].face < 0 || ctx.Err() != nil {
				return
			}
			r := rng(uint32(i+1)*2654435769 + uint32(start))
			for k := start; k < end; k++ {
				path := w.path(points[i], &r)
				for n, c := range path {
					sums[i][n] = sums[i][n].Add(c)
				}
			}
			for n, c := range sums[i] {
				result.pixels[i][n] = c.Scale(1 / scalar(end))
			}
		})
		select {
		case <-ctx.Done():
			return
		case out <- result:
		}
	}
}
