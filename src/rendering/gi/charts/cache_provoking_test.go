// Copyright (c) 2015-present Brent Farris. MIT License.

package charts

import (
	"encoding/json"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

// Match faces to original vertex indices, never to positions. A selected
// corner k implies a cyclic rotation (k,k+1,k+2) modulo three. A -1 keeps
// the original order and requires a private copy of the first vertex.
func provokingCorners(t *testing.T, indices []uint32, vertices int) []int {
	t.Helper()
	if len(indices)%3 != 0 || vertices <= 0 {
		t.Fatal("invalid triangle list")
	}
	corner := make([]int, len(indices)/3)
	owner := make([]int, vertices)
	for i := range corner {
		corner[i] = -1
	}
	for i := range owner {
		owner[i] = -1
	}
	// Seed all distinct original first corners before spending a rotation.
	// The seed has the fewest rotations possible for its cardinality.
	for k := range 3 {
		for i := range corner {
			v := indices[3*i+k]
			if uint64(v) >= uint64(vertices) {
				t.Fatal("invalid source vertex", v)
			}
			if corner[i] < 0 && owner[v] < 0 {
				corner[i], owner[v] = k, i
			}
		}
	}
	// Add one match at a time at minimum additional rotation cost. Following
	// an occupied vertex releases the previous assignment and refunds its
	// rotation. Search from all unmatched faces, including previously blocked
	// ones. This is an offline bound, not a per-frame scheduler.
	n := len(corner)
	dist, prev := make([]int, n), make([]int, n)
	queued, queue := make([]bool, n), make([]int, 0, n)
	cost := [3]int{0, 1, 1}
	for {
		queue = queue[:0]
		best, end := n+1, -1
		for i, k := range corner {
			dist[i], prev[i] = n+1, -1
			if k < 0 {
				dist[i], queued[i] = 0, true
				queue = append(queue, i)
			}
		}
		for head := 0; head < len(queue); head++ {
			i := queue[head]
			queued[i] = false
			for k := range 3 {
				at := 3*i + k
				d := dist[i] + cost[k]
				j := owner[indices[at]]
				if j < 0 {
					if d < best {
						best, end = d, at
					}
					continue
				}
				d -= cost[corner[j]]
				if d < dist[j] {
					dist[j], prev[j] = d, at
					if !queued[j] {
						queued[j] = true
						queue = append(queue, j)
					}
				}
			}
		}
		if end < 0 {
			break
		}
		for end >= 0 {
			i := end / 3
			owner[indices[end]], corner[i] = i, end%3
			end = prev[i]
		}
	}
	// Independently certify cardinality. The unreachable faces together
	// with all vertices incident to reachable faces cover every edge.
	covered := make([]bool, vertices)
	matches, cover := 0, 0
	for i, k := range corner {
		if k >= 0 {
			if owner[indices[3*i+k]] != i {
				t.Fatal("shared provoking vertex", i)
			}
			matches++
		}
		if dist[i] > n {
			cover++
			continue
		}
		for _, v := range indices[3*i : 3*i+3] {
			if !covered[v] {
				covered[v] = true
				cover++
			}
		}
	}
	if matches != cover {
		t.Fatalf("matching %d differs from cover %d", matches, cover)
	}
	return corner
}

func TestCacheProvokingMatching(t *testing.T) {
	for _, test := range []struct {
		indices            []uint32
		matched, rotations int
	}{
		{[]uint32{0, 1, 2, 1, 2, 3}, 2, 0},
		{[]uint32{0, 1, 2, 0, 2, 3}, 2, 1},
		// An alternating path must move one of the original first corners.
		{[]uint32{0, 1, 2, 1, 2, 3, 2, 0, 1, 0, 2, 1}, 4, 2},
		// Five vertices overall are enough, but four faces share only three.
		{[]uint32{0, 1, 2, 0, 1, 2, 0, 1, 2, 0, 1, 2, 3, 4, 0}, 4, 2},
	} {
		n, rotated := 0, 0
		for _, k := range provokingCorners(t, test.indices, 5) {
			if k >= 0 {
				n++
			}
			if k > 0 {
				rotated++
			}
		}
		if n != test.matched || rotated != test.rotations {
			t.Fatal(test.indices, n, rotated)
		}
	}
}

func TestCacheProvokingPublic(t *testing.T) {
	dir := os.Getenv("KAIJU_GI_CHART_INPUT")
	if dir == "" {
		t.Skip("requires public chartcheck exports")
	}
	for _, want := range []struct {
		scene                                      string
		placed, matched, conflicts, rotated, saved int
	}{
		{"gallery", 276, 276, 138, 138, 75072},
		{"textured", 916, 680, 312, 196, 81344},
		{"nocturne", 36308, 36308, 14998, 15604, 7964944},
	} {
		scene := want.scene
		t.Run(scene, func(t *testing.T) {
			file := scene
			if scene == "gallery" {
				file = "textured"
			}
			raw, err := os.ReadFile(filepath.Join(dir, file+".json"))
			if err != nil {
				t.Fatal(err)
			}
			var data struct {
				Objects []struct {
					Name string
					Placement
				}
			}
			if err := json.Unmarshal(raw, &data); err != nil {
				t.Fatal(err)
			}
			// Model one replacement per source mesh as in cacheDirectory.geometry.
			// chartcheck.py validates these names against actual mesh bindings.
			seen := make(map[string]Placement)
			var instances, placed, missed, faces, conflicts, copies, rotated, before, after int
			for _, o := range data.Objects {
				name := o.Name
				switch {
				case scene == "nocturne":
					_, name, _ = strings.Cut(name, " ")
				case name == "Stock ceramic" || name == "Studio ceramic":
					if scene == "gallery" {
						continue
					}
					name = "ceramic"
				}
				v, f := len(o.Positions), len(o.Indices)/3
				chosen := provokingCorners(t, o.Indices, v)
				duplicate, shift := 0, 0
				first := make(map[uint32]bool)
				for i, k := range chosen {
					first[o.Indices[3*i]] = true
					if k < 0 {
						duplicate++
					} else if k > 0 {
						shift++
					}
				}
				instances++
				placed += f
				missed += duplicate
				if prior, ok := seen[name]; ok {
					if !slices.Equal(prior.Indices, o.Indices) || !slices.Equal(prior.Positions, o.Positions) {
						t.Fatal("inconsistent mesh identity", name)
					}
					continue
				}
				seen[name] = o.Placement
				old := f - len(first)
				// Include one uint32 face ID per addressable vertex. A
				// conflict copies the complete stream (TestVertexPacking
				// fixes stride at 108). A perfect rotated match needs
				// only a new index buffer in addition to the ID table.
				bytes := func(extra int, changed bool) int {
					size := 4 * (v + extra)
					if extra > 0 {
						size += 108 * (v + extra)
					}
					if extra > 0 || changed {
						size += 4 * len(o.Indices)
					}
					return size
				}
				a, b := bytes(old, false), bytes(duplicate, shift > 0)
				before, after = before+a, after+b
				faces, conflicts, copies, rotated = faces+f, conflicts+old, copies+duplicate, rotated+shift
				t.Logf("%s vertices %d triangles %d original conflicts %d matched %d rotated %d copies %d saved bytes %d", name, v, f, old, f-duplicate, shift, duplicate, a-b)
			}
			t.Logf("%d placements %d/%d matched, %d sources %d/%d matched, %d rotated, conflicts %d -> %d, logical bytes %d -> %d saved %d", instances, placed-missed, placed, len(seen), faces-copies, faces, rotated, conflicts, copies, before, after, before-after)
			if placed != want.placed || placed-missed != want.matched || conflicts != want.conflicts ||
				rotated != want.rotated || before-after != want.saved {
				t.Fatal("unexpected fixture or memory projection, want", want)
			}
		})
	}
}
