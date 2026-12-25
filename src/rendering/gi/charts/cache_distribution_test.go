// Copyright (c) 2015-present Brent Farris. MIT License.

package charts

import (
	"maps"
	"math"
	"os"
	"slices"
	"testing"

	"kaijuengine.com/matrix"
)

// Attribution by source geometry, before prism expansion. A shared edge
// requires two identical vertices and noncoplanar planes. Keep partial
// overlaps at contact tolerance separate from exact shared edges. These
// are observations about geometry, never evidence for discarding a cut.
const (
	distShared = 1 << iota
	distPartial
	distReceiver
	distOther
	distConflict
)

func cacheDistSource(a, b contactFace) int {
	p, q := intersectFaces(a, b)
	if p.flat || q.flat || p.count != 2 || q.count != 2 {
		return distOther
	}
	onEdge := func(s planeSlice, f contactFace) bool {
		n := 0
		for _, v := range exteriorFace(f) {
			if v == s.points[0] || v == s.points[1] {
				n++
			}
		}
		return n == 2
	}
	if !onEdge(p, a) {
		return distOther
	}
	both := onEdge(q, b)
	full := p.points == q.points || p.points[0] == q.points[1] && p.points[1] == q.points[0]
	if !clipContact(&p, &q) {
		return distOther
	}
	for i := range 2 {
		if p.points[i].Subtract(q.points[i]).LengthSquared() > 3*contactTolerance*contactTolerance {
			return distOther
		}
	}
	if full && both {
		return distShared
	}
	if both {
		return distPartial
	}
	return distReceiver
}

// Reconstruct the builder's candidate planes without modifying its
// geometry, addresses or tie breaks. Multiple blockers may project to the
// same packed line. If their classes differ, report a conflict explicitly.
func cacheDistPlanes(t *testing.T, parts []Placement, l Layout, axes []CacheAxes) []map[cacheLine]int {
	faces, err := contactGeometry(parts, l)
	if err != nil {
		t.Fatal(err)
	}
	report, err := FindContacts(parts, l)
	if err != nil {
		t.Fatal(err)
	}
	rows, prisms := make([][]uint32, len(faces)), make([]int, len(faces))
	for _, c := range report.Segments {
		rows[c.Face] = append(rows[c.Face], c.Other)
	}
	for _, pairs := range [][][2]uint32{report.Ambiguous, report.Coplanar} {
		for _, pair := range pairs {
			for i, id := range pair {
				if cacheLiftAxis(faces[id], faces[pair[1-i]]) < 0 {
					rows[id] = append(rows[id], pair[1-i])
					prisms[id]++
				}
			}
		}
	}
	if err := cacheLiftContacts(faces, rows, prisms); err != nil {
		t.Fatal(err)
	}
	out := make([]map[cacheLine]int, len(faces))
	for i, row := range rows {
		if len(row) == 0 {
			continue
		}
		f, err := makeCacheFrame(axes[i], faces[i])
		if err != nil {
			t.Fatal(err)
		}
		out[i] = make(map[cacheLine]int)
		for j, id := range row {
			var lift contactPoint
			if id&cacheLiftedFace != 0 {
				lift = cacheLift(faces[i])
			}
			b := faces[id&^cacheLiftedFace]
			prism := j >= len(row)-prisms[i]
			planes := f.blocker(b, prism, lift)
			source := cacheDistSource(faces[i], b)
			for k, plane := range planes {
				if k < 2 || prism {
					out[i][plane] |= source
				}
			}
		}
	}
	return out
}

type cacheDistSum struct{ roots, nodes, pixels, steps int }

func (s *cacheDistSum) add(q cacheDistSum) {
	s.roots += q.roots
	s.nodes += q.nodes
	s.pixels += q.pixels
	s.steps += q.steps
}

type cacheDistRoot struct {
	cacheDistSum
	leaves, sources, maxDepth, gradients, aligned int
}

