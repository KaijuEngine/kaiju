// Copyright (c) 2015-present Brent Farris. MIT License.

package charts

import (
	"math"
	"os"
	"testing"

	"kaijuengine.com/matrix"
)

// One certificate per 320x180 first hit. Keep the complete request path
// for the radius calculation and at most four oriented planes for replay.
type cacheCertificate struct {
	root, depth                int
	leaf                       uint32
	u, v, radius, shaderRadius matrix.Float
	path                       [4]cacheLine
}

func cacheCertInside(a CacheAxes, u, v matrix.Float) bool {
	return u >= 0 && v >= 0 && u < matrix.Float(a.Cols) && v < matrix.Float(a.Rows)
}

// Bound the two products and two adds for any UV in the root. Include
// both FP32 reassociation and an absolute allowance for flushed inputs.
func cacheCertMargin(l cacheLine, u, v matrix.Float) float64 {
	x, y := math.Floor(float64(u))+1, math.Floor(float64(v))+1
	return 8*0x1p-24*(math.Abs(float64(l[0]))*x+math.Abs(float64(l[1]))*y+math.Abs(float64(l[2]))) + 8*0x1p-126*(1+x+y)
}

func makeCacheCertificate(t *testing.T, r CacheRegions, a CacheAxes, base int, u, v matrix.Float) cacheCertificate {
	if !cacheCertInside(a, u, v) {
		return cacheCertificate{}
	}
	at := base + int(v)*a.Cols + int(u)
	c := cacheCertificate{root: at, u: u, v: v, leaf: r.Roots[at], shaderRadius: 1}
	radius := math.Inf(1)
	for c.leaf != cacheUnknown && c.leaf&cacheBranch != 0 {
		n := r.Nodes[c.leaf&^cacheBranch:]
		l := cacheLine{math.Float32frombits(n[0]), math.Float32frombits(n[1]), math.Float32frombits(n[2])}
		// Mirror the single precision GPU calculation independently of
		// the oriented double precision box below.
		x, y, z := matrix.Float(l[0]), matrix.Float(l[1]), matrix.Float(l[2])
		gradient := matrix.Abs(x) + matrix.Abs(y)
		errorBound := 0.000004*(matrix.Abs(x*u)+matrix.Abs(y*v)+matrix.Abs(z)+gradient) + 1e-30
		c.shaderRadius = min(c.shaderRadius, (matrix.Abs(x*u+y*v+z)-errorBound)/max(gradient, 1e-30))
		if u*matrix.Float(l[0])+v*matrix.Float(l[1])+matrix.Float(l[2]) < 0 {
			c.leaf = n[3]
			l = cacheLine{-l[0], -l[1], -l[2]}
		} else {
			c.leaf = n[4]
		}
		if c.depth < len(c.path) {
			c.path[c.depth] = l
		}
		c.depth++
		// Oriented distance is positive on the selected side. If FP32
		// picked an uncertain side, decline the entire box.
		d := l.value(cacheUV{float64(u), float64(v)}) - cacheCertMargin(l, u, v)
		norm := math.Abs(float64(l[0])) + math.Abs(float64(l[1]))
		if !(d > 0 && norm > 0) {
			radius = 0
		} else {
			radius = min(radius, d/norm)
		}
	}
	if c.leaf == cacheUnknown || c.depth == 0 {
		return cacheCertificate{}
	}
	if want, depth := r.locateUV(t, a, base, u, v); want != c.leaf || depth != c.depth {
		t.Fatal("request path disagrees with full lookup")
	}
	// Round inward before the native FP32 distance comparison.
	c.radius = matrix.Float(math.Nextafter32(float32(radius), 0))
	return c
}

func (c *cacheCertificate) acceptsPath(u, v matrix.Float) bool {
	if c.depth > len(c.path) {
		return false
	}
	for _, l := range c.path[:c.depth] {
		if !(l.value(cacheUV{float64(u), float64(v)}) > cacheCertMargin(l, u, v)) {
			return false
		}
	}
	return true
}

type cacheCertHits struct{ pixels, steps int }

func (h *cacheCertHits) add(depth int) {
	h.pixels++
	h.steps += depth
}

type cacheCertCounts struct {
	native, unknown, outside, noRequest, otherRoot, otherLeaf int
	split, same, path2, path4, box, hybrid2, hybrid4, shader  cacheCertHits
}

