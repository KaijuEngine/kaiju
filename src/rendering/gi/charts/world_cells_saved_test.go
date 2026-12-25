// Copyright (c) 2015-present Brent Farris. MIT License.

package charts

import (
	"encoding/json"
	"math"
	"os"
	"path/filepath"
	"testing"

	"kaijuengine.com/matrix"
)

// Count from the saved coordinates at double precision in either build.
// This audit estimates working sets. It does not allocate a renderer pool.
type worldPoint = matrix.Vec3T[float64]
type worldMesh struct {
	Name        string
	Positions   []worldPoint
	Translation worldPoint
	Indices     []int
}

// Clip to the six cell planes. One plane adds at most one vertex to
// a convex polygon. The face AABB loop assigns axis-aligned triangles
// on a boundary to floor(4*P) alone. Discard edge/vertex touches.
func worldPiece(p [3]worldPoint, cell [3]int, axis int) (float64, int) {
	var a, b [9]worldPoint
	copy(a[:], p[:])
	src, dst := a[:3], b[:0]
	for k, x := range cell {
		for side := range 2 {
			edge, sign := float64(x+side), float64(1-2*side)
			prev := src[len(src)-1]
			d := (prev[k] - edge) * sign
			for _, v := range src {
				e := (v[k] - edge) * sign
				if d*e < 0 {
					cross := prev.Add(v.Subtract(prev).Scale(d / (d - e)))
					cross[k] = edge
					dst = append(dst, cross)
				}
				if e >= 0 {
					dst = append(dst, v)
				}
				prev, d = v, e
			}
			if len(dst) < 3 {
				return 0, 0
			}
			src, dst = dst, src[:0]
		}
	}
	var area float64
	var tris int
	for k := 2; k < len(src); k++ {
		x := math.Abs(src[k-1].Subtract(src[0]).Cross(src[k].Subtract(src[0]))[axis])
		area += x
		if x > 1e-14 {
			tris++
		}
	}
	return area, tris
}

type worldCounts struct {
	faces, candidates, pieces, triangles int
	cells, lobes, multiple, maxPlanes    int
}

func worldOccupancy(t *testing.T, meshes []worldMesh) worldCounts {
	t.Helper()
	var c worldCounts
	cells := map[[3]int]bool{}
	// Plane count is a collision warning, never a test of connectivity.
	type support struct {
		key   worldKey
		plane [4]int64
	}
	supports := map[support]bool{}
	lobes := map[worldKey]int{}
	for _, m := range meshes {
		if len(m.Indices) == 0 || len(m.Indices)%3 != 0 || len(m.Indices)/3 > 65536-c.faces {
			t.Fatal("invalid mesh", m.Name)
		}
		for base := 0; base < len(m.Indices); base += 3 {
			var p [3]worldPoint
			for i := range p {
				p[i] = m.Positions[m.Indices[base+i]].Add(m.Translation).Scale(4)
			}
			n := p[1].Subtract(p[0]).Cross(p[2].Subtract(p[0]))
			axis := 0
			var lo, hi [3]int
			count := 1
			for k := range 3 {
				if math.Abs(n[k]) > math.Abs(n[axis]) {
					axis = k
				}
				a, b := min(p[0][k], p[1][k], p[2][k]), max(p[0][k], p[1][k], p[2][k])
				if !(a >= -4e6 && b <= 4e6) {
					t.Fatal("invalid coordinate")
				}
				lo[k] = int(math.Floor(a))
				hi[k] = max(lo[k]+1, int(math.Ceil(b)))
				if hi[k]-lo[k] > (1<<20-c.candidates)/count {
					t.Fatal("world-cell enumeration exceeds cap")
				}
				count *= hi[k] - lo[k]
			}
			c.faces++
			c.candidates += count
			expected := math.Abs(n[axis])
			if !(expected > 0) {
				t.Fatal("degenerate face", m.Name, base/3)
			}
			n = n.Shrink(math.Sqrt(n.LengthSquared()))
			var s support
			s.key.axis = 2 * axis
			if n[axis] < 0 {
				s.key.axis++
			}
			for k, x := range [4]float64{n[0], n[1], n[2], n.Dot(p[0])} {
				s.plane[k] = int64(math.Round(x * 1e5))
			}
			var sum float64
			for x := lo[0]; x < hi[0]; x++ {
				for y := lo[1]; y < hi[1]; y++ {
					for z := lo[2]; z < hi[2]; z++ {
						s.key.cell = [3]int{x, y, z}
						area, tris := worldPiece(p, s.key.cell, axis)
						if area <= 1e-14 {
							continue
						}
						sum += area
						c.pieces++
						c.triangles += tris
						cells[s.key.cell] = true
						if !supports[s] {
							supports[s] = true
							lobes[s.key]++
						}
					}
				}
			}
			if sum == 0 || math.Abs(sum-expected) > 1e-10*max(1, expected) {
				t.Fatal("lost projected area", m.Name, base/3, sum, expected)
			}
		}
	}
	c.cells, c.lobes = len(cells), len(lobes)
	for _, v := range lobes {
		if v > 1 {
			c.multiple++
		}
		c.maxPlanes = max(c.maxPlanes, v)
	}
	return c
}

