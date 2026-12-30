// Copyright (c) 2015-present Brent Farris. MIT License.

package gibake

import (
	"context"
	"errors"
	"math"
	"slices"
	"testing"

	"kaijuengine.com/matrix"
	"kaijuengine.com/rendering/lighting"
	"kaijuengine.com/rendering/virtual_geometry"
)

// Horizontal plane facing up. A large extent makes it an effective
// hemisphere for stratified rays but leaves an analytic reference.
func testFloor(y matrix.Float) Instance {
	const d = 10000
	m := matrix.Mat4Identity()
	m.Translate(matrix.Vec3{0, y, 0})
	return Instance{
		Mesh: "floor", Model: m,
		Vertices: []virtual_geometry.Vertex{
			{Position: matrix.Vec3{-d, 0, -d}, UV0: matrix.Vec2{0, 0}},
			{Position: matrix.Vec3{-d, 0, d}, UV0: matrix.Vec2{0, 1}},
			{Position: matrix.Vec3{d, 0, d}, UV0: matrix.Vec2{1, 1}},
			{Position: matrix.Vec3{d, 0, -d}, UV0: matrix.Vec2{1, 0}},
		},
		Indices: []uint32{0, 1, 2, 0, 2, 3},
	}
}

func solveTestScene(t *testing.T, s *Scene, positions []matrix.Vec3, workers int) []Result {
	t.Helper()
	tr, err := NewCPU(t.Context(), s)
	if err != nil {
		t.Fatal(err)
	}
	defer tr.Close()
	done := 0
	r, err := Solve(t.Context(), s, tr, positions, lighting.BakedGI{Samples: 128, Bounces: 1, Workers: workers, Seed: 78}, func(n, total int) {
		if total != len(positions) || n <= done || n > total {
			t.Errorf("invalid progress %d/%d after %d", n, total, done)
		}
		done = n
	})
	if err != nil {
		t.Fatal(err)
	}
	if done != len(positions) {
		t.Fatalf("incomplete progress %d", done)
	}
	return r
}

func TestSolveLightModes(t *testing.T) {
	origin := []matrix.Vec3{{}}
	wall := testFloor(-1)
	wall.Material.Albedo = matrix.Vec3{1, 0, 0}
	s := Scene{Instances: []Instance{wall}, Lights: []Light{{
		Mode: "mixed", Type: "directional", Direction: matrix.Vec3Down(),
		Color: matrix.Vec3One(), Intensity: math.Pi, CastsShadows: true,
	}}}
	mixed := solveTestScene(t, &s, origin, 1)[0]
	if mixed.Coefficients[0] != (matrix.Vec3{.5, 0, 0}) || mixed.Coefficients[2] != (matrix.Vec3{-.5, 0, 0}) {
		t.Fatalf("expected red bounce, no live direct contribution: %v", mixed)
	}
	s.Lights[0].Mode = "baked"
	baked := solveTestScene(t, &s, origin, 1)[0]
	if baked.Coefficients[0] != (matrix.Vec3{.75, .25, .25}) || baked.Coefficients[2] != (matrix.Vec3{0, .5, .5}) {
		t.Fatalf("expected direct white light exactly once: %v", baked)
	}
	s.Lights[0].Mode = "real-time"
	if got := solveTestScene(t, &s, origin, 1)[0]; got.Coefficients != ([4]matrix.Vec3{}) {
		t.Fatalf("live light leaked into bake: %v", got)
	}
	s.Sky = matrix.Vec3One()
	if got := solveTestScene(t, &s, origin, 1)[0]; got != mixed {
		t.Fatalf("uniform sky must contribute only via bounce: %v vs %v", got, mixed)
	}
	s.Instances[0].Material.Metallic = 1
	if got := solveTestScene(t, &s, origin, 1)[0]; got.Coefficients != ([4]matrix.Vec3{}) {
		t.Fatalf("metallic surface emitted diffuse bounce: %v", got)
	}
}

