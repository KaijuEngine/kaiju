//go:build surfacegi

// Copyright (c) 2015-present Brent Farris. MIT License.

package rendering

import (
	"encoding/json"
	"math"
	"os"
	"path/filepath"
	"slices"
	"testing"

	"kaijuengine.com/matrix"
	"kaijuengine.com/rendering/gi/charts"
	"kaijuengine.com/rendering/gi/firsthit"
	"kaijuengine.com/rendering/gi/incident"
)

// Compare all outcomes, including unknown, unreachable UV regions and
// exact equality on either cut. A camera replay would miss many of them.
func checkCachePairs(t *testing.T, r charts.CacheRegions, order []ownershipPlacement) {
	t.Helper()
	words, err := cachePairWords(r)
	if err != nil {
		t.Fatal(err)
	}
	dst := make([]uint32, words)
	table, lights := 4*len(r.Roots), words-2*(len(r.Faces)+1)
	old := 4 * (len(r.Roots) + 2*(len(r.Nodes)/5))
	t.Logf("%d roots %d nodes %d pairs %d leaves %d words %d bytes (prior %d bytes) scratch %d bytes", len(r.Roots), len(r.Nodes)/5, (lights-table)/8, len(r.Faces), words, 4*words, 4*old, 8*((len(r.Nodes)/5+len(r.Faces)+63)/64))
	for _, frozen := range []bool{true, false} {
		for i := range dst {
			dst[i] = 0xdeadbeef
		}
		if err := packCachePairs(dst, r, order, frozen); err != nil {
			t.Fatal(err)
		}
		for h := 0; h <= len(r.Faces); h++ {
			var rg, b uint32
			if frozen {
				if h == 0 {
					rg, b = 0x3c00, 0x3c00
				} else {
					i := 0
					for i+1 < len(order) && order[i+1].FirstFace <= r.Faces[h-1] {
						i++
					}
					rg, b = cacheMarker(uint32(i), uint32(h-1))
				}
			}
			at := lights + 2*h
			if dst[at] != rg || dst[at+1] != b {
				t.Fatal("wrong paired light", h, frozen)
			}
		}
		var next uint32
		var check func(uint32, uint32)
		check = func(key, handle uint32) {
			if key == ^uint32(0) || key < 1<<31 {
				if handle != key+1 {
					t.Fatal("wrong terminal", key, handle)
				}
				return
			}
			if handle != 0x80000|next {
				t.Fatal("incorrect pair ID", handle, next)
			}
			next++
			at := table + 8*int(handle&0x7ffff)
			p := dst[at : at+8]
			n := r.Nodes[key&0x7fffffff:]
			if !slices.Equal(n[:3], p[:3]) || (p[3]|p[7])>>30 != 0 {
				t.Fatal("invalid first plane or reserved bits")
			}
			negative, positive := (p[3]>>20)|((p[7]>>20)<<10), p[7]&0xfffff
			if n[3] == ^uint32(0) || n[3] < 1<<31 {
				if p[4]|p[5]|p[6] != 0 || negative != positive {
					t.Fatal("invalid dummy cut")
				}
				check(n[3], negative)
			} else {
				m := r.Nodes[n[3]&0x7fffffff:]
				if !slices.Equal(m[:3], p[4:7]) {
					t.Fatal("incorrect second plane")
				}
				check(m[3], negative)
				check(m[4], positive)
			}
			check(n[4], p[3]&0xfffff)
		}
		for i, k := range r.Roots {
			at := i * 4
			row := dst[at : at+4]
			if row[2] != 0 {
				t.Fatal("stale root word")
			}
			check(k, row[3])
			if row[3]&0x80000 != 0 {
				if at+int(row[0]) != table || at+int(row[1]) != lights {
					t.Fatal("wrong relative offsets", i, row)
				}
			} else {
				src := lights + 2*int(row[3])
				if !slices.Equal(row[:2], dst[src:src+2]) {
					t.Fatal("invalid direct light", i, row)
				}
			}
		}
		if table+8*int(next) != lights {
			t.Fatal("unused pair records")
		}
	}
}

