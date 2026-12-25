//go:build gireference && !android

// Copyright (c) 2015-present Brent Farris. MIT License.
package charts

import (
	"cmp"
	"encoding/json"
	"math"
	"math/rand/v2"
	"os"
	"path/filepath"
	"slices"
	"testing"

	"kaijuengine.com/matrix"
	"kaijuengine.com/rendering/gi/chartref"
	"kaijuengine.com/rendering/gi/firsthit"
	"kaijuengine.com/tinybvh"
)

// Exact two-sided prefilter using a subset of the same unmodified blockers.
// Charge no work for an optimistic screen. Original receiver first hits,
// directional denominator, CDF positions and the final full shadow tests
// stay unchanged. Probe every discarded sample against the full tree.
type conditionalBarrier struct {
	tree                              *tinybvh.BVH
	input, kept, visible, unsupported int
	inputY, keptY, positiveY          float64
	nearDonor, nearReceiver, nearLamp int
	nearY                             float64
	blockers                          map[int]int
	blockY                            map[int]float64
	residualByFace                    map[int]int
}

func conditionalWindows(t *testing.T, w *pairedWorld) *tinybvh.BVH {
	mask := firsthit.WindowBarriers(w.faces)
	var vertices []matrix.Vec3
	objects := map[int]int{}
	for i, yes := range mask {
		if !yes {
			continue
		}
		objects[w.object[i]]++
		vertices = append(vertices, w.faces[i].P[:]...)
	}
	t.Logf("paired rectangle blockers=%d/%d objectCounts=%v. Full two-sided exact lamp validation of all rejects and retained points.", len(vertices)/3, len(w.faces), objects)
	tree, err := tinybvh.New(vertices, nil, tinybvh.Options{Layout: tinybvh.Wide8, Workers: 2})
	if err != nil {
		t.Fatal(err)
	}
	return tree
}

func (b *conditionalBarrier) prune(w *pairedWorld, q chartref.Query, pool []conditionalHit) []conditionalHit {
	b.blockers = map[int]int{}
	b.blockY = map[int]float64{}
	b.residualByFace = map[int]int{}
	b.input = len(pool)
	kept := pool[:0]
	for _, h := range pool {
		ray := tinybvh.Ray{Origin: h.start, Direction: w.light.Position.Subtract(h.start), Limit: 1}
		b.inputY += h.weight
		if b.tree.IsOccluded(ray) {
			if !w.tree.IsOccluded(ray) {
				b.unsupported++
			}
			continue
		}
		kept = append(kept, h)
		b.keptY += h.weight
		hit, blocked := w.tree.Intersect(ray)
		if !blocked {
			b.visible++
			b.positiveY += h.weight
			continue
		}
		b.blockers[w.object[hit.Prim]]++
		b.blockY[w.object[hit.Prim]] += h.weight
		b.residualByFace[int(hit.Prim)]++
		if hit.T*ray.Direction.Length() <= .25 {
			b.nearDonor++
			b.nearY += h.weight
		}
		if ray.Origin.Add(ray.Direction.Scale(hit.T)).Subtract(q.Position).Length() <= .25 {
			b.nearReceiver++
		}
		if last, ok := w.tree.Intersect(tinybvh.Ray{Origin: w.light.Position, Direction: h.start.Subtract(w.light.Position), Limit: 1}); ok && last.T*ray.Direction.Length() <= .25 {
			b.nearLamp++
		}
	}
	b.kept = len(kept)
	return kept
}

