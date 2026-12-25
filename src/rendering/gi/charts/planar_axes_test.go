// Copyright (c) 2015-present Brent Farris. MIT License.
package charts

import (
	"bytes"
	"encoding/json"
	"math"
	"os"
	"slices"
	"testing"

	"kaijuengine.com/matrix"
)

func TestPlanarAxes(t *testing.T) {
	for k := range 3 {
		for _, sign := range []matrix.Float{-1, 1} {
			point := func(x, y matrix.Float) matrix.Vec3 {
				var p matrix.Vec3
				p[k], p[(k+1)%3], p[(k+2)%3] = 5, x, sign*y
				return p
			}
			a, b, c, d := point(-4, -5), point(4, -5), point(4, 5), point(-4, 5)
			faces := []contactFace{{p: [3]matrix.Vec3{a, b, c}}, {p: [3]matrix.Vec3{a, c, d}}}
			markNeighbors(faces, 0, 2)
			grid := planarAxes(faces)
			if !equalPlanarGrid(grid[0], grid[1]) || grid[0].Origin != a || grid[0].Cols != 32 || grid[0].Rows != 40 {
				t.Fatal("missed axial grid", k, sign, grid)
			}
			for i, f := range faces {
				frame, err := makeCacheFrame(grid[i], f)
				if err != nil || frame.triangle.n != 3 {
					t.Fatal(grid[i], err)
				}
			}
		}
	}
}

func TestPlanarAxesGuard(t *testing.T) {
	check := func(a, b, c, d matrix.Vec3, same bool, join bool) {
		t.Helper()
		faces := []contactFace{{p: [3]matrix.Vec3{a, b, c}}, {p: [3]matrix.Vec3{b, a, d}}}
		if join {
			markNeighbors(faces, 0, 2)
		}
		grid := planarAxes(faces)
		if same {
			if !equalPlanarGrid(grid[0], grid[1]) {
				t.Fatal("missed planar pair", grid)
			}
		} else if grid[0] != pieceAxes(faces[0]) || grid[1] != pieceAxes(faces[1]) {
			t.Fatal("private projection changed", faces, grid)
		}
	}
	// Coplanar on z=x/4+y/2. A displacement even smaller than the
	// relative precision of the FP64 subtraction breaks the certificate.
	a, b, c, d := matrix.Vec3{1, 1, .75}, matrix.Vec3{-1, 0, -.25}, matrix.Vec3{}, matrix.Vec3{0, 1, .5}
	check(a, b, c, d, true, true)
	check(a, b, c, d, false, false)
	c[2] = 0x1p-70
	check(a, b, c, d, false, true)
	a, b, c, d = matrix.Vec3{}, matrix.Vec3{1, 1, 0}, matrix.Vec3{0, 1, 0}, matrix.Vec3{1, 0, 0}
	check(a, b, c, c, false, true)  // opposite normals
	check(a, b, c, d, false, false) // separate placements
	check(a, b.Scale(.1), c.Scale(.1), d.Scale(.1), false, true)
	// A long, narrow diagonal strip would blow up its bounding rectangle.
	check(a, b.Scale(10), matrix.Vec3{10, 10.01, 0}, matrix.Vec3{0, -.01, 0}, false, true)
}

func TestPlanarAxesTextured(t *testing.T) {
	checkPlanarAxes(t, os.Getenv("KAIJU_GI_INTERVAL_PLACEMENTS"))
}

func TestPlanarAxesGallery(t *testing.T) {
	checkPlanarAxes(t, os.Getenv("KAIJU_GI_GALLERY_PLACEMENTS"))
}