func TestWorldCellsHalfOpen(t *testing.T) {
	// A cell-aligned sheet covers four cells, two of which lie on its
	// diagonal. Touching points in the remaining cells have no area.
	sheet := worldMesh{Positions: []worldPoint{{-.25, 0, 0}, {-.25, 0, .5}, {.25, 0, .5}, {.25, 0, 0}}, Indices: []int{0, 1, 2, 0, 2, 3}}
	c := worldOccupancy(t, []worldMesh{sheet})
	if c.cells != 4 || c.lobes != 4 || c.pieces != 6 || c.multiple != 0 || c.candidates != 8 || c.triangles != 8 {
		t.Fatal("double-counted cell boundary", c)
	}
}

func TestWorldCellsSaved(t *testing.T) {
	dir := os.Getenv("KAIJU_GI_CHART_INPUT")
	if dir == "" {
		t.Skip("set KAIJU_GI_CHART_INPUT to chartcheck.py outputs")
	}
	for _, test := range []struct {
		name                 string
		faces, cells, pieces int
	}{
		{"ceramic", 640, 148, 1626}, {"gallery", 276, 12639, 19214}, {"textured", 916, 12759, 20840}, {"nocturne", 36308, 21642, 163407},
	} {
		t.Run(test.name, func(t *testing.T) {
			file := test.name
			if file == "gallery" {
				file = "textured"
			}
			data, err := os.ReadFile(filepath.Join(dir, file+".json"))
			if err != nil {
				t.Fatal(err)
			}
			var scene struct{ Objects []worldMesh }
			if err = json.Unmarshal(data, &scene); err != nil {
				t.Fatal(err)
			}
			if test.name == "gallery" {
				var room []worldMesh
				for _, m := range scene.Objects {
					if m.Name != "Stock ceramic" && m.Name != "Studio ceramic" {
						room = append(room, m)
					}
				}
				scene.Objects = room
			}
			c := worldOccupancy(t, scene.Objects)
			t.Logf("%d faces, %d cells, %d signed lobes, %d multi-plane lobes (max %d), %d face-cell pieces, %d triangles if fully split, %d AABB entries", c.faces, c.cells, c.lobes, c.multiple, c.maxPlanes, c.pieces, c.triangles, c.candidates)
			if c.faces != test.faces || c.cells != test.cells || c.pieces != test.pieces {
				t.Fatal("saved occupancy changed")
			}
			// Preserve the other pools in BUDGET.md: geometry 6 MB, source
			// data 2, dependencies 2, CPU 3, uploads 2 and reconstruction 1.
			// Replace site/link/incident/chart pools with a direct R32 map
			// per face AABB, 48 bytes of state per site and two directional
			// arrays. Six signed Cartesian cosine lobes, three sampled per
			// general normal. No price here for extra contact splits, guards,
			// driver padding or retirement beyond the existing allowances.
			const rest = 16_000_000
			peak := func(bytesPerLobe int) int { return rest + 4*c.candidates + c.pieces*(48+2*6*bytesPerLobe) }
			t.Logf("one unguarded RGBA16F field %d B, unmerged double-buffer model %d B, RGB9E5 model %d B, R32 + three RGBA16F reads = 28 logical B/fragment (%d B per 720p layer)", 48*c.cells, peak(8), peak(4), 28*1280*720)
			if test.name == "nocturne" && (peak(8) <= 32_000_000 || peak(4) <= 32_000_000) {
				t.Fatal("revisit unmerged model")
			}
		})
	}
}