func conditionalWindowReport(t *testing.T, tick int, results []conditionalResult, probes []chartref.Query) {
	a := conditionalBarrier{blockers: map[int]int{}, blockY: map[int]float64{}, residualByFace: map[int]int{}}
	worst := -1
	for i, p := range results {
		b := p.filter
		if b.unsupported != 0 || b.visible != p.visible || b.kept != p.pool {
			t.Fatal("barrier/full tree inconsistency", tick, i, b.unsupported, b.visible, p.visible)
		}
		if p.visible > 0 && (worst < 0 || p.black[0] > results[worst].black[0]) {
			worst = i
		}
		a.input += b.input
		a.kept += b.kept
		a.visible += b.visible
		a.inputY += b.inputY
		a.keptY += b.keptY
		a.positiveY += b.positiveY
		a.nearDonor += b.nearDonor
		a.nearReceiver += b.nearReceiver
		a.nearLamp += b.nearLamp
		a.nearY += b.nearY
		for id, n := range b.blockers {
			a.blockers[id] += n
			a.blockY[id] += b.blockY[id]
		}
		for id, n := range b.residualByFace {
			a.residualByFace[id] += n
		}
	}
	report := func(label string, b *conditionalBarrier) {
		var faces []int
		for f := range b.residualByFace {
			faces = append(faces, f)
		}
		slices.SortFunc(faces, func(f, g int) int {
			if d := cmp.Compare(b.residualByFace[g], b.residualByFace[f]); d != 0 {
				return d
			}
			return cmp.Compare(f, g)
		})
		var top [][2]int
		for _, f := range faces[:min(5, len(faces))] {
			top = append(top, [2]int{f, b.residualByFace[f]})
		}
		var pct [14]float64
		for o, y := range b.blockY {
			pct[o] = 100 * y / (b.keptY - b.positiveY)
		}
		t.Logf("tick=%d %s pool/kept/positive=%d/%d/%d unsupported=0 potentialY/kept/positive=%.7g/%.7g/%.7g survivalBeforeAfter=%.5f%%/%.5f%% residual25cm[donor receiver lamp]=[%d %d %d] nearDonorResidualY=%.7g residualBlockers=%v residualY%%ByObject=%.2f topFaces=%v", tick, label, b.input, b.kept, b.visible, b.inputY/conditionalRays, b.keptY/conditionalRays, b.positiveY/conditionalRays, 100*b.positiveY/b.inputY, 100*b.positiveY/b.keptY, b.nearDonor, b.nearReceiver, b.nearLamp, b.nearY/conditionalRays, b.blockers, pct, top)
	}
	report("all", &a)
	if worst >= 0 {
		t.Logf("tick=%d worstK2stratum=%d face=%d Pblack=%v", tick, 3+5*worst, probes[worst].Face, results[worst].black)
		report("worstK2", results[worst].filter)
	}
	if tick == 181 {
		b := results[238/5].filter
		if b.visible != 43 || b.input != 22990 {
			t.Fatal("changed 181 witness")
		}
		report("witness", b)
	}
}

func TestConditionalBarriers(t *testing.T) { conditionalReplay(t, true, nil) }

type conditionalPath struct {
	face                     int
	position, direction, cos matrix.Vec3
	rx, lamp                 matrix.Float
	y                        float64
}

type conditionalTrace struct {
	first, firstNear, candidates, near, litNear         int
	shadowNearDonor, shadowNearLamp, shadowNearReceiver int
	total, lit, nearTotal, nearLit                      float64
	positive                                            []conditionalPath
	byFace                                              map[int]int
	shadowByObject                                      map[int]int
}

func (c *conditionalTrace) record(w *pairedWorld, q chartref.Query, d matrix.Vec3, h tinybvh.Hit, p matrix.Vec3, cos matrix.Float, y float64) {
	c.candidates++
	c.total += y
	face := int(h.Prim)
	c.byFace[face]++
	if h.T <= .25 {
		c.near++
		c.nearTotal += y
	}
	o := p.Add(w.lifts[face])
	ray := tinybvh.Ray{Origin: o, Direction: w.light.Position.Subtract(o), Limit: 1}
	if b, blocked := w.tree.Intersect(ray); blocked {
		c.shadowByObject[w.object[b.Prim]]++
		if b.T*ray.Direction.Length() <= .25 {
			c.shadowNearDonor++
		}
		if o.Add(ray.Direction.Scale(b.T)).Subtract(q.Position).Length() <= .25 {
			c.shadowNearReceiver++
		}
		if b, ok := w.tree.Intersect(tinybvh.Ray{Origin: w.light.Position, Direction: o.Subtract(w.light.Position), Limit: 1}); ok && b.T*ray.Direction.Length() <= .25 {
			c.shadowNearLamp++
		}
		return
	}
	if h.T <= .25 {
		c.litNear++
		c.nearLit += y
	}
	c.lit += y
	c.positive = append(c.positive, conditionalPath{face, p, d, matrix.Vec3{w.normals[q.Face].Dot(d), -w.normals[face].Dot(d), cos}, h.T, w.light.Position.Subtract(p).Length(), y})
}

