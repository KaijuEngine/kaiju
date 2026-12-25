//go:build gireference

// Copyright (c) 2015-present Brent Farris. MIT License.
package charts

import (
	"math"
	"math/bits"
	"os"
	"testing"

	"kaijuengine.com/matrix"
)

// One output per actual exposed texel. All four integration strata are
// combined in that texel's transfer row. Only display demand varies with
// the pose. No donor or lighting selection is inferred from visibility.
type rowDemand struct {
	exact, depth, frustum uint32
}

// Full-resolution CPU first-hit oracle, independent of the outer tests.
// Use the deployed FP32 addressing order including atlas translation before
// the half-texel offset. Count every strictly positive bilinear coefficient.
// This does not simulate driver-specific filter precision or GPU raster ties.
func rowDemandPixels(t *testing.T, a *PieceAtlas, r *visibleRaster, index []int, rows []rowDemand, pose int) cellDepth {
	tick := visibleTourSparse[pose]
	v := r.view
	z := make([]float32, visibleWidth*visibleHeight/(depthBlock*depthBlock))
	var unknown, missing, buried int
	for i, owner := range r.owner {
		x, y := i%visibleWidth, i/visibleWidth
		bucket := y/depthBlock*(visibleWidth/depthBlock) + x/depthBlock
		if owner == 0 {
			z[bucket] = math.MaxFloat32
			continue
		}
		z[bucket] = max(z[bucket], float32(r.depth[i]))
		p := v.origin.Add(r.x[x].Add(r.y[y]).Scale(r.depth[i]))
		w := matrix.NewVec3(p[0], p[1], p[2])
		key := a.owner(owner-1, w, nil)
		if key == cacheUnknown {
			unknown++
			continue
		}
		rect := a.Rects[key]
		if rect.W == 0 {
			buried++
			continue
		}
		f := a.Axes[owner-1]
		d := w.Subtract(f.Origin)
		u := matrix.Float(rect.X) + min(matrix.Float(rect.W-1), max(0, d.Dot(f.U)-matrix.Float(rect.U))) + .5
		h := matrix.Float(rect.Y) + min(matrix.Float(rect.H-1), max(0, d.Dot(f.V)-matrix.Float(rect.V))) + .5
		u -= .5
		h -= .5
		tx, ty := int(u), int(h)
		nx, ny := tx, ty
		if u > matrix.Float(tx) {
			nx++
		}
		if h > matrix.Float(ty) {
			ny++
		}
		if tx < rect.X || ty < rect.Y || nx >= rect.X+rect.W || ny >= rect.Y+rect.H {
			t.Fatal("sample escaped private patch", tick, key)
		}
		for j := ty; j <= ny; j++ {
			for k := tx; k <= nx; k++ {
				id := index[j*a.Width+k]
				if id == 0 {
					missing++
				} else {
					rows[id-1].exact |= 1 << pose
				}
			}
		}
	}
	if buried != 0 || missing != 0 {
		t.Errorf("tick %d buried pixels=%d visible but unrepresented tap reads=%d", tick, buried, missing)
	}
	t.Logf("tick=%d original unknown pixels=%d buried=%d missing reads=%d", tick, unknown, buried, missing)
	return cellDepth{v, z}
}

// Reconstruct the possible receiver positions of a particular atlas texel.
// This is its bilinear support, larger than its integration footprint.
// Clamp-to-edge means there is no outer cut at either end of a private span.
func rowDemandSupport(p cachePoly, r PieceRect, x, y int) cachePoly {
	u, v := float32(r.U+x), float32(r.V+y)
	if x > 0 {
		p = p.clip(cacheLine{1, 0, -(u - 1)}, false)
	}
	if x+1 < r.W {
		p = p.clip(cacheLine{1, 0, -(u + 1)}, true)
	}
	if y > 0 {
		p = p.clip(cacheLine{0, 1, -(v - 1)}, false)
	}
	if y+1 < r.H {
		p = p.clip(cacheLine{0, 1, -(v + 1)}, true)
	}
	return p
}