func TestSolveSurfaceAndProbeConsumers(t *testing.T) {
	wall := testFloor(-1)
	wall.Material.Emission = matrix.Vec3{4, 2, 1}
	s := Scene{Instances: []Instance{wall}}
	tr, err := NewCPU(t.Context(), &s)
	if err != nil {
		t.Fatal(err)
	}
	defer tr.Close()
	g, err := newGeometry(&s, tr)
	if err != nil {
		t.Fatal(err)
	}
	normal := matrix.Vec3Down()
	var surface matrix.Vec3
	var probe Result
	solver := transport{geometry: g, batch: 128, emit: func(_ int, s Incident) {
		// Future lightmap texel integration. Do not use SH reconstruction
		// to compute the reference, or a projection error would pass.
		surface.AddAssign(s.Energy.Scale(max(0, s.Direction.Dot(normal))))
		probe.accumulate(s)
	}}
	if err := solver.integrate(t.Context(), []matrix.Vec3{{}}, directions(128, 42), 1, 42); err != nil {
		t.Fatal(err)
	}
	reconstructed := probe.Coefficients[0].Subtract(probe.Coefficients[2])
	if surface != wall.Material.Emission || surface != reconstructed {
		t.Fatalf("surface %v, projected %v", surface, reconstructed)
	}
}

func TestSolveCutoutsAndVisibility(t *testing.T) {
	near, far := testFloor(1), testFloor(3)
	near.Material.Cutoff = .5
	near.Material.Sample = func(in Inputs) Surface {
		if in.UV[0] < .5 {
			return Surface{}
		}
		return Surface{Opacity: 1}
	}
	s := Scene{Instances: []Instance{near, far}, Lights: []Light{{
		Mode: "baked", Type: "point", Position: matrix.Vec3{0, 2, 0},
		Color: matrix.Vec3One(), Intensity: math.Pi, Constant: 1, CastsShadows: true,
	}}}
	points := []matrix.Vec3{{-2, 0, 0}, {2, 0, 0}}
	results := solveTestScene(t, &s, points, 1)
	if results[0].Coefficients[0] != matrix.Vec3One().Scale(.25) || results[1].Coefficients[0] != (matrix.Vec3{}) {
		t.Fatalf("cutout blocker or point source distance broken: %v", results)
	}
	for i, dist := range []matrix.Float{3, 1} {
		if matrix.Abs(results[i].Visibility[2]-dist) > .0001 || results[i].Visibility[3] != matrix.FloatMax || results[i].Inside {
			t.Fatalf("wrong visibility at %d: %v", i, results[i])
		}
	}
	s.Lights[0].CastsShadows = false
	results = solveTestScene(t, &s, points, 1)
	if results[0].Coefficients[0] != results[1].Coefficients[0] {
		t.Fatal("non-shadowing light incorrectly blocked")
	}
}

func TestSolveStableWorkersAndCancellation(t *testing.T) {
	floor := testFloor(-1)
	floor.Material.Albedo = matrix.Vec3{.75, .5, .25}
	s := Scene{Sky: matrix.Vec3One(), Instances: []Instance{floor}}
	points := make([]matrix.Vec3, 71)
	for i := range points {
		points[i][0] = matrix.Float(i)
	}
	if !slices.Equal(solveTestScene(t, &s, points, 1), solveTestScene(t, &s, points, 4)) {
		t.Fatal("worker count changed the bake")
	}
	tr, err := NewCPU(t.Context(), &s)
	if err != nil {
		t.Fatal(err)
	}
	defer tr.Close()
	ctx, cancel := context.WithCancel(t.Context())
	defer cancel()
	got, err := Solve(ctx, &s, tr, points, lighting.BakedGI{Samples: 128, Workers: 1}, func(done, total int) { cancel() })
	if got != nil || !errors.Is(err, context.Canceled) {
		t.Fatalf("cancellation returned %d results, %v", len(got), err)
	}
}

func TestSolveSpotFalloff(t *testing.T) {
	l := Light{Type: "spot", Color: matrix.Vec3One(), Direction: matrix.Vec3Down(), Intensity: math.Pi, Constant: 1, Cutoff: .9, OuterCutoff: .7, Range: 10}
	for _, tt := range []struct {
		p        matrix.Vec3
		expected matrix.Float
	}{
		{matrix.Vec3{0, -9, 0}, 1}, {matrix.Vec3{0, -9.5, 0}, .5},
		{matrix.Vec3{0, -10, 0}, 0}, {matrix.Vec3{3, -4, 0}, .5},
		{matrix.Vec3{0, 1, 0}, 0},
	} {
		_, got := incidentLight(&l, tt.p)
		if matrix.Abs(got[0]-tt.expected) > .0001 {
			t.Fatalf("spot at %v = %v, want %v", tt.p, got, tt.expected)
		}
	}
}