func TestCachePairs(t *testing.T) {
	const branch, unknown = uint32(1 << 31), ^uint32(0)
	r := charts.CacheRegions{
		Roots: []uint32{0, branch | 15, unknown},
		Nodes: []uint32{
			1, 2, 3, 1, 2,
			4, 5, 6, branch, unknown,
			7, 8, 9, unknown, 3,
			10, 11, 12, branch | 5, branch | 10,
		},
		Faces: []uint32{0, 1, 1, 2},
	}
	order := []ownershipPlacement{{FirstFace: 0, FaceCount: 2}, {FirstFace: 2, FaceCount: 1}}
	checkCachePairs(t, r, order)
	checkCachePairs(t, charts.CacheRegions{Roots: []uint32{unknown, 0}, Faces: []uint32{0}}, order)
	for _, bad := range []uint32{branch | 15, branch | 1, branch | 10, branch | 20, 0, 4, unknown} {
		r.Nodes[18] = bad
		if _, err := cachePairWords(r); err == nil {
			t.Fatal("invalid tree accepted", bad)
		}
	}
	r.Nodes[18] = branch | 5
	r.Nodes[2] = math.Float32bits(float32(math.Inf(1)))
	if _, err := cachePairWords(r); err == nil {
		t.Fatal("infinite cut accepted")
	}
	r.Nodes[2] = 3
	for _, n := range []int{45, 47} {
		if packCachePairs(make([]uint32, n), r, order, false) == nil {
			t.Fatal("wrong table size accepted", n)
		}
	}
	for _, bad := range [][]ownershipPlacement{nil, order[:1], {{FirstFace: 1}}, {{FaceCount: 3}, {FirstFace: 2, FaceCount: 2}}} {
		if packCachePairs(make([]uint32, 46), r, bad, true) == nil {
			t.Fatal("invalid placement accepted", bad)
		}
	}
	for _, negative := range []bool{false, true} {
		q := charts.CacheRegions{Roots: []uint32{0}, Faces: []uint32{0}}
		for i := range 17 {
			left, right := unknown, q.Roots[0]
			if negative {
				left, right = right, left
			}
			q.Roots[0] = branch | uint32(len(q.Nodes))
			q.Nodes = append(q.Nodes, 1, 2, 3, left, right)
			if i == 15 {
				checkCachePairs(t, q, order)
			}
		}
		if _, err := cachePairWords(q); err == nil {
			t.Fatal("depth overflow accepted")
		}
	}
}

func TestCachePairsPublic(t *testing.T) {
	dir := os.Getenv("KAIJU_GI_CHART_INPUT")
	if dir == "" || matrix.FloatBits != 32 {
		t.Skip("requires public FP32 chartcheck inputs")
	}
	for _, name := range []string{"gallery", "textured", "nocturne"} {
		t.Run(name, func(t *testing.T) {
			file := name
			if file == "gallery" {
				file = "textured"
			}
			raw, err := os.ReadFile(filepath.Join(dir, file+".json"))
			if err != nil {
				t.Fatal(err)
			}
			var data struct {
				Objects []struct {
					charts.Placement
					Name        string
					Translation matrix.Vec3
				}
			}
			if err := json.Unmarshal(raw, &data); err != nil {
				t.Fatal(err)
			}
			var parts []charts.Placement
			var order []ownershipPlacement
			var axes []charts.CacheAxes
			for _, o := range data.Objects {
				if name == "gallery" && (o.Name == "Stock ceramic" || o.Name == "Studio ceramic") {
					continue
				}
				for i, p := range o.Positions {
					o.Positions[i] = p.Add(o.Translation)
				}
				parts = append(parts, o.Placement)
				order = append(order, ownershipPlacement{FirstFace: uint32(len(axes)), FaceCount: uint32(len(o.Indices) / 3)})
				for i := 0; i < len(o.Indices); i += 3 {
					var f incident.Triangle
					for j := range 3 {
						f.P[j] = o.Positions[o.Indices[i+j]]
					}
					var a charts.CacheAxes
					a.Origin, a.U, a.V, a.Cols, a.Rows = firsthit.RequestAxes(f)
					axes = append(axes, a)
				}
			}
			l, err := charts.BuildCompact(parts, 512, 256, 4)
			if err != nil {
				t.Fatal(err)
			}
			r, err := charts.BuildCacheRegions(parts, l, axes)
			if err != nil {
				t.Fatal(err)
			}
			checkCachePairs(t, r, order)
		})
	}
}