// Optimistic page-aligned tightly packed links, in frozen atlas row order.
// A page is demanded if any byte of an active row lies in that page. The
// resident texel directory is separate. No storage or staging overhead.
func rowDemandPages(t *testing.T, rows []rowDemand, links int) {
	const page = 4096
	width := 4 * links
	full := len(rows) * width
	masks := make([]uint32, (full+page-1)/page)
	for i, row := range rows {
		for j := i * width / page; j <= ((i+1)*width-1)/page; j++ {
			masks[j] |= row.frustum
		}
	}
	var union, peak, pair, delta, step, maxRuns, stepRuns, tickNew, tickStep int
	for i, tick := range visibleTourSparse {
		var pages, added, both, runs int
		var lastNew bool
		for _, m := range masks {
			if i == 0 && m != 0 {
				union++
			}
			now := m&(1<<i) != 0
			before := i > 0 && m&(1<<(i-1)) != 0
			if now {
				pages++
			}
			if now || before {
				both++
			}
			if now && !before {
				added++
				if !lastNew {
					runs++
				}
			}
			lastNew = now && !before
		}
		peak = max(peak, pages)
		pair = max(pair, both)
		if i > 0 {
			maxRuns = max(maxRuns, runs)
			if added > delta {
				delta, tickNew = added, tick
			}
			if tick == visibleTourSparse[i-1]+1 {
				stepRuns = max(stepRuns, runs)
				if added > step {
					step, tickStep = added, tick
				}
			}
		}
		t.Logf("frustum tick=%d width=%d active4KiB=%d new4KiB=%d adjacentUnion4KiB=%d newRuns=%d", tick, links, pages, added, both, runs)
	}
	t.Logf("frustum %d links 4KiB bytes: fullCPU=%d observedCPUUnion=%d peak=%d pair=%d sparseNew=%d@%d consecutiveNew=%d@%d maxRuns=%d consecutiveRuns=%d residentTapDirectory=%d",
		links, len(masks)*page, union*page, peak*page, pair*page, delta*page, tickNew, step*page, tickStep, maxRuns, stepRuns, len(rows)*4)
}

func rowDemandSummary(t *testing.T, name string, masks []rowDemand, selectMask func(rowDemand) uint32) {
	var peak, tickPeak, peakIn, tickIn, peakStep, tickStep, peakPair, union int
	var updates, ticks int
	for i, tick := range visibleTourSparse {
		var active, added, overlap int
		for _, row := range masks {
			m := selectMask(row)
			current := m&(1<<i) != 0
			prior := i > 0 && m&(1<<(i-1)) != 0
			if i == 0 && m != 0 {
				union++
			}
			if current {
				active++
			}
			if current && !prior {
				added++
			}
			if current || prior {
				overlap++
			}
		}
		if active > peak {
			peak, tickPeak = active, tick
		}
		if i > 0 && added > peakIn {
			peakIn, tickIn = added, tick
		}
		if i > 0 && tick == visibleTourSparse[i-1]+1 {
			ticks++
			updates += added
			if added > peakStep {
				peakStep, tickStep = added, tick
			}
		}
		peakPair = max(peakPair, overlap)
		t.Logf("%s tick=%d active=%d newVsPriorPose=%d unionWithPrior=%d", name, tick, active, added, overlap)
	}
	t.Logf("%s peak=%d@%d sparseNewPeak=%d@%d consecutiveNewPeak=%d@%d consecutiveMean=%.1f/%d pairs peakAdjacentUnion=%d tourUnion=%d", name, peak, tickPeak, peakIn, tickIn, peakStep, tickStep, float64(updates)/float64(ticks), ticks, peakPair, union)
	// A compacted row still needs its atlas destination. No padding, masks,
	// request extraction, block directory or in-flight duplication charged.
	for _, k := range []int{28, 128, 384} {
		size := 4 * (k + 1)
		t.Logf("%s %d links+tap B: peak=%d pair=%d sparseNew=%d consecutiveNew=%d tourUnion=%d mobile5MB rows=%d desktop28MB rows=%d", name, k, size*peak, size*peakPair, size*peakIn, size*peakStep, size*union, 5000000/size, 28000000/size)
	}
}

