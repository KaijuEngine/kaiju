// Copyright (c) 2015-present Brent Farris. MIT License.

package charts

import (
	"cmp"
	"math/bits"
	"os"
	"slices"
	"testing"

	"kaijuengine.com/matrix"
	"kaijuengine.com/tinybvh"
)

// CPU falsifier for hierarchical radiosity. One nonzero interaction grants
// perfect transfer over a Cartesian product of subtrees, even if shading,
// placement and normal would prohibit sharing. Both hierarchies use world
// median cuts. Split either side independently at every pair. A blocked
// rectangle costs nothing. Backfacing and certainly black pairs are free
// don't-cares. No GPU implementation, fixture-specific visibility shortcut,
// measured timing, or claim of optimality across other trees or estimators.
type hierarchySite struct {
	p, n     matrix.Vec3
	face, id int
}

// Postorder. For an internal node at index i the right child is at i-1.
type hierarchyNode struct{ left, site int }

func hierarchyTree(sites []hierarchySite) []hierarchyNode {
	nodes := make([]hierarchyNode, 0, 2*len(sites)-1)
	var build func([]hierarchySite, int) int
	build = func(row []hierarchySite, first int) int {
		child := -1
		if len(row) > 1 {
			lo, hi := row[0].p, row[0].p
			for _, s := range row[1:] {
				for k := range 3 {
					lo[k], hi[k] = min(lo[k], s.p[k]), max(hi[k], s.p[k])
				}
			}
			k := 0
			for i := 1; i < 3; i++ {
				if hi[i]-lo[i] > hi[k]-lo[k] {
					k = i
				}
			}
			slices.SortFunc(row, func(a, b hierarchySite) int {
				if c := cmp.Compare(a.p[k], b.p[k]); c != 0 {
					return c
				}
				return cmp.Compare(a.id, b.id)
			})
			mid := len(row) / 2
			child = build(row[:mid], first)
			build(row[mid:], first+mid)
		}
		nodes = append(nodes, hierarchyNode{left: child, site: first})
		return len(nodes) - 1
	}
	build(sites, 0)
	return nodes
}

// exact counts a disjoint partition with homogeneous visibility. relaxed
// allows a free choice of exceptions anywhere in any rectangle at unit
// price per sampled path, including removing a blocked pair from a clear
// product. If the actual plan uses I products and E exact residual checks,
// relaxed <= I+E, hence I >= relaxed-2048. Subtracting 2048 from exact would
// be invalid: one isolated exception can remove many subdivisions.
type hierarchyCost struct {
	clear, blocked, exact, relaxed uint32
}

func hierarchyJoin(a, b hierarchyCost) hierarchyCost {
	c := hierarchyCost{clear: a.clear + b.clear, blocked: a.blocked + b.blocked, exact: a.exact + b.exact, relaxed: a.relaxed + b.relaxed}
	if c.clear == 0 {
		c.exact = 0
	} else if c.blocked == 0 {
		c.exact = 1
	}
	c.relaxed = min(c.relaxed, c.clear, 1+c.blocked)
	return c
}

type hierarchyPairs struct {
	r, d   []hierarchySite
	rt, dt []hierarchyNode
	w      *areaWorld
}

func (h *hierarchyPairs) path(a, b hierarchySite) hierarchyCost {
	d := b.p.Subtract(a.p)
	if a.n.Dot(d) <= 0 || b.n.Dot(d) >= 0 {
		return hierarchyCost{}
	}
	// Lift only the receiver, just as in areaWorld.gather. The first actual
	// two-sided hit must be this donor's original triangle. Do not infer
	// visibility from another sample, the lamp, or a screen-space depth.
	hit, ok := h.w.tree.Intersect(tinybvh.Ray{Origin: a.p, Direction: d.Normal(), Limit: matrix.FloatMax})
	if ok && int(hit.Prim) == b.face {
		return hierarchyCost{clear: 1, exact: 1, relaxed: 1}
	}
	return hierarchyCost{blocked: 1}
}

// A postorder dynamic program over all node pairs, streaming a row per
// receiver-tree depth. Each receiver leaf tests each lit donor once.
func (h *hierarchyPairs) branch(i int, scratch []hierarchyCost) []hierarchyCost {
	node := h.rt[i]
	row := scratch[:len(h.dt)]
	if node.left < 0 {
		for j, d := range h.dt {
			if d.left < 0 {
				row[j] = h.path(h.r[node.site], h.d[d.site])
			} else {
				row[j] = hierarchyJoin(row[d.left], row[j-1])
			}
		}
		return row
	}
	left := h.branch(node.left, scratch)
	right := h.branch(i-1, scratch[len(h.dt):])
	h.reduce(left, right)
	return left
}

func (h *hierarchyPairs) reduce(left, right []hierarchyCost) {
	for j, d := range h.dt {
		both := hierarchyJoin(left[j], right[j])
		if d.left >= 0 && both.blocked != 0 && both.clear != 0 {
			// The child columns already contain the parent receiver row.
			across := hierarchyJoin(left[d.left], left[j-1])
			both.exact = min(both.exact, across.exact)
			both.relaxed = min(both.relaxed, across.relaxed)
		}
		left[j] = both
	}
}

