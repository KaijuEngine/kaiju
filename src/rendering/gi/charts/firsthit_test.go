// Copyright (c) 2015-present Brent Farris. MIT License.
package charts

import (
	"fmt"
	"math"
	"os"
	"slices"
	"testing"

	"kaijuengine.com/matrix"
	"kaijuengine.com/rendering/gi/chartref"
	"kaijuengine.com/rendering/gi/firsthit"
	"kaijuengine.com/rendering/gi/incident"
	"kaijuengine.com/rendering/offscreen"
)

type firstProgram struct {
	code            []byte
	queriesPerGroup uint32
}

func compileFirstShader(t *testing.T, packet bool) firstProgram {
	t.Helper()
	if os.Getenv("KAIJU_TEST_VULKAN") != "1" || matrix.FloatBits != 32 {
		t.Skip("requires FP32 and KAIJU_TEST_VULKAN=1")
	}
	if packet {
		return firstProgram{siteShader(t, "firsthit_packet"), 8}
	}
	return firstProgram{siteShader(t, "firsthit"), 1}
}

// The existing active-set timing control always uses the original kernel.
func firstShader(t *testing.T) []byte { return compileFirstShader(t, false).code }

func (p firstProgram) pass(queries uint32) offscreen.Pass {
	return offscreen.Pass{SPIRV: p.code, GroupsX: (queries + p.queriesPerGroup - 1) / p.queriesPerGroup, GroupsY: 1}
}

func firstPrepare(t *testing.T, faces []incident.Triangle, materials []firsthit.MaterialFace, queries []chartref.Query) *firsthit.Batch {
	t.Helper()
	var points []firsthit.Query
	for _, q := range queries {
		f := faces[q.Face]
		a := visibleWorld(f.P[0])
		u, v := visibleWorld(f.P[1]).Subtract(a), visibleWorld(f.P[2]).Subtract(a)
		w := visibleWorld(q.Position).Subtract(a)
		n := u.Cross(v)
		x, y := w.Cross(v).Dot(n)/n.LengthSquared(), u.Cross(w).Dot(n)/n.LengthSquared()
		points = append(points, firsthit.Query{Face: uint32(q.Face), U: matrix.Float(x), V: matrix.Float(y)})
	}
	b, err := firsthit.Prepare(faces, materials, points)
	if err != nil {
		t.Fatal(err)
	}
	return b
}

func firstRun(t *testing.T, program firstProgram, b *firsthit.Batch, lights []incident.Source, rays int) []matrix.Vec3 {
	t.Helper()
	if _, err := b.Update(lights, rays, firsthit.MaxVisits, 29); err != nil {
		t.Fatal(err)
	}
	result := make([]matrix.Vec3, b.Groups())
	steps := []offscreen.Pass{program.pass(b.Groups())}
	err := offscreen.RunResidentSequence(steps, b.Words(), func(stage []uint32, submit func(int) error) error {
		if err := submit(0); err != nil {
			return err
		}
		initial := slices.Clone(stage[b.ResultOffset():])
		var count uint64
		for i := range result {
			rgb, n, ok := firsthit.Decode(initial[4*i:])
			if !ok {
				return fmt.Errorf("invalid first result at %d", i)
			}
			result[i] = rgb
			count += uint64(n)
		}
		t.Logf("queries %d, rays %d, bytes %d, visits %d", len(result), rays, len(stage)*4, count)
		update := func(src []incident.Source, limit int) error {
			h, err := b.Update(src, rays, limit, 29)
			if err != nil {
				return err
			}
			return submit(copy(stage, h))
		}
		if len(lights) > 0 {
			moved := slices.Clone(lights)
			moved[0].Position[0] += .55
			if err := update(moved, firsthit.MaxVisits); err != nil {
				return err
			}
			got := slices.Clone(stage[b.ResultOffset():])
			changed := 0
			for i, x := range result {
				v, _, ok := firsthit.Decode(got[4*i:])
				if !ok {
					return fmt.Errorf("invalid moved query %d", i)
				}
				if x != v {
					changed++
				}
			}
			if changed == 0 {
				return fmt.Errorf("no response to movement")
			}
			if err := submit(copy(stage, b.Words()[:b.ResultOffset()])); err != nil {
				return err
			}
			if !slices.Equal(got, stage[b.ResultOffset():]) {
				return fmt.Errorf("prefix update mismatch")
			}
			if err := update(nil, firsthit.MaxVisits); err != nil {
				return err
			}
			for i := range result {
				v, _, ok := firsthit.Decode(stage[b.ResultOffset()+4*i:])
				if !ok || v != (matrix.Vec3{}) {
					return fmt.Errorf("blackout mismatch at %d", i)
				}
			}
		}
		if err := update(lights, 1); err != nil {
			return err
		}
		for i := range result {
			if stage[b.ResultOffset()+4*i+3] != ^uint32(0) {
				return fmt.Errorf("failed traversal appeared valid at %d", i)
			}
		}
		if err := update(lights, firsthit.MaxVisits); err != nil {
			return err
		}
		if !slices.Equal(initial, stage[b.ResultOffset():]) {
			return fmt.Errorf("inexact relight")
		}
		return nil
	}, b.ResultOffset())
	if err != nil {
		t.Fatal(err)
	}
	return result
}

