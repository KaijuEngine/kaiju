// Copyright (c) 2015-present Brent Farris. MIT License.

package charts

import (
	"math"
	"testing"
)

func ruledPolygon(v ...cacheUV) (p cachePoly) {
	p.n = copy(p.points[:], v)
	return p
}

func TestRuledGrid(t *testing.T) {
	for _, tc := range []struct {
		name                    string
		p                       cachePoly
		width, height, stations int
	}{
		{"small", ruledPolygon(cacheUV{1, 0}, cacheUV{1.25, 0}, cacheUV{1, .25}), 1, 1, 0},
		{"sliver", ruledPolygon(cacheUV{0, 0}, cacheUV{0, 2}, cacheUV{-.00002, .5}), 3, 1, 2},
		{"line", ruledPolygon(cacheUV{0, 0}, cacheUV{.7, 0}, cacheUV{.32, .1}), 2, 1, 2},
		{"taper", ruledPolygon(cacheUV{0, 0}, cacheUV{4, 0}, cacheUV{1, 2}), 5, 3, 3},
		{"straight subdivision", ruledPolygon(cacheUV{0, 0}, cacheUV{2, 0}, cacheUV{4, 0}, cacheUV{2.5, 1}, cacheUV{1, 2}), 5, 3, 3},
		{"turned", ruledPolygon(cacheUV{0, 0}, cacheUV{2, 0}, cacheUV{2, 2}, cacheUV{0, 2}), 4, 4, 3},
	} {
		t.Run(tc.name, func(t *testing.T) {
			g, err := newRuledGrid(tc.p)
			if err != nil || g.width != tc.width || g.height != tc.height || len(g.stations) != tc.stations {
				t.Fatal(g, err)
			}
			for y := range g.height {
				for x := range g.width {
					q := g.sample(x, y)
					a := tc.p.points[tc.p.n-1]
					for _, b := range tc.p.points[:tc.p.n] {
						e, d := b.Subtract(a), q.Subtract(a)
						if !(e[0]*d[1]-e[1]*d[0] > 0) {
							t.Fatal("sample not strictly inside", q, a, b)
						}
						a = b
					}
					uv := g.mapPoint(q)
					if !(uv[0] >= 0 && uv[0] <= float64(g.width-1) && uv[1] >= 0 && uv[1] <= float64(g.height-1)) {
						t.Fatal("address out of range", uv)
					}
					if x > 0 && x < g.width-1 && (math.Abs(uv[0]-float64(x)) > .01 || math.Abs(uv[1]-float64(y)) > .01) {
						t.Fatal("round trip", x, y, uv)
					}
				}
			}
		})
	}
}

func TestRuledMap(t *testing.T) {
	g, err := newRuledGrid(ruledPolygon(cacheUV{0, 0}, cacheUV{4, 0}, cacheUV{1, 2}))
	if err != nil {
		t.Fatal(err)
	}
	// The opposite sides of this triangle at x=.5 and x=2.5 are y=0 and y=1.
	for _, x := range []float64{.5, 2.5} {
		for _, y := range []float64{0, .125, .5, .75, 1} {
			if got := g.mapPoint(cacheUV{x, y}); got != (cacheUV{x, 2 * y}) {
				t.Fatal("wrong station interpolation", x, y, got)
			}
		}
	}
	for _, p := range []cachePoly{
		{}, ruledPolygon(cacheUV{0, 0}, cacheUV{1, 0}, cacheUV{2, 0}),
		ruledPolygon(cacheUV{0, 0}, cacheUV{2, 0}, cacheUV{.5, .5}, cacheUV{0, 2}),
		ruledPolygon(cacheUV{0, 0}, cacheUV{1, 0}, cacheUV{math.NaN(), 1}),
	} {
		if _, err := newRuledGrid(p); err == nil {
			t.Fatal("accepted invalid polygon", p)
		}
	}
}