func (h *hierarchyPairs) solve() hierarchyCost {
	h.rt, h.dt = hierarchyTree(h.r), hierarchyTree(h.d)
	root := len(h.rt) - 1
	work := func(id int) []hierarchyCost {
		scratch := make([]hierarchyCost, (bits.Len(uint(len(h.r)))+2)*len(h.dt))
		return h.branch(id, scratch)
	}
	if root == 0 {
		return work(0)[len(h.dt)-1]
	}
	done := make(chan []hierarchyCost, 1)
	go func() { done <- work(h.rt[root].left) }()
	right := work(root - 1)
	left := <-done
	h.reduce(left, right)
	return left[len(h.dt)-1]
}

func TestVisibleHierarchy(t *testing.T) {
	dir := os.Getenv("KAIJU_GI_CHART_INPUT")
	if dir == "" || matrix.FloatBits != 32 || os.Getenv("KAIJU_GI_VISIBLE_REF") != "1" {
		t.Skip("set KAIJU_GI_CHART_INPUT and KAIJU_GI_VISIBLE_REF=1")
	}
	if os.Getenv("KAIJU_GI_POLYGON_LIGHT") == "1" {
		t.Fatal("requires the fixed area-split donor control")
	}
	for _, name := range []string{"gallery", "textured", "nocturne"} {
		t.Run(name, func(t *testing.T) {
			parts := visibleParts(t, dir, name)
			faces, donors := visibleDonors(t, dir, name, parts)
			layout, err := BuildCompact(parts, 512, 256, 4)
			if err != nil {
				t.Fatal(err)
			}
			r := newVisibleRaster(t, parts, layout)
			r.project(t, visibleTourView(name, 12))
			s := newVisibleSupport(t, parts, layout)
			s.detail = newVisibleDetail(t, parts, layout)
			q := activeFirstQueries(t, r, s)
			lamp, power := visibleLamp(name, 12)
			if power <= 0 {
				t.Fatal("missing source")
			}
			w := newAreaWorld(t, faces, donors)
			p := polygonRoots(t, w, parts)
			p.build(t, 32768, lamp.Position)
			work := w.relight(t, p.pool, lamp)
			h := hierarchyPairs{w: w}
			for i, x := range q {
				// Keep even opaque metal taps in the receiver tree. A
				// certainly zero diffuse multiplier needs no interaction.
				n := w.normals[x.Face]
				if donors[x.Face].tint == (matrix.Vec3{}) {
					n = matrix.Vec3{}
				}
				h.r = append(h.r, hierarchySite{x.Position.Add(w.lifts[x.Face]), n, x.Face, i})
			}
			for i, x := range p.pool {
				if x.light != (matrix.Vec3{}) {
					h.d = append(h.d, hierarchySite{x.p, w.normals[x.face], x.face, i})
				}
			}
			total := len(h.r) * len(h.d)
			if len(h.d) != work.lit || total == 0 || total > 1<<28 || s.validationBlocked != 0 {
				t.Fatal("invalid active matrix", total)
			}
			c := h.solve()
			if c.clear == 0 || c.blocked == 0 || c.exact > c.clear || c.relaxed > c.exact || int(c.clear+c.blocked) > total {
				t.Fatal("invalid visibility cover", c)
			}
			lower := max(0, int(c.relaxed)-2048)
			t.Logf("tick 12 ramp %d lit %d pairs %d facing %d clear %d blocked %d exact rectangles %d relaxed units %d minimum products after 2048 residuals %d illustrative bytes at 16B %d rejected %t",
				len(q), len(h.d), total, c.clear+c.blocked, c.clear, c.blocked, c.exact, c.relaxed, lower, 16*lower, lower > 131072)
		})
	}
}

func TestVisibleHierarchyCover(t *testing.T) {
	// One blocked corner in a 4x4 rectangle of clear paths. Exact
	// subdivision costs four products. The optimistic relaxation permits
	// a single product with one blocked exception, at total cost two.
	clear := hierarchyCost{clear: 1, exact: 1, relaxed: 1}
	blocked := hierarchyCost{blocked: 1}
	h := hierarchyPairs{dt: hierarchyTree(make([]hierarchySite, 4))}
	rows := make([][]hierarchyCost, 4)
	for i := range rows {
		row := make([]hierarchyCost, len(h.dt))
		for j, d := range h.dt {
			switch {
			case d.left >= 0:
				row[j] = hierarchyJoin(row[d.left], row[j-1])
			case i == 0 && d.site == 0:
				row[j] = blocked
			default:
				row[j] = clear
			}
		}
		rows[i] = row
	}
	h.reduce(rows[0], rows[1])
	h.reduce(rows[2], rows[3])
	h.reduce(rows[0], rows[2])
	if got := rows[0][len(h.dt)-1]; got != (hierarchyCost{clear: 15, blocked: 1, exact: 4, relaxed: 2}) {
		t.Fatal(got)
	}
	if got := hierarchyJoin(clear, hierarchyCost{}); got != clear {
		t.Fatal("free facing pair", got)
	}
}