func (c *conditionalTrace) report(t *testing.T, w *pairedWorld, detail bool) {
	var survival float64
	if c.total > 0 {
		survival = 100 * c.lit / c.total
	}
	t.Logf("first=%d/%d firstWithin25cm=%d candidates=%d near=%d positives=%d near=%d poolY=%.8g nearY=%.8g positiveY=%.8g nearY=%.8g survival=%.6f%% shadowNearest25cm[donor receiver lamp]=[%d %d %d] shadowDonorFirstObject=%v",
		c.first, conditionalRays, c.firstNear, c.candidates, c.near, len(c.positive), c.litNear, c.total/conditionalRays, c.nearTotal/conditionalRays, c.lit/conditionalRays, c.nearLit/conditionalRays, survival, c.shadowNearDonor, c.shadowNearReceiver, c.shadowNearLamp, c.shadowByObject)
	if len(c.positive) == 0 {
		return
	}
	slices.SortFunc(c.positive, func(a, b conditionalPath) int { return cmp.Compare(b.y, a.y) })
	mass, top := 0., [3]int{}
	var weightedDir, weightedCos, weightedPos matrix.Vec3
	objects := map[int]int{}
	byFace := map[int]int{}
	faceY := map[int]float64{}
	low, high := c.positive[0].position, c.positive[0].position
	minDir, maxDir, minCos, maxCos := c.positive[0].direction, c.positive[0].direction, c.positive[0].cos, c.positive[0].cos
	minR, maxR, minL, maxL := c.positive[0].rx, c.positive[0].rx, c.positive[0].lamp, c.positive[0].lamp
	for i, path := range c.positive {
		mass += path.y
		for j, f := range [...]float64{.5, .9, .99} {
			if top[j] == 0 && mass >= f*c.lit {
				top[j] = i + 1
			}
		}
		objects[w.object[path.face]]++
		byFace[path.face]++
		faceY[path.face] += path.y
		weight := matrix.Float(path.y / c.lit)
		weightedDir = weightedDir.Add(path.direction.Scale(weight))
		weightedCos = weightedCos.Add(path.cos.Scale(weight))
		weightedPos = weightedPos.Add(path.position.Scale(weight))
		low, high = matrix.Vec3Min(low, path.position), matrix.Vec3Max(high, path.position)
		minDir, maxDir = matrix.Vec3Min(minDir, path.direction), matrix.Vec3Max(maxDir, path.direction)
		minCos, maxCos = matrix.Vec3Min(minCos, path.cos), matrix.Vec3Max(maxCos, path.cos)
		minR, maxR = min(minR, path.rx), max(maxR, path.rx)
		minL, maxL = min(minL, path.lamp), max(maxL, path.lamp)
		if detail {
			t.Logf("positive=%d donor=%d object=%d p=(%v) dir=(%v) r=%.6f lamp=%.6f cos=(%v) lift=(%v) Y%%=%.5f", i, path.face, w.object[path.face], path.position, path.direction, path.rx, path.lamp, path.cos, w.lifts[path.face], 100*path.y/c.lit)
		}
	}
	t.Logf("litFaces=%d litObjects=%v topN[50 90 99]%%=%v top1=%.5f%% distances receiver=[%.6f %.6f] lamp=[%.6f %.6f]", len(byFace), objects, top, 100*c.positive[0].y/c.lit, minR, maxR, minL, maxL)
	t.Logf("position min/weighted/max=(%v) (%v) (%v) direction=(%v) (%v) (%v) cos[receiver donor lamp]=(%v) (%v) (%v)", low, weightedPos, high, minDir, weightedDir, maxDir, minCos, weightedCos, maxCos)
	if !detail {
		return
	}
	var faces []int
	for f := range byFace {
		faces = append(faces, f)
	}
	slices.Sort(faces)
	for _, f := range faces {
		t.Logf("face=%d object=%d positives=%d/%d Y%%=%.6f vertices=%v", f, w.object[f], byFace[f], c.byFace[f], 100*faceY[f]/c.lit, w.faces[f].P)
	}
}

