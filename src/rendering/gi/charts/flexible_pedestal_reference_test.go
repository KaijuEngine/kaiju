//go:build gireference && surfacegi && !android

// Copyright (c) 2015-present Brent Farris. MIT License.

package charts

import (
	"fmt"
	"image/png"
	"os"
	"path/filepath"
	"slices"
	"testing"

	"kaijuengine.com/matrix"
	"kaijuengine.com/rendering/gi/chartref"
	"kaijuengine.com/rendering/gi/firsthit"
	"kaijuengine.com/rendering/gi/incident"
	"kaijuengine.com/tinybvh"
)

// The two controls use the same geometry. Replay only the taps under
// the reported pixels, including the earlier interval surface reader.
func TestFlexiblePedestal(t *testing.T) { pedestalComparison(t, false) }

func TestProjectedPedestal(t *testing.T) { pedestalComparison(t, true) }

func pedestalComparison(t *testing.T, projected bool) {
	path := os.Getenv("KAIJU_GI_TEXTURED_INTERVAL")
	if path == "" {
		t.Skip("requires saved textured controls")
	}
	t.Setenv("KAIJU_GI_FLUX", "6")
	x := newTexturedIntervalFixture(t)
	x.read(t, path)
	l, err := BuildCompact(x.parts, 512, 256, 4)
	if err != nil {
		t.Fatal(err)
	}
	builder, prefix := BuildPrivatePieceAtlas, "flexible"
	if projected {
		builder, prefix = BuildProjectedPieceAtlas, "projected"
	}
	a, err := builder(x.parts, l)
	if err != nil {
		t.Fatal(err)
	}
	a.MatchRing()
	if err = a.PreparePrivateFans(x.parts, l, 48000); err != nil {
		t.Fatal(err)
	}
	rows := make([]int, a.Width*a.Height)
	for i, q := range a.Taps {
		rows[q] = i + 1
	}
	t.Logf("private rows=%d fans=%d", len(a.Taps), a.nFan)
	w := &reflectorWorld{areaWorld: newAreaWorld(t, x.original, x.donors), names: make([]string, len(x.original))}
	// Gallery and textured use the same point source trajectory.
	prev := balancePoses
	defer func() { balancePoses = prev }()
	balancePoses[0][0], balancePoses[1][0] = 136, 148
	b := newCubatureReplay(t, w, x.publicID)
	b.pointPhase = true
	geo, err := contactGeometry(x.parts, l)
	if err != nil {
		t.Fatal(err)
	}
	cert := a
	cert.separated = true
	oldRow := map[int]int{}
	for i, at := range x.a.Taps {
		oldRow[int(at)] = i
	}
	pointOf := func(row int) matrix.Vec3 { p, _, _ := x.e.data(a.Queries[row]); return p }
	// Historical quadrature aliases are not proof for an arbitrary point.
	// Check each candidate separately against the actual receiving footprint.
	alias := func(at int) int {
		dst := rows[at] - 1
		i, ok := oldRow[at]
		if projected || !ok || i >= len(x.a.shared) || x.a.shared[i] == 0 || dst >= len(a.shared) {
			return dst
		}
		src := int(x.a.shared[i] - 1)
		if src >= len(a.shared) || x.a.Taps[src] != a.Taps[src] || x.a.Queries[src] != a.Queries[src] {
			t.Fatal("site mismatch")
		}
		key := int(a.owner(a.Queries[dst].Face, pointOf(dst), nil))
		rect := a.Rects[key]
		g := planarTap{row: dst, key: key, x: rect.U + at%a.Width - rect.X, y: rect.V + at/a.Width - rect.Y}
		q := a.Queries[src]
		valid := cert.planarClear(geo, g, [4]incident.SurfaceQuery{q, q, q, q})
		t.Logf("knot=(%d,%d) destination=%d packetSource=%d point=%v guardedForSinglePoint=%v", g.x, g.y, at, a.Taps[src], pointOf(src), valid)
		if valid {
			return src
		}
		return dst
	}
	r := newVisibleRaster(t, x.parts, l)
	field, err := firsthit.NewIntervalRanges(x.e.faces, x.materials, x.a.Queries, x.e.basis, slices.Clone(x.offsets), slices.Clone(x.words))
	if err != nil {
		t.Fatal(err)
	}
	y := func(v matrix.Vec3) matrix.Float { return .2126*v[0] + .7152*v[1] + .0722*v[2] }
	for pose, pair := range [][3]int{{136, 402, 436}, {148, 635, 443}} {
		tick, px, py := pair[0], pair[1], pair[2]
		r.project(t, visibleTourView("textured", tick))
		lamp, _ := visibleLamp("textured", tick)
		lights := []incident.Source{lamp}
		values := intervalReferenceUpdate(t, &x.e, field, x.materials, x.offsets, x.words, lights, tick)
		old := x.publish(t, tick, field.AttributionSignals(), values)
		if pose == 0 {
			// Attribute the area part of the measured difference by original
			// blocker. Leave the angular part and gain separately observable.
			for _, at := range []int{40529, 40533} {
				query := a.Queries[rows[at]-1]
				o := pointOf(rows[at] - 1).Add(b.lifts[query.Face])
				var visible matrix.Float
				blocked := map[uint32]matrix.Float{}
				for _, x := range b.points {
					d := x.p.Subtract(o)
					m := y(x.light[pose]) * b.weight(d, b.normals[query.Face], x.id)
					if m <= 0 {
						continue
					}
					h, hit := b.tree.Intersect(tinybvh.Ray{Origin: o, Direction: d.Normal(), Limit: 4e6})
					if hit && int(h.Prim) == x.id {
						visible += m
					} else if hit {
						blocked[h.Prim] += m
					}
				}
				var ids []uint32
				for id, v := range blocked {
					if v > .002 {
						ids = append(ids, id)
					}
				}
				slices.Sort(ids)
				t.Logf("tap=%d areaYBeforeGain=%g", at, visible)
				for _, id := range ids {
					t.Logf("tap=%d blockedYBeforeGain=%g blocker=%d public=%d vertices=%v", at, blocked[id], id, x.publicID[id], b.faces[id].P)
				}
			}
		}
		for _, name := range []string{"centre2-textured-only", prefix + "-textured-only", "centre2-textured-tour-live-a", prefix + "-textured-tour-live-a"} {
			file, err := os.Open(filepath.Join(filepath.Dir(path), fmt.Sprintf("gi-transfer-%s/%03d.png", name, tick)))
			if err != nil {
				t.Fatal(err)
			}
			img, err := png.Decode(file)
			file.Close()
			if err != nil {
				t.Fatal(err)
			}
			var sum []uint32
			for j := -2; j <= 2; j++ {
				r, g, b, _ := img.At(px+j, py).RGBA()
				sum = append(sum, (r+g+b)/257)
			}
			t.Logf("tick=%d %s x=%d..%d y=%d rgbSum=%v", tick, name, px-2, px+2, py, sum)
		}
		var qs []chartref.Query
		tapID := map[int]int{}
		for j := -2; j <= 2; j++ {
			idx := py*visibleWidth + px + j
			p := r.view.origin.Add(r.view.ray(px+j, py).Scale(r.depth[idx]))
			id := int(r.owner[idx] - 1)
			qs = append(qs, chartref.Query{Face: id, Position: matrix.NewVec3(p[0], p[1], p[2])})
		}
		for _, q := range qs {
			pieceTransferTaps(&a, q, func(at int, f matrix.Float) {
				if f <= 0 {
					return
				}
				if rows[at] == 0 {
					t.Fatal("missing tap", at)
				}
				if _, ok := tapID[at]; ok {
					return
				}
				tapID[at] = len(qs)
				query := a.Queries[rows[at]-1]
				p, _, _ := x.e.data(query)
				qs = append(qs, chartref.Query{Face: int(query.Face), Position: p})
			})
		}
		ref, err := chartref.Evaluate(b.faces, lights, b.rho, qs, 65536, 0xc5be3741)
		if err != nil {
			t.Fatal(err)
		}
		actual := map[int]matrix.Vec3{}
		candidate := map[int]matrix.Vec3{}
		seen := map[int]bool{}
		for i, q := range qs[:5] {
			k := a.owner(uint32(q.Face), q.Position, nil)
			ax := a.Axes[q.Face]
			d := q.Position.Subtract(ax.Origin)
			if !seen[q.Face] {
				seen[q.Face] = true
				t.Logf("face=%d public=%d vertices=%v", q.Face, x.publicID[q.Face], b.faces[q.Face].P)
			}
			var got, oracle, prior, trial matrix.Vec3
			var footprint string
			pieceTransferTaps(&a, q, func(at int, f matrix.Float) {
				if f <= 0 {
					return
				}
				id, row := tapID[at], rows[at]-1
				if _, ok := actual[at]; !ok {
					h := b.evaluate(row, a.Queries[row], x.publicID)
					actual[at] = compactPublish(t, h.result.sum[pose].rgb)
					src := alias(at)
					candidate[at] = compactPublish(t, b.evaluate(src, a.Queries[src], x.publicID).result.sum[pose].rgb)
					t.Logf("tap=%d row=%d point=%v denseY=%.7f±%.7f actualY=%.7f gain=%.6g angular=%d area=%d", at, row, qs[id].Position, y(ref[id].RGB), y(ref[id].StdErr), y(actual[at]), h.result.gain, h.angular, h.area)
				}
				footprint += fmt.Sprintf(" %d*%.5f", at, f)
				got.AddAssign(actual[at].Scale(f))
				trial.AddAssign(candidate[at].Scale(f))
				oracle.AddAssign(ref[id].RGB.Scale(f))
			})
			t.Logf("tick=%d x=%d guardedPointY=%.7f", tick, px-2+i, y(trial))
			// The two receivers either side of the nonphysical cut must
			// track the reference on both poses, including the real change
			// at the tip. Adjacent samples remain a separate error report.
			if projected && (i == 2 || i == 3) && matrix.Abs(y(got)-y(ref[i].RGB)) > .05*y(ref[i].RGB) {
				t.Errorf("projected pedestal outside reference at %d (%d,%d)", tick, px-2+i, py)
			}
			var oldSupport string
			pieceTransferTaps(&x.a, q, func(at int, f matrix.Float) {
				if f > 0 {
					prior.AddAssign(packetPublished(old, at).Scale(f))
					oldSupport += fmt.Sprintf(" %d*%.5f", at, f)
				}
			})
			t.Logf("tick=%d x=%d face=%d pos=%v uv=%.7f,%.7f key=%d oldKey=%d denseY=%.7f±%.7f ideal=%.7f actual=%.7f prior=%.7f taps=%s old=%s", tick, px-2+i, q.Face, q.Position, d.Dot(ax.U), d.Dot(ax.V), k, x.a.owner(uint32(q.Face), q.Position, nil), y(ref[i].RGB), y(ref[i].StdErr), y(oracle), y(got), y(prior), footprint, oldSupport)
		}
	}
}

