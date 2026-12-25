// Copyright (c) 2015-present Brent Farris. MIT License.
package charts

import (
	"encoding/json"
	"math"
	"os"
	"reflect"
	"slices"
	"testing"
)

func TestConformSliver(t *testing.T) {
	d := math.Ldexp(1, -50)
	p := cachePoly{n: 3}
	copy(p.points[:], []cacheUV{{1 - d, 0}, {1 + d, 0}, {1, 1}})
	for _, side := range []bool{false, true} {
		q := conformClip(p, 0, 1, side)
		if !conformArea(&q) || q.n != 3 {
			t.Fatalf("lost nonempty half of narrow triangle %v", q.points[:q.n])
		}
	}
	p.points[2] = cacheUV{1, 0}
	if conformArea(&p) {
		t.Fatal("accepted collinear line")
	}
	// The ordinary FP64 determinant of these two points is zero.
	copy(p.points[:], []cacheUV{{0, 0}, {1, 1 + d}, {1 - d, 1}})
	if !conformArea(&p) {
		t.Fatal("lost nonzero determinant on cancellation")
	}
}

func TestConformJunctions(t *testing.T) {
	s := math.Nextafter(.5, 1)
	in := []cacheUV{{0, 0}, {1, 0}, {1, 1}, {0, 1}}
	points := []cacheUV{{s, 0}, {0, .2}, {.5, 0}, {.5, 0}, {.5, 1}, {.2, 1}, {0, 0}, {.5, 1e-15}, {1, 0}}
	want := []cacheUV{{0, 0}, {.5, 0}, {s, 0}, {1, 0}, {1, 1}, {.5, 1}, {.2, 1}, {0, 1}, {0, .2}}
	for range 2 {
		if got := conformRing(in, points); !slices.Equal(got, want) {
			t.Fatalf("inserted %v, want %v", got, want)
		}
		slices.Reverse(points)
	}
}