// Test a small angular ring around each successful direction without
// assuming that the entire ring still lands on the same donor face.
// The radius is measured on a perpendicular plane 25 cm from the
// receiver. This is a count of local perturbations, not a new estimator.
func (c *conditionalTrace) rings(t *testing.T, w *pairedWorld, q chartref.Query) {
	n, o := w.normals[q.Face], q.Position.Add(w.lifts[q.Face])
	for _, radius := range []matrix.Float{.001, .01, .05, .1} {
		var horizon, near, far, eligible, lit, miss int
		close := map[int]int{}
		for _, path := range c.positive {
			d := path.direction
			a := matrix.Vec3{1, 0, 0}
			if matrix.Abs(d[0]) > .8 {
				a = matrix.Vec3Up()
			}
			u := a.Cross(d).Normal()
			v := d.Cross(u)
			for i := range 64 {
				s, b := math.Sincos(2 * math.Pi * float64(i) / 64)
				r := d.Scale(.25).Add(u.Scale(radius * matrix.Float(b))).Add(v.Scale(radius * matrix.Float(s))).Normal()
				if n.Dot(r) <= 0 {
					horizon++
					continue
				}
				h, ok := w.tree.Intersect(tinybvh.Ray{Origin: o, Direction: r, Limit: matrix.FloatMax})
				if !ok {
					miss++
					continue
				}
				if h.T <= .25 {
					near++
					close[w.object[h.Prim]]++
				} else {
					far++
				}
				f := w.faces[h.Prim].P
				p := f[0].Add(f[1].Subtract(f[0]).Scale(h.U)).Add(f[2].Subtract(f[0]).Scale(h.V))
				if w.normals[h.Prim].Dot(r) >= 0 || w.normals[h.Prim].Dot(w.light.Position.Subtract(p)) <= 0 || w.donors[h.Prim].reflectance(h.U, h.V) == (matrix.Vec3{}) {
					continue
				}
				eligible++
				start := p.Add(w.lifts[h.Prim])
				if !w.tree.IsOccluded(tinybvh.Ray{Origin: start, Direction: w.light.Position.Subtract(start), Limit: 1}) {
					lit++
				}
			}
		}
		t.Logf("radius=%.3fm at 25cm belowHorizon=%d firstNear=%d firstFar=%d miss=%d eligible=%d lit=%d nearObjects=%v", radius, horizon, near, far, miss, eligible, lit, close)
	}
}

// Conditional on a positive donor triangle, compare the receiver and lamp
// apertures on exactly the same surface points. Keep the same facing and
// lift conventions. These are per-triangle area fractions, not flux, and
// do not characterize surfaces absent from this finite directional pool.
func (c *conditionalTrace) windows(t *testing.T, w *pairedWorld, q chartref.Query, detail bool) {
	seen := map[int]bool{}
	r := q.Position.Add(w.lifts[q.Face])
	l := w.light.Position
	const samples = 8192
	var pooled [4]int
	rBlock, lBlock := map[int]int{}, map[int]int{}
	nearR, nearL, nearD, nearLR := 0, 0, 0, 0
	for _, path := range c.positive {
		if seen[path.face] {
			continue
		}
		if !detail && len(seen) >= 6 {
			break
		}
		seen[path.face] = true
		f := w.faces[path.face].P
		rng := rand.New(rand.NewPCG(0x31f10b, uint64(path.face)))
		var both [4]int
		for range samples {
			u, v := rng.Float32(), rng.Float32()
			if u+v > 1 {
				u, v = 1-u, 1-v
			}
			p := f[0].Add(f[1].Subtract(f[0]).Scale(matrix.Float(u))).Add(f[2].Subtract(f[0]).Scale(matrix.Float(v)))
			flags := 0
			dir := p.Subtract(r)
			if w.normals[q.Face].Dot(dir) > 0 {
				// Cast slightly beyond the point and require this exact
				// surface as first hit, with no tolerance for blockers.
				h, ok := w.tree.Intersect(tinybvh.Ray{Origin: r, Direction: dir, Limit: 1.001})
				if ok && int(h.Prim) == path.face {
					flags |= 1
				} else if ok {
					rBlock[w.object[h.Prim]]++
					if h.T*dir.Length() <= .25 {
						nearR++
					}
				}
			}
			o := p.Add(w.lifts[path.face])
			d := l.Subtract(o)
			h, ok := w.tree.Intersect(tinybvh.Ray{Origin: o, Direction: d, Limit: 1})
			if !ok {
				flags |= 2
			} else {
				lBlock[w.object[h.Prim]]++
				if h.T*d.Length() <= .25 {
					nearD++
				}
				if o.Add(d.Scale(h.T)).Subtract(r).Length() <= .25 {
					nearLR++
				}
				if b, ok := w.tree.Intersect(tinybvh.Ray{Origin: l, Direction: o.Subtract(l), Limit: 1}); ok && b.T*d.Length() <= .25 {
					nearL++
				}
			}
			both[flags]++
			pooled[flags]++
		}
		if detail {
			t.Logf("face=%d area[neither R-only L-only both]=%v", path.face, both)
		}
	}
	t.Logf("uniformArea faces=%d nEach=%d [neither R-only L-only both]=%v Rblock=%v nearestR25cm=%d Lblock=%v nearest25cm[donor receiver lamp]=[%d %d %d]", len(seen), samples, pooled, rBlock, nearR, lBlock, nearD, nearLR, nearL)
}