func TestExposedRowDemand(t *testing.T) {
	dir := os.Getenv("KAIJU_GI_CHART_INPUT")
	if dir == "" || matrix.FloatBits != 32 {
		t.Skip("requires public FP32 chart exports")
	}
	if len(visibleTourSparse) > 32 {
		t.Fatal("pose mask overflow")
	}
	for _, name := range []string{"nocturne", "gallery", "textured"} {
		t.Run(name, func(t *testing.T) {
			parts := visibleParts(t, dir, name)
			l, err := BuildCompact(parts, 512, 256, 4)
			if err != nil {
				t.Fatal(err)
			}
			a, err := BuildExposedPieceAtlas(parts, l)
			if err != nil {
				t.Fatal(err)
			}
			r := newVisibleRaster(t, parts, l)
			rows := make([]rowDemand, len(a.Taps))
			index := make([]int, a.Width*a.Height)
			for i, id := range a.Taps {
				if index[id] != 0 {
					t.Fatal("duplicate texel", id)
				}
				index[id] = i + 1
			}
			var poses [len(visibleTourSparse)]frustumPose
			var depths [len(visibleTourSparse)]cellDepth
			for i, tick := range visibleTourSparse {
				v := visibleTourView(name, tick)
				_, view, proj := visibleCamera(name, tick)
				poses[i] = frustumPose{v.origin, view, proj}
				lamp, _ := visibleLamp(name, tick)
				var corners [4]matrix.Vec3
				for k := range corners {
					x := (float64(k%2) - .5) * float64(v.width) / v.focal
					y := (float64(k/2) - .5) * float64(v.height) / v.focal
					p := v.origin.Add(v.forward.Add(v.right.Scale(x)).Add(v.down.Scale(y)).Scale(v.near))
					corners[k] = matrix.NewVec3(p[0], p[1], p[2])
				}
				if !a.ExteriorSafe(matrix.NewVec3(v.origin[0], v.origin[1], v.origin[2]), corners, []matrix.Vec3{lamp.Position}) {
					t.Fatal("unsafe pose", tick)
				}
				r.project(t, v)
				depths[i] = rowDemandPixels(t, &a, r, index, rows, i)
			}
			var processed, empty int
			for key, rect := range a.Rects {
				if rect.W == 0 {
					continue
				}
				id := a.Regions.Faces[key]
				f := r.faces[id]
				frame, err := makeCacheFrame(a.Axes[id], f)
				if err != nil {
					t.Fatal(err)
				}
				p := frame.triangle
				if a.owner(id, a.Regions.Anchors[key], &p) != uint32(key) || p.n < 3 {
					t.Fatal("invalid owner", key)
				}
				tri := exteriorFace(f)
				normal := tri[1].Subtract(tri[0]).Cross(tri[2].Subtract(tri[0])).Normal()
				pad := 64*float64(matrix.FloatEpsilon)*max(8., frame.scale) + 8*spanEpsilon/4
				for y := range rect.H {
					for x := range rect.W {
						slot := index[(rect.Y+y)*a.Width+rect.X+x]
						if slot == 0 {
							continue
						}
						processed++
						row := &rows[slot-1]
						h := rowDemandSupport(p, rect, x, y)
						if h.n < 3 {
							empty++
							h = p
						}
						var world [len(h.points)]contactPoint
						for j, uv := range h.points[:h.n] {
							world[j] = frame.o.Add(frame.u.Scale(uv[0])).Add(frame.v.Scale(uv[1]))
						}
						for i, pose := range poses {
							_, active := pose.classify(world[:h.n], normal, pad)
							if active {
								row.frustum |= 1 << i
								if depths[i].possible(world[:h.n], pad) {
									row.depth |= 1 << i
								}
							}
						}
					}
				}
			}
			if processed != len(rows) {
				t.Fatal("missing rows", processed, len(rows))
			}
			var frustumMiss, depthMiss int
			for _, row := range rows {
				frustumMiss += bits.OnesCount32(row.exact &^ row.frustum)
				depthMiss += bits.OnesCount32(row.exact &^ row.depth)
			}
			t.Logf("atlas=%dx%d rows=%d poses=%d full-patch fallback=%d missed exact row poses frustum=%d depth=%d", a.Width, a.Height, len(rows), len(poses), empty, frustumMiss, depthMiss)
			rowDemandSummary(t, "frustum", rows, func(m rowDemand) uint32 { return m.frustum })
			rowDemandSummary(t, "depth4x4", rows, func(m rowDemand) uint32 { return m.depth })
			rowDemandSummary(t, "visible", rows, func(m rowDemand) uint32 { return m.exact })
			width := 384
			if name == "nocturne" {
				width = 128
			}
			rowDemandPages(t, rows, width)
			if frustumMiss != 0 || depthMiss != 0 {
				t.Error("outer estimate omitted visible taps")
			}
		})
	}
}