func TestConformCells(t *testing.T) {
	if os.Getenv("KAIJU_GI_INTERVAL_PLACEMENTS") == "" && os.Getenv("KAIJU_GI_GALLERY_PLACEMENTS") == "" {
		t.Skip("provide exported player placements")
	}
	for _, name := range []string{"KAIJU_GI_INTERVAL_PLACEMENTS", "KAIJU_GI_GALLERY_PLACEMENTS"} {
		path := os.Getenv(name)
		if path == "" {
			continue
		}
		data, err := os.ReadFile(path)
		if err != nil {
			t.Fatal(err)
		}
		var parts []Placement
		if err = json.Unmarshal(data, &parts); err != nil {
			t.Fatal(err)
		}
		l, err := BuildCompact(parts, 512, 256, 4)
		if err != nil {
			t.Fatal(err)
		}
		geo, err := contactGeometry(parts, l)
		if err != nil {
			t.Fatal(err)
		}
		a, err := BuildSeparatedPieceAtlas(parts, l)
		if err != nil {
			t.Fatal(err)
		}
		type cell struct {
			grid CacheAxes
			x, y int
		}
		cells := map[cell][]cachePoly{}
		mismatch := map[cell]bool{}
		taps := map[int]int{}
		for i, v := range a.Taps {
			id := i + 1
			if i < len(a.shared) && a.shared[i] != 0 {
				id = int(a.shared[i])
			}
			taps[int(v)] = id
		}
		keys := map[cell][4]int{}
		err = a.conformCells(geo, func(key, x, y int, p cachePoly) error {
			k := cell{a.Axes[a.Regions.Faces[key]], x, y}
			k.grid.Cols, k.grid.Rows = 0, 0
			r := a.Rects[key]
			var q [4]int
			for i := range q {
				q[i] = taps[r.X+x-r.U+i%2+(r.Y+y-r.V+i/2)*a.Width]
				if q[i] == 0 {
					mismatch[k] = true
				}
			}
			if old, ok := keys[k]; ok && old != q {
				mismatch[k] = true
			}
			keys[k] = q
			cells[k] = append(cells[k], p)
			return nil
		})
		if err != nil {
			t.Fatal(err)
		}
		var all, cut, conflicts [3]int
		var repair [3]int
		for k, pieces := range cells {
			if mismatch[k] && len(pieces) > 1 {
				repair[0]++
				repair[1] += len(pieces)
				for _, p := range pieces {
					repair[2] += p.n
				}
			}
			all[0]++
			if len(pieces) > 1 {
				conflicts[0]++
			}
			clipped := false
			for _, p := range pieces {
				all[1]++
				all[2] += p.n
				if len(pieces) > 1 {
					conflicts[1]++
					conflicts[2] += p.n
				}
				full := p.n == 4
				for _, q := range p.points[:p.n] {
					full = full && q[0] == math.Floor(q[0]) && q[1] == math.Floor(q[1])
				}
				if !full {
					cut[1]++
					cut[2] += p.n
					clipped = true
				}
			}
			if clipped {
				cut[0]++
			}
		}
		t.Logf("repair=%v", repair)
		patches, err := a.conformPatches(geo)
		if err != nil {
			t.Fatal(err)
		}
		if len(patches) != repair[1] {
			t.Fatalf("got %d patches, expected %d", len(patches), repair[1])
		}
		again, err := a.conformPatches(geo)
		if err != nil || !reflect.DeepEqual(patches, again) {
			t.Fatalf("nondeterministic patches %v", err)
		}
		type site struct {
			k int
			q cacheUV
		}
		vertices := map[site]bool{}
		off := map[site]bool{}
		pure := map[site]bool{}
		type planeVertex struct {
			grid CacheAxes
			q    cacheUV
		}
		planar := map[planeVertex]bool{}
		device := map[site]bool{}
		count := 0
		var collapsed, longest int
		for i, p := range patches {
			g := a.Axes[a.Regions.Faces[p.key]]
			g.Cols, g.Rows = 0, 0
			if !mismatch[cell{g, p.x, p.y}] {
				t.Fatal("matched sources included for repair")
			}
			if i > 0 {
				prev := patches[i-1]
				if slices.Compare([]int{prev.key, prev.y, prev.x}, []int{p.key, p.y, p.x}) >= 0 {
					t.Fatal("patches out of order")
				}
			}
			var area, localArea float64
			local := func(q cacheUV) cacheUV {
				return cacheUV{float64(float32(q[0] - float64(p.x))), float64(float32(q[1] - float64(p.y)))}
			}
			longest = max(longest, len(p.vertices))
			for j, q := range p.vertices {
				r := p.vertices[(j+1)%len(p.vertices)]
				u, v := q.Subtract(p.vertices[0]), r.Subtract(p.vertices[0])
				area += u[0]*v[1] - u[1]*v[0]
				u, v = local(q).Subtract(local(p.vertices[0])), local(r).Subtract(local(p.vertices[0]))
				localArea += u[0]*v[1] - u[1]*v[0]
				if slices.Contains(p.vertices[:j], q) {
					t.Fatalf("duplicate vertex %v in %+v", q, p)
				}
				count++
				vertices[site{p.key, q}] = true
				if q[0] != math.Floor(q[0]) || q[1] != math.Floor(q[1]) {
					off[site{p.key, q}] = true
					pure[site{int(a.Regions.Faces[p.key]), q}] = true
					planar[planeVertex{g, q}] = true
					q = cacheUV{float64(float32(q[0])), float64(float32(q[1]))}
					if q[0] != math.Floor(q[0]) || q[1] != math.Floor(q[1]) {
						device[site{p.key, q}] = true
					}
				}
			}
			if !(area > 0) {
				t.Fatalf("nonpositive area %v in patch %+v", area, p)
			}
			if localArea <= 0 {
				collapsed++
			}
		}
		t.Logf("nonlatticeByGrid=%d largestRing=%d localF32Collapsed=%d keyF32OffGrid=%d", len(planar), longest, collapsed, len(device))
		t.Logf("patches=%d fanTriangles=%d perKeyVertices=%d nonlatticeByKey=%d nonlatticeByFace=%d extraRowsPrivate=%d", len(patches), count, len(vertices), len(off), len(pure), len(patches)+len(off))
		t.Logf("faces=%d taps=%d [cells,polygons,vertices] all=%v cut=%v conflict=%v", len(geo), len(a.Taps), all, cut, conflicts)
	}
}

func TestPrivateRuntimeFans(t *testing.T) {
	path := os.Getenv("KAIJU_GI_GALLERY_PLACEMENTS")
	if path == "" {
		t.Skip("requires exported Gallery placements")
	}
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	var parts []Placement
	if err = json.Unmarshal(data, &parts); err != nil {
		t.Fatal(err)
	}
	l, err := BuildCompact(parts, 512, 256, 4)
	if err != nil {
		t.Fatal(err)
	}
	a, err := BuildPrivatePieceAtlas(parts, l)
	if err != nil {
		t.Fatal(err)
	}
	for _, id := range a.shared {
		if id != 0 {
			t.Fatal("unexpected packet alias")
		}
	}
	n := len(a.Taps)
	a.MatchRing()
	if err = a.PrepareFans(parts, l, nil, nil); err != nil {
		t.Fatal(err)
	}
	used := make([]bool, a.Width*a.Height)
	for _, tap := range a.Taps {
		if used[tap] {
			t.Fatal("duplicate texel")
		}
		used[tap] = true
	}
	t.Logf("before %d private %d words %d", n, len(a.Taps), a.FanWords())
	if len(a.Taps) > 40000 || len(a.Taps) <= n || a.DepthExhausted != 0 || a.Unrepresented != 0 {
		t.Fatal("private capacity or coverage")
	}
}