func TestFirstEmitter(t *testing.T) { firstEmitter(t, compileFirstShader(t, false), 4096, 0) }
func firstEmitter(t *testing.T, program firstProgram, rays, area int) {
	for _, sealed := range []bool{true, false} {
		var abs, got, want float64
		var positive, count, lost int
		for _, phase := range []matrix.Float{1, 2, 4, 6, 7} {
			_, faces, q := worldEmitter(phase/32, sealed)
			var materials []firsthit.MaterialFace
			for j := range faces {
				materials = append(materials, firsthit.ConstantFace(matrix.Vec3{}, worldEmission(j, 0, 0)))
			}
			batch := firstPrepare(t, faces, materials, q)
			if area > 0 {
				if err := batch.EnableEmission(faces, materials, area); err != nil {
					t.Fatal(err)
				}
			}
			results := firstRun(t, program, batch, nil, rays)
			truth, err := chartref.EvaluateEmissive(faces, nil, nil, worldEmission, q, 65536, 0x72a9)
			if err != nil {
				t.Fatal(err)
			}
			for j, v := range results {
				a := float64(truth[j].RGB[0])
				b := float64(v[0])
				if a > 0 && b == 0 {
					lost++
				}
				if a == 0 && b > 0 || v[0] != v[1] || v[0] != v[2] || (a > 0) != (!sealed || q[j].Position[0] < phase/32) {
					t.Errorf("sealed %t phase %v probe %d got %v want %v", sealed, phase, j, v, a)
				}
				if b > 0 {
					positive++
				}
				count++
				got += b
				want += a
				abs += math.Abs(a - b)
			}
		}
		t.Logf("sealed %t positive %d/%d, error %.4f%% energy %.4f%%", sealed, positive, count, 100*abs/want, 100*got/want)
		t.Logf("lost %d", lost)
		if (rays == 4096 || area > 0) && (lost != 0 || want == 0 || abs/want > .15 || math.Abs(1-got/want) > .05 || count != 120) {
			t.Error("emitter screen")
		}
	}
}

// Convert the original PNG bytes and authored inputs independently of the
// packed GPU reader. The CPU oracle keeps the original visibleDonor sampler.
func firstMaterials(donors []visibleDonor) []firsthit.MaterialFace {
	white := &firsthit.Tile{Width: 1, Height: 1, Pixels: []uint32{0xffffffff}}
	tiles := map[*visibleTile]*firsthit.Tile{nil: white}
	tile := func(t *visibleTile) *firsthit.Tile {
		if v := tiles[t]; v != nil {
			return v
		}
		v := &firsthit.Tile{Width: 128, Height: 128, Pixels: make([]uint32, len(t))}
		for i, p := range t {
			x := uint32(0xff000000)
			for j, n := range p {
				x |= uint32(n*255+.5) << (8 * j)
			}
			v.Pixels[i] = x
		}
		tiles[t] = v
		return v
	}
	cache := map[firsthit.Material]*firsthit.Material{}
	list := make([]firsthit.MaterialFace, len(donors))
	for i, d := range donors {
		m := firsthit.Material{Tint: d.tint, Base: tile(d.base), ORM: tile(d.orm)}
		if d.orm != nil {
			m.Metal = 1
		}
		if cache[m] == nil {
			cache[m] = &m
		}
		list[i] = firsthit.MaterialFace{Material: cache[m], UV: d.uv, Paint: d.paint}
	}
	return list
}