func checkPlanarAxes(t *testing.T, path string) {
	if path == "" || matrix.FloatBits != 32 {
		t.Skip("requires the corresponding player placement export")
	}
	var parts []Placement
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if err = json.Unmarshal(data, &parts); err != nil {
		t.Fatal(err)
	}
	l, err := BuildCompact(parts, 512, 256, 4)
	if err != nil {
		t.Fatal(err)
	}
	faces, err := contactGeometry(parts, l)
	if err != nil {
		t.Fatal(err)
	}
	if len(faces) != 916 && len(faces) != 276 {
		t.Skip("requires Gallery or textured placements")
	}
	grid := planarAxes(faces)
	changed := 0
	for i, f := range faces {
		if _, err := makeCacheFrame(grid[i], f); err != nil {
			t.Fatal(i, err)
		}
		if grid[i] != pieceAxes(f) {
			changed++
		}
	}
	for _, i := range []int{6, 118} {
		if !equalPlanarGrid(grid[i], grid[i+1]) {
			t.Fatal("lost coplanar edge", i)
		}
		t.Logf("faces=%d,%d axes=%+v", i, i+1, grid[i])
	}
	t.Logf("changed=%d/%d", changed, len(faces))
	a, err := BuildSeparatedPieceAtlas(parts, l)
	if err == nil {
		var stream bytes.Buffer
		if err = a.WriteBandPrepared(&stream); err != nil {
			t.Fatal("planar write", err)
		}
		copyAtlas, err := ReadBandPrepared(&stream, len(faces))
		if err != nil {
			t.Fatal("planar read", err)
		}
		extended := a
		if err := extended.PrepareFans(parts, l, nil, &stream); err != nil {
			t.Fatal("fan write", err)
		}
		if err := copyAtlas.PrepareFans(parts, Layout{}, &stream, nil); err != nil {
			t.Fatal("fan read", err)
		}
		if !slices.Equal(extended.fans, copyAtlas.fans) || !slices.Equal(extended.Taps, copyAtlas.Taps) || !slices.Equal(extended.Queries, copyAtlas.Queries) {
			t.Fatal("fan changed after reload")
		}
		t.Logf("display geometry rows=%d additional=%d words=%d", len(extended.Queries), extended.nFan, extended.FanWords())
	}
	if err != nil {
		t.Fatal(err)
	}
	rows := make(map[int]int, len(a.Taps))
	aliases, reused := 0, 0
	for row, tap := range a.Taps {
		rows[int(tap)] = row
		if row < len(a.shared) && a.shared[row] != 0 {
			aliases++
			if int(a.shared[row])-1 != row {
				reused++
			}
		}
	}
	t.Logf("atlas=%dx%d leaves=%d nodes=%d taps=%d bands=%d shared=%d aliases=%d fallback=%d depthExhausted=%d", a.Width, a.Height, len(a.Rects), len(a.Regions.Nodes)/5, len(a.Taps), len(a.bands), aliases, reused, a.Fallback, a.DepthExhausted)
	if len(faces) != 916 {
		return
	}
	// Public tick 361, consecutive pixel centers on the floor and plinth.
	var previous []int
	for _, probe := range []struct {
		x, y, face int
		p          matrix.Vec3
	}{
		{413, 650, 6, matrix.Vec3{-.937569, 0, 1.111414}}, {413, 651, 6, matrix.Vec3{-.935096, 0, 1.118288}},
		{955, 648, 7, matrix.Vec3{1.312917, 0, 1.097555}}, {955, 649, 7, matrix.Vec3{1.309436, 0, 1.104503}},
		{490, 451, 119, matrix.Vec3{-.840532, .552666, .099999994}}, {490, 452, 118, matrix.Vec3{-.840726, .546867, .099999994}},
	} {
		k := a.owner(uint32(probe.face), probe.p, nil)
		if k == cacheUnknown {
			t.Errorf("unknown %v", probe)
			continue
		}
		ax, r := a.Axes[probe.face], a.Rects[k]
		d := probe.p.Subtract(ax.Origin)
		x := matrix.Float(r.X) + min(matrix.Float(r.W-1), max(0, d.Dot(ax.U)-matrix.Float(r.U))) + .5
		y := matrix.Float(r.Y) + min(matrix.Float(r.H-1), max(0, d.Dot(ax.V)-matrix.Float(r.V))) + .5
		x -= .5
		y -= .5
		var from, to []int
		for j := int(y); j <= int(math.Ceil(float64(y))); j++ {
			for i := int(x); i <= int(math.Ceil(float64(x))); i++ {
				row, ok := rows[i+j*a.Width]
				if !ok {
					t.Fatal("unknown tap", i, j)
				}
				from = append(from, row)
				if s := a.shared[row]; s != 0 {
					row = int(s) - 1
				}
				to = append(to, row)
			}
		}
		t.Logf("xy=%d,%d face=%d key=%d rows=%v sharedSource=%v", probe.x, probe.y, probe.face, k, from, to)
		if previous == nil {
			previous = to
		} else {
			if len(to) != 4 || !slices.Equal(previous, to) {
				t.Errorf("discontinuous knot identities at %d,%d", probe.x, probe.y)
			}
			previous = nil
		}
	}
}