// Check contacts and apparent RGB losses independently of the eight-bit
// presentation. The original triangle, visibility and material are used
// both at the observed point and at all of its actual receiver taps.
func TestProjectedEdges(t *testing.T)        { compareReceiverEdges(t, false, 0) }
func TestPolarEdges(t *testing.T)            { compareReceiverEdges(t, true, 0) }
func TestPolarContactWitnesses(t *testing.T) { compareReceiverEdges(t, true, 1) }

func TestPolarChanges(t *testing.T) { compareReceiverEdges(t, true, 2) }

func compareReceiverEdges(t *testing.T, polar bool, witnesses int) {
	if os.Getenv("KAIJU_GI_TEXTURED_INTERVAL") == "" {
		t.Skip("requires saved textured inputs")
	}
	t.Setenv("KAIJU_GI_FLUX", "6")
	x := newTexturedIntervalFixture(t)
	l, err := BuildCompact(x.parts, 512, 256, 4)
	if err != nil {
		t.Fatal(err)
	}
	var layouts []PieceAtlas
	var rows [][]int
	builders := []func([]Placement, Layout) (PieceAtlas, error){BuildPrivatePieceAtlas, BuildProjectedPieceAtlas}
	if polar {
		builders[0] = BuildProjectedPieceAtlas
	}
	for arm, build := range builders {
		a, err := build(x.parts, l)
		if err != nil {
			t.Fatal(err)
		}
		a.MatchRing()
		prepare := a.PreparePrivateFans
		if polar && arm == 1 {
			prepare = a.PreparePolarFans
		}
		if err := prepare(x.parts, l, 48000); err != nil {
			t.Fatal(err)
		}
		lookup := make([]int, a.Width*a.Height)
		for i, at := range a.Taps {
			lookup[at] = i + 1
		}
		layouts = append(layouts, a)
		rows = append(rows, lookup)
	}
	checks := [][3]int{{68, 680, 392}, {70, 679, 392}, {73, 678, 393}, {74, 678, 393}, {77, 677, 394}, {148, 651, 435}, {148, 652, 435}, {160, 431, 534}, {187, 925, 0}, {129, 414, 92}, {140, 562, 98}, {161, 398, 547}, {179, 794, 0}}
	prev := balancePoses
	defer func() { balancePoses = prev }()
	if polar {
		checks = append(checks[5:], [][3]int{{136, 402, 436}, {136, 403, 436}, {148, 635, 443}, {148, 636, 443}, {148, 637, 443}}...)
		if witnesses == 2 {
			checks = [][3]int{{85, 672, 383}, {98, 673, 386}, {146, 595, 437}, {155, 820, 469}, {294, 716, 590}, {114, 314, 666}}
		} else if witnesses == 1 {
			checks = [][3]int{{160, 1058, 484}, {160, 1059, 484}, {142, 403, 428}, {142, 404, 428}, {13, 810, 624}, {13, 895, 644}, {137, 416, 435}, {137, 416, 436}, {142, 508, 435}, {142, 508, 436}, {361, 401, 638}, {361, 878, 638}, {319, 539, 656}}
		}
	}
	for i, p := range checks {
		balancePoses[i][0] = p[0]
	}
	w := &reflectorWorld{areaWorld: newAreaWorld(t, x.original, x.donors), names: make([]string, len(x.original))}
	b := newCubatureReplay(t, w, x.publicID)
	b.pointPhase = true
	r := newVisibleRaster(t, x.parts, l)
	y := func(v matrix.Vec3) matrix.Float { return .2126*v[0] + .7152*v[1] + .0722*v[2] }
	for pose, p := range checks {
		tick, px, py := p[0], p[1], p[2]
		r.project(t, visibleTourView("textured", tick))
		idx := py*visibleWidth + px
		if r.owner[idx] == 0 {
			t.Fatal("missing front face", p)
		}
		hit := r.view.origin.Add(r.view.ray(px, py).Scale(r.depth[idx]))
		q := chartref.Query{Face: int(r.owner[idx] - 1), Position: matrix.NewVec3(hit[0], hit[1], hit[2])}
		lamp, _ := visibleLamp("textured", tick)
		qs := []chartref.Query{q}
		var coeff [][2]matrix.Float
		var actual [2]matrix.Vec3
		for j := range layouts {
			a := &layouts[j]
			var support matrix.Float
			pieceTransferTaps(a, q, func(at int, f matrix.Float) {
				if f <= 0 {
					return
				}
				i := rows[j][at] - 1
				if i < 0 {
					t.Fatal("invalid tap", p, at)
				}
				query := a.Queries[i]
				point, _, _ := x.e.data(query)
				qs = append(qs, chartref.Query{Face: int(query.Face), Position: point})
				var pair [2]matrix.Float
				pair[j] = f
				coeff = append(coeff, pair)
				support += f
				h := b.evaluate(i, query, x.publicID)
				actual[j].AddAssign(compactPublish(t, h.result.sum[pose].rgb).Scale(f))
			})
			if matrix.Abs(support-1) > 1e-6 {
				t.Errorf("incomplete receiver %v layout=%d support=%g", p, j, support)
			}
		}
		ref, err := chartref.Evaluate(b.faces, []incident.Source{lamp}, b.rho, qs, 65536, 0xc5be3741)
		if err != nil {
			t.Fatal(err)
		}
		var ideal [2]matrix.Vec3
		for i, pair := range coeff {
			for j, f := range pair {
				ideal[j].AddAssign(ref[i+1].RGB.Scale(f))
			}
		}
		if polar {
			t.Logf("tick=%d (%d,%d) face=%d refY=%.7g SE=%.7g projected=%.7g polar=%.7g denseProjected=%.7g densePolar=%.7g error=%.4f%%", tick, px, py, q.Face, y(ref[0].RGB), y(ref[0].StdErr), y(actual[0]), y(actual[1]), y(ideal[0]), y(ideal[1]), 100*(y(actual[1])/y(ref[0].RGB)-1))
			continue
		}
		t.Logf("tick=%d (%d,%d) face=%d refY=%g SE=%g flexible=%g projected=%g denseFlexible=%g denseProjected=%g", tick, px, py, q.Face, y(ref[0].RGB), y(ref[0].StdErr), y(actual[0]), y(actual[1]), y(ideal[0]), y(ideal[1]))
	}
}