func TestFirstSaved(t *testing.T) { firstSaved(t, compileFirstShader(t, false), 4096) }
func firstSaved(t *testing.T, program firstProgram, rays int) {
	dir := os.Getenv("KAIJU_GI_CHART_INPUT")
	if dir == "" {
		t.Skip("requires chartcheck export")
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
			support := newVisibleSupport(t, parts, layout)
			support.detail = newVisibleDetail(t, parts, layout)
			r.project(t, visibleTourView(name, 12))
			pairs, weights, _ := r.samples(t, support)
			queries := make([]chartref.Query, len(weights))
			for j := range queries {
				queries[j] = pairs[2*j]
			}
			b := firstPrepare(t, faces, firstMaterials(donors), queries)
			light, power := visibleLamp(name, 12)
			if power <= 0 {
				t.Fatal("missing lamp")
			}
			lights := []incident.Source{light}
			got := firstRun(t, program, b, lights, rays)
			ref, err := chartref.Evaluate(faces, lights, func(face int, u, v matrix.Float) matrix.Vec3 { return donors[face].reflectance(u, v) }, queries, 16384, 0xc5be3741)
			if err != nil {
				t.Fatal(err)
			}
			var e visibleError
			for j, x := range got {
				q := queries[j]
				e.add(ref[j], chartref.Estimate{RGB: x}, visibleAlbedo(q, faces[q.Face], &donors[q.Face]), weights[j])
			}
			t.Logf("error %.4f%% energy %.4f%% reference ray stderr %.4f%%", 100*e.absolute/e.truth, 100*e.estimate/e.truth, 100*e.noise/e.truth)
			if !(e.truth > 0 && e.estimate > 0) {
				t.Fatal("missing saved illumination")
			}
			miss := e.absolute/e.truth > .15 || math.Abs(1-e.estimate/e.truth) > .05
			if rays == 4096 && miss {
				t.Error("saved first-hit screen")
			} else if miss {
				t.Log("low-ray quality miss")
			}
		})
	}
}
func TestFirstSweep(t *testing.T) {
	if os.Getenv("KAIJU_GI_VISIBLE_REF") != "1" {
		t.Skip("optional ray count comparison")
	}
	program := compileFirstShader(t, false)
	for _, n := range []int{8, 32, 64, 128} {
		t.Run(fmt.Sprint(n), func(t *testing.T) { firstEmitter(t, program, n, 0); firstSaved(t, program, n) })
	}
}
func TestFirstArea(t *testing.T) { firstEmitter(t, compileFirstShader(t, false), 8, 8) }

// The two coplanar floor triangles have the same lift and share the x=z
// edge. Use exact binary positions on it. With unit direct emission and no
// reflected component the sum is an integer hit count, so changing reduction
// order cannot explain a difference in either RGB or traversal counts.
func firstPacketPartial(t *testing.T, packet firstProgram) {
	_, faces, _ := worldEmitter(1.0/32, false)
	var materials []firsthit.MaterialFace
	for i := range faces {
		materials = append(materials, firsthit.ConstantFace(matrix.Vec3{}, worldEmission(i, 0, 0)))
	}
	// Retain seven canary records after the last active query so a missing
	// lane mask corrupts the test suffix rather than accessing past the SSBO.
	const capacity = 17
	points := make([]chartref.Query, 24)
	for i := range points {
		x := matrix.Float(i-8) / 16
		points[i] = chartref.Query{Face: 0, Position: matrix.Vec3{x, 0, x}}
	}
	trials := []struct{ count, rays int }{{0, 1}, {1, 4}, {7, 8}, {8, 16}, {9, 32}, {15, 64}, {16, 1}, {17, 32}}
	control := compileFirstShader(t, false)
	want := make([][]uint32, len(trials))
	for _, program := range []firstProgram{control, packet} {
		isPacket := program.queriesPerGroup == 8
		if isPacket {
			slices.Reverse(points[:capacity])
			for i := range points[:capacity] {
				points[i].Face = i % 2
			}
		}
		b := firstPrepare(t, faces, materials, points)
		if _, err := b.Update(nil, 1, firsthit.MaxVisits, 29); err != nil {
			t.Fatal(err)
		}
		start := b.ResultOffset()
		canary := slices.Clone(b.Words()[start:])
		steps := []offscreen.Pass{program.pass(capacity)}
		err := offscreen.RunResidentSequence(steps, b.Words(), func(stage []uint32, submit func(int) error) error {
			var positive bool
			for i, trial := range trials {
				header, err := b.Update(nil, trial.rays, firsthit.MaxVisits, 29)
				if err != nil {
					return err
				}
				n := copy(stage, header)
				active := capacity
				if isPacket {
					active = trial.count
				}
				stage[6], stage[15] = uint32(active), capacity
				if err = submit(n); err != nil {
					return err
				}
				out := stage[start:]
				if !slices.Equal(out[4*active:], canary[4*active:]) {
					return fmt.Errorf("inactive query written at count %d", active)
				}
				if !isPacket {
					want[i] = slices.Clone(out[:4*capacity])
				}
				for j := range active {
					row := out[4*j:][:4]
					rgb, _, ok := firsthit.Decode(row)
					if !ok {
						return fmt.Errorf("invalid query %d at count %d", j, active)
					}
					positive = positive || rgb[0] > 0
					if isPacket {
						expected := want[i][4*(capacity-1-j):][:4]
						if !slices.Equal(row, expected) {
							return fmt.Errorf("%d rays, count %d, query %d got %v want %v", trial.rays, active, j, row, expected)
						}
					}
				}
			}
			if !positive {
				return fmt.Errorf("no direct emission observed")
			}
			return nil
		}, start)
		if err != nil {
			t.Fatal(err)
		}
	}
}

func TestFirstPacket(t *testing.T) {
	program := compileFirstShader(t, true)
	t.Run("partial", func(t *testing.T) { firstPacketPartial(t, program) })
	t.Run("emitter", func(t *testing.T) { firstEmitter(t, program, 32, 8) })
	t.Run("saved", func(t *testing.T) { firstSaved(t, program, 32) })
}