func TestConditionalPaths(t *testing.T) {
	dir := os.Getenv("KAIJU_GI_CHART_INPUT")
	if dir == "" || os.Getenv("KAIJU_GI_CONDITIONAL") != "1" || matrix.FloatBits != 32 {
		t.Skip("public FP32 Nocturne inputs required")
	}
	parts := visibleParts(t, dir, "nocturne")
	raw, err := os.ReadFile(filepath.Join(dir, "nocturne.json"))
	if err != nil {
		t.Fatal(err)
	}
	var names struct{ Objects []struct{ Name string } }
	if err = json.Unmarshal(raw, &names); err != nil || len(names.Objects) != len(parts) {
		t.Fatal("object list", err)
	}
	t.Logf("public object names by zero-based index %v", names.Objects)
	layout, err := BuildCompact(parts, 512, 256, 4)
	if err != nil {
		t.Fatal(err)
	}
	w := newPairedWorld(t, dir, parts)
	r := newVisibleRaster(t, parts, layout)
	scratch := make([]conditionalHit, 0, conditionalRays)
	t.Log("Public stratum 238. Direction receiver to donor. Distances metres. Cosines receiver, donor toward receiver, donor toward lamp. Y is incident diffuse before receiver albedo. Uniform area is per face, controls use first six distinct faces in descending sample Y.")
	for _, tick := range []int{181, 213, 214, 12} {
		w.light, _ = visibleLamp("nocturne", tick)
		r.project(t, visibleTourView("nocturne", tick))
		var hits []int
		for i, id := range r.owner {
			if id != 0 {
				hits = append(hits, i)
			}
		}
		rng := rand.New(rand.NewPCG(0x5671f, 0x19552df))
		k := 0
		for i := 0; i <= 238; i++ {
			lo, hi := i*len(hits)/pairedStrata, (i+1)*len(hits)/pairedStrata
			k = hits[lo+rng.IntN(hi-lo)]
		}
		p := r.view.origin.Add(r.view.ray(k%visibleWidth, k/visibleWidth).Scale(r.depth[k]))
		q := chartref.Query{Face: int(r.owner[k] - 1), Position: bandVec(p)}
		t.Logf("tick=%d (%d,%d) face=%d object=%d pos=(%v) n=(%v) lift=(%v) lamp=(%v)", tick, k%visibleWidth, k/visibleWidth, q.Face, w.object[q.Face], q.Position, w.normals[q.Face], w.lifts[q.Face], w.light.Position)
		trace := conditionalTrace{byFace: map[int]int{}, shadowByObject: map[int]int{}}
		result := conditionalResult{trace: &trace}
		result.evaluate(w, q, scratch)
		if result.pool != trace.candidates || result.visible != len(trace.positive) || math.IsNaN(trace.lit) {
			t.Fatal("trace mismatch")
		}
		if tick == 181 && (q.Face != 12041 || k != 679*visibleWidth+778 || result.pool != 22990 || result.visible != 43) {
			t.Fatal("lost witness")
		}
		trace.report(t, w, tick == 181)
		trace.windows(t, w, q, tick == 181)
		if tick == 181 {
			trace.rings(t, w, q)
		}
	}
}