type cacheDistNode struct {
	line           cacheLine
	source, visits int
	gradient       [2]float32
}

func cacheDistClass(source int) string {
	switch source {
	case distShared:
		return "exact shared edge"
	case distPartial:
		return "partial shared edge"
	case distReceiver:
		return "receiver edge only"
	case distOther:
		return "interior/other"
	case distConflict:
		return "conflicting source"
	default:
		return "mixed"
	}
}

func TestCacheDistribution(t *testing.T) {
	dir := os.Getenv("KAIJU_GI_CHART_INPUT")
	if dir == "" || matrix.FloatBits != 32 {
		t.Skip("requires public FP32 chartcheck inputs")
	}
	const name = "nocturne"
	parts := visibleParts(t, dir, name)
	l, err := BuildCompact(parts, 512, 256, 4)
	if err != nil {
		t.Fatal(err)
	}
	r, axes, base := cacheFixture(t, parts, l)
	planes := cacheDistPlanes(t, parts, l, axes)
	roots := make([]cacheDistRoot, len(r.Roots))
	nodes := make([]cacheDistNode, len(r.Nodes)/5)
	perGradient := make(map[[2]float32]int)
	perLine := make(map[cacheLine]int)
	gradients := make(map[[2]float32]bool)
	for face, a := range axes {
		for cell := range a.Cols * a.Rows {
			at := base[face] + cell
			key := r.Roots[at]
			if key == cacheUnknown || key&cacheBranch == 0 {
				continue
			}
			q := &roots[at]
			q.roots = 1
			clear(gradients)
			var walk func(uint32, int)
			walk = func(k uint32, d int) {
				if k == cacheUnknown || k&cacheBranch == 0 {
					if k != cacheUnknown {
						q.leaves++
					}
					q.maxDepth = max(q.maxDepth, d)
					return
				}
				off := k &^ cacheBranch
				n := &nodes[off/5]
				if n.source != 0 {
					t.Fatal("node had more than one owner")
				}
				words := r.Nodes[off:]
				n.line = cacheLine{math.Float32frombits(words[0]), math.Float32frombits(words[1]), math.Float32frombits(words[2])}
				n.source = planes[face][n.line]
				if n.source == 0 {
					t.Fatal("unmatched branch", face, n.line)
				}
				if n.source&(n.source-1) != 0 {
					n.source = distConflict
				}
				q.sources |= n.source
				q.nodes++
				x, y := n.line[0], n.line[1]
				if x == 0 || y == 0 {
					q.aligned++
				}
				if x < 0 || x == 0 && y < 0 {
					x, y = -x, -y
				}
				n.gradient = [2]float32{x, y}
				gradients[n.gradient] = true
				perGradient[n.gradient]++
				perLine[n.line]++
				walk(words[3], d+1)
				walk(words[4], d+1)
			}
			walk(key, 0)
			q.gradients = len(gradients)
		}
	}
	var native, unknown int
	var depth cacheDepthCounts
	buckets := make(map[string]cacheDistSum)
	count := func(key string, s cacheDistSum) {
		q := buckets[key]
		q.add(s)
		buckets[key] = q
	}
	for _, tick := range visibleTourSparse {
		probeDemand(t, parts, l, []demandView{visibleTourView(name, tick)}, func(h demandHit) {
			native++
			a, b := axes[h.Face], base[h.Face]
			p := matrix.NewVec3(h.Position[0], h.Position[1], h.Position[2])
			u, v := p.Dot(a.U)-a.Origin.Dot(a.U), p.Dot(a.V)-a.Origin.Dot(a.V)
			at := b + max(0, min(int(v), a.Rows-1))*a.Cols + max(0, min(int(u), a.Cols-1))
			q := &roots[at]
			if q.roots == 0 {
				return
			}
			k := r.Roots[at]
			source, d, aligned := 0, 0, 0
			for k != cacheUnknown && k&cacheBranch != 0 {
				off := k &^ cacheBranch
				n := &nodes[off/5]
				n.visits++
				source |= n.source
				d++
				if n.gradient[0] == 0 || n.gradient[1] == 0 {
					aligned++
				}
				if matrix.Float(n.line[0])*u+matrix.Float(n.line[1])*v+matrix.Float(n.line[2]) < 0 {
					k = r.Nodes[off+3]
				} else {
					k = r.Nodes[off+4]
				}
			}
			if want, steps := r.locateUV(t, a, b, u, v); k != want || steps != d {
				t.Fatal("path mismatch")
			}
			if k == cacheUnknown {
				unknown++
			}
			depth[d]++
			q.pixels++
			q.steps += d
			s := cacheDistSum{pixels: 1, steps: d}
			count("path "+cacheDistClass(source), s)
			if source & ^(distShared|distPartial|distReceiver) == 0 {
				count("path all receiver edges", s)
			}
			if source & ^(distShared|distPartial) == 0 {
				count("path all shared edges", s)
			}
			if aligned == d {
				count("path all axis aligned", s)
			}
		})
	}
	var total cacheDistSum
	for _, q := range roots {
		if q.roots == 0 {
			continue
		}
		s := q.cacheDistSum
		total.add(s)
		count("root "+cacheDistClass(q.sources), s)
		if q.leaves == 1 {
			count("single leaf plus unknown", s)
			if q.nodes == 1 {
				count("single leaf single test", s)
			}
		} else if q.leaves > 1 {
			count("multiple leaves", s)
			if q.leaves == q.nodes+1 {
				count("multiple leaves no unknown", s)
			}
		} else {
			t.Fatal("empty split root")
		}
		if q.aligned == q.nodes {
			count("root all axis aligned", s)
		}
		if q.gradients == 1 {
			count("one gradient", s)
		}
		if q.gradients < q.nodes {
			count("repeated gradient", s)
		}
		if q.nodes == 2 && q.gradients == 1 {
			count("two tests one gradient", s)
		}
		if q.gradients <= 2 {
			count("at most two gradients", s)
		}
		if q.gradients <= 4 {
			count("at most four gradients", s)
		}
		for i, limit := range []int{1, 2, 3, 4, 8, 16} {
			suffix := []string{"1", "2", "3", "4", "8", "16"}[i]
			if q.nodes <= limit {
				count("root node count <= "+suffix, s)
			}
			if q.maxDepth <= limit {
				count("root max depth <= "+suffix, s)
			}
		}
	}
	var visits int
	for _, n := range nodes {
		visits += n.visits
		s := cacheDistSum{nodes: 1, steps: n.visits}
		count("node "+cacheDistClass(n.source), s)
		if n.gradient[0] == 0 || n.gradient[1] == 0 {
			count("node axis aligned", s)
		}
		if perGradient[n.gradient] > 1 {
			count("node gradient reused", s)
		}
		if perLine[n.line] > 1 {
			count("node same FP32 line reused", s)
		}
	}
	if visits != total.steps || total.nodes != len(nodes) || total.pixels == 0 {
		t.Fatal("bad distribution", total)
	}
	t.Logf("%s affine %d poses native %d split roots %d nodes %d pixels %d (unknown %d) steps %d unique gradients up to sign %d lines %d", name, len(visibleTourSparse), native, total.roots, total.nodes, total.pixels, unknown, total.steps, len(perGradient), len(perLine))
	for d, n := range depth {
		if n > 0 {
			t.Logf("depth %d pixels %d steps %d", d, n, d*n)
		}
	}
	for _, key := range slices.Sorted(maps.Keys(buckets)) {
		s := buckets[key]
		t.Logf("%s roots %d nodes %d (%.3f%%) pixels %d (%.3f%%) steps %d (%.3f%%)", key, s.roots, s.nodes, 100*float64(s.nodes)/float64(total.nodes), s.pixels, 100*float64(s.pixels)/float64(total.pixels), s.steps, 100*float64(s.steps)/float64(total.steps))
	}
}