func (s *cacheCertCounts) check(t *testing.T, r CacheRegions, a CacheAxes, base int, u, v matrix.Float, c *cacheCertificate) {
	s.native++
	key, depth := r.locateUV(t, a, base, u, v)
	if depth == 0 {
		return
	}
	s.split.add(depth)
	if !cacheCertInside(a, u, v) {
		s.outside++
		return
	}
	if key == cacheUnknown {
		s.unknown++
	}
	if c.depth == 0 {
		if key != cacheUnknown {
			s.noRequest++
		}
		return
	}
	// The global root index includes placement, original face and cell.
	if c.root != base+int(v)*a.Cols+int(u) {
		if key != cacheUnknown {
			s.otherRoot++
		}
		return
	}
	// Compute both predicates before consulting the native oracle.
	box := max(matrix.Abs(u-c.u), matrix.Abs(v-c.v)) < c.radius
	shader := max(matrix.Abs(u-c.u), matrix.Abs(v-c.v)) < c.shaderRadius
	if shader && !box {
		t.Fatal("FP32 certificate outside independent bound")
	}
	path := c.acceptsPath(u, v)
	if key != c.leaf {
		if path || box {
			t.Fatal("certificate accepted wrong or unknown native leaf", key, c.leaf, depth, path, box)
		}
		if key != cacheUnknown {
			s.otherLeaf++
		}
		return
	}
	s.same.add(depth)
	if shader {
		s.shader.add(depth)
	}
	if box {
		s.box.add(depth)
	}
	if path {
		s.path4.add(depth)
	}
	if path && c.depth <= 2 {
		s.path2.add(depth)
	}
	if box || path {
		s.hybrid4.add(depth)
	}
	if box || path && c.depth <= 2 {
		s.hybrid2.add(depth)
	}
}

func TestCacheCertificate(t *testing.T) {
	dir := os.Getenv("KAIJU_GI_CHART_INPUT")
	if dir == "" || matrix.FloatBits != 32 {
		t.Skip("requires public FP32 chartcheck inputs")
	}
	for _, name := range []string{"gallery", "textured", "nocturne"} {
		t.Run(name, func(t *testing.T) {
			parts := visibleParts(t, dir, name)
			l, err := BuildCompact(parts, 512, 256, 4)
			if err != nil {
				t.Fatal(err)
			}
			r, axes, base := cacheFixture(t, parts, l)
			certs := make([]cacheCertificate, 320*180)
			var sums [2]cacheCertCounts
			for _, tick := range visibleTourSparse {
				v := visibleTourView(name, tick)
				low := v
				low.width, low.height, low.focal = v.width/4, v.height/4, v.focal/4
				clear(certs)
				probeDemand(t, parts, l, []demandView{low, v}, func(h demandHit) {
					p := matrix.NewVec3(h.Position[0], h.Position[1], h.Position[2])
					a, b := axes[h.Face], base[h.Face]
					d := p.Subtract(a.Origin)
					u, w := d.Dot(a.U), d.Dot(a.V)
					if h.View == 0 {
						certs[h.Y*low.width+h.X] = makeCacheCertificate(t, r, a, b, u, w)
						return
					}
					c := &certs[h.Y/4*low.width+h.X/4]
					sums[0].check(t, r, a, b, u, w, c)
					sums[1].check(t, r, a, b, p.Dot(a.U)-a.Origin.Dot(a.U), p.Dot(a.V)-a.Origin.Dot(a.V), c)
				})
			}
			for i, label := range []string{"relative", "affine"} {
				s := sums[i]
				if s.same.pixels == 0 || s.split.pixels != s.unknown+s.outside+s.noRequest+s.otherRoot+s.otherLeaf+s.same.pixels {
					t.Fatal("invalid split coverage", s)
				}
				t.Logf("%s %s poses %d native %d split %d steps %d outside %d unknown %d missing split request %d other root %d other leaf %d", name, label, len(visibleTourSparse), s.native, s.split.pixels, s.split.steps, s.outside, s.unknown, s.noRequest, s.otherRoot, s.otherLeaf)
				for j, h := range []cacheCertHits{s.same, s.path2, s.path4, s.box, s.hybrid2, s.hybrid4, s.shader} {
					mode := []string{"same", "2 planes", "4 planes", "box", "2 or box", "4 or box", "shader box"}[j]
					t.Logf("%s %s %s recovered %d (%.3f%% split), fallback %d (%.3f%% native) remaining steps %d", name, label, mode, h.pixels, 100*float64(h.pixels)/float64(s.split.pixels), s.split.pixels-h.pixels, 100*float64(s.split.pixels-h.pixels)/float64(s.native), s.split.steps-h.steps)
				}
			}
		})
	}
}