// Build a two-metre room just below y=0. Each quad faces the interior.
// The red emitter outside the ceiling must be seen through an opening
// but never through the closed ceiling, including near a probe cell edge.
func transportRoom(open bool) *Scene {
	scene := new(Scene)
	center := matrix.Vec3{0, -1, 0}
	panel := func(p, n matrix.Vec3) Instance {
		u := n.Orthogonal()
		v := n.Cross(u)
		obj := Instance{Model: matrix.Mat4Identity(), Indices: []uint32{0, 1, 2, 0, 2, 3}}
		for _, d := range []matrix.Vec3{u.Negative().Subtract(v), u.Subtract(v), u.Add(v), v.Subtract(u)} {
			obj.Vertices = append(obj.Vertices, virtual_geometry.Vertex{Position: p.Add(d), Normal: n})
		}
		obj.Material.Albedo = matrix.NewVec3XYZ(.75)
		return obj
	}
	for a := range 3 {
		for _, sign := range []matrix.Float{-1, 1} {
			var d matrix.Vec3
			d[a] = sign
			if open && d == matrix.Vec3Up() {
				continue
			}
			scene.Instances = append(scene.Instances, panel(center.Add(d), d.Negative()))
		}
	}
	emitter := panel(matrix.Vec3Up(), matrix.Vec3Down())
	emitter.Material.Emission = matrix.Vec3{4, 0, 0}
	scene.Instances = append(scene.Instances, emitter)
	return scene
}

func TestSolveSealedRoom(t *testing.T) {
	options := lighting.BakedGI{Backend: "cpu", Samples: 64, Bounces: 2, Spacing: 1, MemoryMiB: 1}
	var inside [2]matrix.Float
	for i, open := range []bool{false, true} {
		bake, err := Run(t.Context(), transportRoom(open), options, false, nil)
		if err != nil {
			t.Fatal(err)
		}
		outside, cov := bake.Field.Sample(matrix.Vec3{0, .125, 0}, matrix.Vec3Up())
		if cov < .99 || outside[0] < .1 {
			t.Fatalf("no exposed red reference: %v, coverage %v", outside, cov)
		}
		foot, cov := bake.Field.Sample(matrix.Vec3{0, -1.99, 0}, matrix.Vec3Up())
		if cov < .99 {
			t.Fatalf("room has no valid probes: %v", cov)
		}
		inside[i] = foot[0]
		if !open {
			for _, p := range []matrix.Vec3{{0, -.02, 0}, {.2, -.1, -.25}, {-.7, -.24, .3}} {
				got, coverage := bake.Field.Sample(p, matrix.Vec3Down())
				if coverage < .99 || got[0] > .01*outside[0] {
					t.Fatalf("leak or gap at %v: %v, coverage %v", p, got, coverage)
				}
			}
		}
		t.Logf("open=%t: %d probes, %d bytes, red outside %.4g floor %.4g", open, bake.Probes, bake.Bytes, outside[0], foot[0])
	}
	if inside[1] <= .01 || inside[0] > .01*inside[1] {
		t.Fatalf("closed/open floor red %v", inside)
	}
}

func TestSolveSolidExclusion(t *testing.T) {
	room := transportRoom(false)
	// Reverse all six interior walls, so their backs now enclose solid.
	for i := range room.Instances[:6] {
		q := &room.Instances[i]
		slices.Reverse(q.Indices)
		q.Material.Emission = matrix.Vec3One()
	}
	out := solveTestScene(t, room, []matrix.Vec3{{0, -1, 0}, {0, .5, 0}}, 1)
	if !out[0].Inside || out[0].Coefficients != ([4]matrix.Vec3{}) || out[1].Inside || out[1].Coefficients[0].IsZero() {
		t.Fatalf("excluding solid receivers changed a neighboring probe: %+v", out)
	}
}

func BenchmarkSolveRoom(b *testing.B) {
	scene := transportRoom(true)
	opts := lighting.BakedGI{Backend: "cpu", Samples: 64, Bounces: 2, Spacing: 1, MemoryMiB: 1}
	plan, err := Layout(b.Context(), scene, opts)
	if err != nil {
		b.Fatal(err)
	}
	tr, err := NewCPU(b.Context(), scene)
	if err != nil {
		b.Fatal(err)
	}
	defer tr.Close()
	b.ReportAllocs()
	for b.Loop() {
		if _, err := Solve(b.Context(), scene, tr, plan.Positions, opts, nil); err != nil {
			b.Fatal(err)
		}
	}
	b.ReportMetric(float64(len(plan.Positions)), "probes/op")
}
