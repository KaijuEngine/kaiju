// Copyright (c) 2015-present Brent Farris. MIT License.

package incident_test

import (
	"math"
	"slices"
	"testing"
	"time"

	"kaijuengine.com/matrix"
	"kaijuengine.com/rendering/gi"
	"kaijuengine.com/rendering/gi/incident"
)

// Same unrotated finite donor as TestIndependentFiniteDonor. The black
// receiver eliminates all feedback, so the area integral remains valid
// even when the solver evaluates multiple orders.
func dynamicScene() ([]incident.Triangle, []uint8, []incident.Point) {
	faces := []incident.Triangle{
		{P: [3]matrix.Vec3{{-1, -1, 0}, {1, -1, 0}, {0, 2, 0}}},
	}
	faces = append(faces, dynamicQuad(matrix.Vec3{-1, -.75, 1.5}, matrix.Vec3{0, 1.5, 0}, matrix.Vec3{2, 0, 0}, matrix.Vec3{.75, .125, .375})...)
	lights := []incident.Point{{Position: matrix.Vec3{1.75, -.25, 1}, Radiance: matrix.Vec3{3, 8, 5}, Constant: .25, Linear: .125, Quadratic: .75}}
	return faces, []uint8{3, 3, 3}, lights
}

func dynamicQuad(a, u, v, rho matrix.Vec3) []incident.Triangle {
	b, d := a.Add(u), a.Add(v)
	c := b.Add(v)
	return []incident.Triangle{{P: [3]matrix.Vec3{a, b, c}, Albedo: rho}, {P: [3]matrix.Vec3{a, c, d}, Albedo: rho}}
}

func dynamicConfig() incident.DynamicConfig {
	return incident.DynamicConfig{Directions: 168, Cell: .001, Orders: 4, MaxBytes: 16 << 20}
}

type dynamicCheck struct {
	config incident.DynamicConfig
	scene  *incident.Dynamic
}

func checkDynamic(t *testing.T, c incident.DynamicConfig) dynamicCheck {
	t.Helper()
	d, err := incident.NewDynamic(c)
	if err != nil {
		t.Fatal(err)
	}
	return dynamicCheck{c, d}
}

// A fresh solve is an oracle for stale geometry, chart, light and material
// state only. Physical controls below also check the result independently.
func (c dynamicCheck) update(t *testing.T, faces []incident.Triangle, levels []uint8, lights []incident.Point) []matrix.Vec3 {
	t.Helper()
	cfg := c.config
	fresh, err := incident.NewGuidedPropagation(faces, levels, cfg.Directions, nil, cfg.Cell, cfg.Orders)
	if err != nil {
		t.Fatal(err)
	}
	want, _, err := fresh.Update(lights)
	if err != nil {
		t.Fatal(err)
	}
	var result []matrix.Vec3
	for _, expected := range []bool{true, false} {
		got, changed, err := c.scene.Update(faces, levels, lights)
		if err != nil || changed != expected || len(got) != len(want) {
			t.Fatalf("expected change=%v, got %v, %d/%d sites, err=%v", expected, changed, len(got), len(want), err)
		}
		if n := c.scene.Bytes(); n < fresh.Bytes() || n > cfg.MaxBytes {
			t.Fatalf("bytes %d, field %d, budget %d", n, fresh.Bytes(), cfg.MaxBytes)
		}
		if expected {
			result = slices.Clone(got)
		}
		for i, x := range got {
			if x != want[i] {
				t.Fatalf("site %d got %v, fresh %v", i, x, want[i])
			}
			for _, v := range x {
				if !(v >= 0 && v <= matrix.FloatMax) {
					t.Fatalf("site %d invalid %v", i, x)
				}
			}
		}
	}
	return result
}

func checkBlack(t *testing.T, values []matrix.Vec3) {
	t.Helper()
	for i, x := range values {
		if x != (matrix.Vec3{}) {
			t.Fatalf("site %d leaked %v", i, x)
		}
	}
}

func TestDynamicVisibilitySegments(t *testing.T) {
	faces, levels, lights := dynamicScene()
	c := checkDynamic(t, dynamicConfig())
	base := c.update(t, faces, levels, lights)
	center := gi.Index(3, 1, 1)
	// For this lamp and receiver, a half door exposes x > 0. A screen
	// ending at z=1.2 on the lamp side exposes x > .5 on the donor.
	checkIntegral := func(v []matrix.Vec3, start float64) {
		t.Helper()
		area := donorIntegral(0, 0, start, 512)
		for k, weight := range []float64{2.25, 1, 1.875} {
			if math.Abs(float64(v[center][k])/(area*weight)-1) > .08 {
				t.Fatalf("x>%g got %v, expected red %g", start, v[center], area*2.25)
			}
		}
	}
	checkIntegral(base, -1)
	faces = append(faces, make([]incident.Triangle, 2)...)
	levels = append(levels, 3, 3)
	// Slide a black door across donor-to-receiver paths. It is below the
	// lamp, so no lamp-to-donor path intersects it.
	door := func(right matrix.Float) []matrix.Vec3 {
		t.Helper()
		copy(faces[3:], dynamicQuad(matrix.Vec3{right - 3, -3, .75}, matrix.Vec3{3, 0, 0}, matrix.Vec3{0, 6, 0}, matrix.Vec3{}))
		return c.update(t, faces, levels, lights)[:gi.Stride(3)]
	}
	checkIntegral(door(-1.5), -1)
	checkIntegral(door(0), 0)
	checkBlack(t, door(1.5))
	// Bend the two triangles in place. Shared vertices stay coincident.
	for i := 3; i < len(faces); i++ {
		for j, p := range faces[i].P {
			if p[0] > 0 {
				faces[i].P[j][0] = 0
				if p[1] > 0 {
					faces[i].P[j][2] = .5
				}
			}
		}
	}
	checkIntegral(c.update(t, faces, levels, lights), 0)
	checkBlack(t, door(1.5))
	checkIntegral(door(-1.5), -1)
	// Move only across lamp-to-donor paths. Neither endpoint of a
	// receiver-to-donor segment reaches the screen at x=1.25.
	screen := func(height matrix.Float) []matrix.Vec3 {
		t.Helper()
		copy(faces[3:], dynamicQuad(matrix.Vec3{1.25, -2, .75}, matrix.Vec3{0, 4, 0}, matrix.Vec3{0, 0, height - .75}, matrix.Vec3{}))
		return c.update(t, faces, levels, lights)[:gi.Stride(3)]
	}
	checkBlack(t, screen(1.6))
	checkIntegral(screen(1.2), .5)
	checkBlack(t, screen(1.6))
	if !slices.Equal(base, c.update(t, faces[:3], levels[:3], lights)) {
		t.Fatal("removing blocker did not restore open field")
	}
}

func TestDynamicReceiverAndReflector(t *testing.T) {
	faces, levels, lights := dynamicScene()
	c := checkDynamic(t, dynamicConfig())
	base := c.update(t, faces, levels, lights)
	original := slices.Clone(faces)
	update := func() []matrix.Vec3 {
		t.Helper()
		return c.update(t, faces, levels, lights)
	}
	center := gi.Index(3, 1, 1)
	for i := range faces[0].P {
		faces[0].P[i][2] += .35
	}
	moved := update()[center]
	faces[0].P[0][2] += .4
	bent := update()[center]
	if moved == base[center] || bent == moved || bent[0] <= 0 {
		t.Fatalf("no receiver response %v -> %v -> %v", base[center], moved, bent)
	}
	copy(faces, original)
	if !slices.Equal(base, update()) {
		t.Fatal("rigid return drift")
	}
	for i := 1; i < 3; i++ {
		faces[i].Albedo = matrix.Vec3{0, 0, 1}
	}
	if x := update()[center]; x[0] != 0 || x[1] != 0 || x[2] <= 0 {
		t.Fatalf("repaint left stale color %v", x)
	}
	for i := 1; i < 3; i++ {
		faces[i].Albedo = matrix.Vec3{}
	}
	checkBlack(t, update())
	copy(faces, original)
	faces[0].Albedo = matrix.Vec3{.75, .75, .75}
	if x := update()[center]; x[0] <= base[center][0] {
		t.Fatal("missing feedback from reflective receiver")
	}
	levels[0] = 5
	if len(update()) != gi.Stride(5)+2*gi.Stride(3) {
		t.Fatal("stale layout")
	}
	faces[0], faces[1] = faces[1], faces[0]
	levels[0], levels[1] = levels[1], levels[0]
	update()
	faces = faces[1:2]
	levels = levels[1:2]
	checkBlack(t, update())
	faces, levels, _ = dynamicScene()
	if !slices.Equal(base, update()) {
		t.Fatal("donor reinsertion drift")
	}
	lamps := slices.Clone(lights)
	lights[0].Radiance = matrix.Vec3{1, 0, 0}
	if x := update()[center]; x[0] <= 0 || x[1] != 0 || x[2] != 0 {
		t.Fatalf("stale light %v", x)
	}
	lights = nil
	checkBlack(t, update())
	lights = lamps
	if !slices.Equal(base, update()) {
		t.Fatal("lamp reinsertion drift")
	}
}

func TestDynamicEditStream(t *testing.T) {
	cfg := dynamicConfig()
	cfg.Directions = 32
	cfg.Cell = .12
	cfg.MaxBytes = 1 << 20
	c := checkDynamic(t, cfg)
	faces, levels, lights := dynamicScene()
	faces[0].Albedo = matrix.Vec3{.5, .4, .3}
	base := c.update(t, faces, levels, lights)
	// Return to the same pair of snapshots before comparing retained bytes.
	// Moving just one vertex also exercises in-place edits to caller slices.
	warm := func() {
		t.Helper()
		faces[0].P[2][2] = .3
		c.update(t, faces, levels, lights)
		faces[0].P[2][2] = 0
		if !slices.Equal(base, c.update(t, faces, levels, lights)) {
			t.Fatal("warm return drift")
		}
	}
	warm()
	bytes := c.scene.Bytes()
	for tick := range 96 {
		faces[0].P[2][2] = matrix.Float(tick%11) * .025
		levels[0] = uint8(2 + tick%4)
		lights[0].Position[0] = matrix.Float(tick%13)*.2 - 1
		faces[1].Albedo[0] = matrix.Float(tick%9) / 8
		faces = faces[:3]
		levels = levels[:3]
		if tick%4 != 0 {
			x := matrix.Float(tick%7)*.5 - 1.5
			faces = append(faces, dynamicQuad(matrix.Vec3{x - 3, -3, .75}, matrix.Vec3{3, 0, 0}, matrix.Vec3{0, 6, 0}, matrix.Vec3{})...)
			levels = append(levels, 2, 2)
		}
		c.update(t, faces, levels, lights)
	}
	faces, levels, lights = dynamicScene()
	faces[0].Albedo = matrix.Vec3{.5, .4, .3}
	warm()
	if bytes != c.scene.Bytes() {
		t.Fatalf("edit cycle retained stale state or storage %d -> %d", bytes, c.scene.Bytes())
	}
	t.Logf("96 edits, warm pair retained %d bytes", bytes)
}

func TestDynamicSnapshotBudget(t *testing.T) {
	faces, levels, lights := dynamicScene()
	door := dynamicQuad(matrix.Vec3{-1.5, -3, .75}, matrix.Vec3{3, 0, 0}, matrix.Vec3{0, 6, 0}, matrix.Vec3{})
	closed := append(slices.Clone(faces), door...)
	closedLevels := append(slices.Clone(levels), 3, 3)
	cfg := dynamicConfig()
	probe := checkDynamic(t, cfg)
	header := probe.scene.Bytes()
	open := probe.update(t, faces, levels, lights)
	one := probe.scene.Bytes()
	probe.update(t, closed, closedLevels, lights)
	both := probe.scene.Bytes()
	other := both - one + header
	if other <= header || both <= one {
		t.Fatal("missing second snapshot charge")
	}
	for _, limit := range []int{both, max(one, other)} {
		cfg.MaxBytes = limit
		c := checkDynamic(t, cfg)
		revisions := func(wantBuild, wantReuse uint64) {
			t.Helper()
			if b, r := c.scene.Revisions(); b != wantBuild || r != wantReuse {
				t.Fatalf("budget %d got %d builds, %d returns, expected %d, %d", limit, b, r, wantBuild, wantReuse)
			}
		}
		revisions(0, 0)
		c.update(t, faces, levels, lights)
		revisions(1, 0)
		checkBlack(t, c.update(t, closed, closedLevels, lights)[:gi.Stride(3)])
		revisions(2, 0)
		want := both
		if limit < both {
			want = other
		}
		if c.scene.Bytes() != want {
			t.Fatalf("unexpected resident bytes after warming %d, expected %d", c.scene.Bytes(), want)
		}
		// A bad light on a previous snapshot must leave the closed door
		// active and must not credit a successful cache return.
		if _, _, err := c.scene.Update(faces, levels, []incident.Point{{Linear: -1}}); err == nil {
			t.Fatal("accepted invalid previous light")
		}
		v, changed, err := c.scene.Update(closed, closedLevels, lights)
		if err != nil || changed {
			t.Fatal("failed edit replaced the active door")
		}
		checkBlack(t, v[:gi.Stride(3)])
		revisions(2, 0)
		for i := range 4 {
			// Re-enter with a different lamp and then change it without a
			// geometry edit. Neither path may reuse stale irradiance.
			moved := slices.Clone(lights)
			moved[0].Position[0] -= .5
			if slices.Equal(open, c.update(t, faces, levels, moved)) {
				t.Fatal("stale light on return")
			}
			if !slices.Equal(open, c.update(t, faces, levels, lights)) {
				t.Fatal("stationary geometry lost its lighting")
			}
			checkBlack(t, c.update(t, closed, closedLevels, lights)[:gi.Stride(3)])
			transitions := uint64(2*i + 2)
			if limit == both {
				revisions(2, transitions)
			} else {
				revisions(2+transitions, 0)
			}
		}
		b, r := c.scene.Revisions()
		t.Logf("budget %d bytes, builds %d, returns %d", limit, b, r)
	}
}

func TestDynamicRejectedEdits(t *testing.T) {
	cfg := dynamicConfig()
	faces, levels, lights := dynamicScene()
	// First prove the replacement is valid, then set a limit exactly
	// one byte too small for that snapshot alone.
	larger := []uint8{8, 8, 8}
	probe := checkDynamic(t, cfg)
	probe.update(t, faces, larger, lights)
	cfg.MaxBytes = probe.scene.Bytes() - 1
	c := checkDynamic(t, cfg)
	base := c.update(t, faces, levels, lights)
	retained := c.scene.Bytes()
	reject := func(f []incident.Triangle, n []uint8, l []incident.Point) {
		t.Helper()
		if v, changed, err := c.scene.Update(f, n, l); err == nil || changed || v != nil {
			t.Fatal("invalid edit accepted or published")
		}
		got, changed, err := c.scene.Update(faces, levels, lights)
		if err != nil || changed || !slices.Equal(got, base) || retained != c.scene.Bytes() {
			t.Fatalf("rejected edit damaged active scene, changed=%v error=%v", changed, err)
		}
		if b, r := c.scene.Revisions(); b != 1 || r != 0 {
			t.Fatal("rejected edit advanced revision")
		}
	}
	reject(faces, levels[:2], lights)
	reject(faces, []uint8{3, 2, 3}, lights)
	reject(faces, larger, lights)
	bad := slices.Clone(faces)
	bad[0].P[0] = bad[0].P[1]
	reject(bad, levels, lights)
	bad = slices.Clone(faces)
	bad[1].Albedo[2] = matrix.Float(math.NaN())
	reject(bad, levels, lights)
	reject(faces, levels, []incident.Point{{Constant: -1}})
	reject(faces, levels, make([]incident.Point, 33))
	reject(faces, []uint8{4, 3, 3}, []incident.Point{{Constant: -1}})
}

func TestDynamicConfigLimits(t *testing.T) {
	good := dynamicConfig()
	header := checkDynamic(t, good).scene.Bytes()
	for _, bad := range []func(*incident.DynamicConfig){
		func(c *incident.DynamicConfig) { c.MaxBytes = header - 1 },
		func(c *incident.DynamicConfig) { c.Directions = 0 },
		func(c *incident.DynamicConfig) { c.Directions = 4097 },
		func(c *incident.DynamicConfig) { c.Cell = matrix.Float(math.NaN()) },
		func(c *incident.DynamicConfig) { c.Cell = 0 },
		func(c *incident.DynamicConfig) { c.Orders = 0 },
		func(c *incident.DynamicConfig) { c.Orders = 17 },
	} {
		c := good
		bad(&c)
		if _, err := incident.NewDynamic(c); err == nil {
			t.Fatalf("accepted invalid config %+v", c)
		}
	}
}

// The lamp stays on the +X side of the screen and never touches it.
// At z=1.10 every lamp-to-reflector segment crosses x=1.25 within
// z=[1.018,1.130], entirely inside the opaque screen. Both reflectors
// go dark, so all higher orders must also be exactly black.
func TestAdvanceLampBehindScreen(t *testing.T) {
	t.Run("isolated", func(t *testing.T) { checkScreenTransition(t, false) })
	t.Run("unrelated-light", func(t *testing.T) { checkScreenTransition(t, true) })
}

func checkScreenTransition(t *testing.T, otherRoom bool) {
	rho := matrix.Vec3{.8, .8, .8}
	faces := []incident.Triangle{
		{P: [3]matrix.Vec3{{-1, -1, 0}, {1, -1, 0}, {0, 2, 0}}, Albedo: rho},
		{P: [3]matrix.Vec3{{-1, -1, 1.5}, {0, 2, 1.5}, {1, -1, 1.5}}, Albedo: rho},
	}
	faces = append(faces, dynamicQuad(matrix.Vec3{1.25, -3, .75}, matrix.Vec3{0, 6, 0}, matrix.Vec3{0, 0, .45}, matrix.Vec3{})...)
	levels := []uint8{3, 3, 3, 3}
	if otherRoom {
		// The bright rectangle below is directly illuminated. Every ray
		// from it to the upper reflector crosses the extended screen at
		// z <= 1. The other reflector faces away. Black triangles cannot
		// relay energy. The lit side must not hide a loss on the dark side.
		faces[2].P[0][2], faces[2].P[1][2], faces[3].P[0][2] = -4, -4, -4
		faces = append(faces, dynamicQuad(matrix.Vec3{1.5, -2, -2.5}, matrix.Vec3{1.5, 0, 0}, matrix.Vec3{0, 4, 0}, rho)...)
		faces = append(faces, dynamicQuad(matrix.Vec3{2, -1, 0}, matrix.Vec3{0, 2, 0}, matrix.Vec3{1, 0, 0}, matrix.Vec3{})...)
		levels = append(levels, 3, 3, 12, 12)
	}
	build := func() *incident.Field {
		t.Helper()
		f, err := incident.NewGuidedPropagation(faces, levels, 168, nil, .35, 16)
		if err != nil {
			t.Fatal(err)
		}
		return f
	}
	full, rolling := build(), build()
	center := gi.Index(3, 1, 1)
	for tick := 0; tick <= 8; tick++ {
		p := matrix.Vec3{1.27, matrix.Float(tick) * .01, 1.10}
		open := tick == 0 || tick == 8
		if open {
			p[2] = 1.25
		}
		lamps := []incident.Point{{Position: p, Constant: 1, Radiance: matrix.Vec3One()}}
		want, _, err := full.Update(lamps)
		if err != nil {
			t.Fatal(err)
		}
		got, _, err := rolling.Advance(lamps)
		if err != nil || len(got) != len(want) {
			t.Fatalf("tick %d: invalid update, err=%v", tick, err)
		}
		t.Logf("tick %d center Y: full %.9g, rolling %.9g", tick, want[center][0], got[center][0])
		if otherRoom {
			positive := 6*gi.Stride(3) + gi.Index(12, 4, 4)
			if want[positive][0] <= 0 || got[positive][0] <= 0 {
				t.Fatalf("tick %d: unrelated receiver lost light", tick)
			}
		}
		if open {
			if want[center][0] <= 0 || got[center][0] <= 0 {
				t.Fatalf("tick %d: missed positive response", tick)
			}
		} else {
			n := len(want)
			if otherRoom {
				n = 2 * gi.Stride(3)
			}
			checkBlack(t, want[:n])
			if !slices.Equal(got[:n], want[:n]) {
				t.Errorf("tick %d: retained lighting after occlusion", tick)
			}
		}
		if _, changed, err := rolling.Confirm(lamps); err != nil || changed {
			t.Fatalf("tick %d: same-frame drift", tick)
		}
	}
}

// CPU-only microbenchmark. Both alternating runs use exactly the same
// open/closed sequence. Only the retained storage budget changes.
func BenchmarkDynamic(b *testing.B) {
	benchmarkDynamicUpdates(b, dynamicConfig())
}

func BenchmarkDynamicShared(b *testing.B) {
	cfg := dynamicConfig()
	cfg.Cell = .35
	benchmarkDynamicUpdates(b, cfg)
}

func benchmarkDynamicUpdates(b *testing.B, config incident.DynamicConfig) {
	for _, mode := range []string{"Idle", "Lamp", "DoorCached", "DoorEvicted", "DoorSweep", "ReceiverBend"} {
		b.Run(mode, func(b *testing.B) {
			faces, levels, lights := dynamicScene()
			door := dynamicQuad(matrix.Vec3{-1.5, -3, .75}, matrix.Vec3{3, 0, 0}, matrix.Vec3{0, 6, 0}, matrix.Vec3{})
			closed := append(slices.Clone(faces), door...)
			closedLevels := append(slices.Clone(levels), 3, 3)
			cfg := config
			if mode == "DoorEvicted" {
				// Measure both individual snapshots on this architecture.
				for i, f := range [][]incident.Triangle{faces, closed} {
					d, err := incident.NewDynamic(config)
					if err != nil {
						b.Fatal(err)
					}
					if _, _, err := d.Update(f, closedLevels[:len(f)], lights); err != nil {
						b.Fatal(err)
					}
					if i == 0 || d.Bytes() > cfg.MaxBytes {
						cfg.MaxBytes = d.Bytes()
					}
				}
			}
			d, err := incident.NewDynamic(cfg)
			if err != nil {
				b.Fatal(err)
			}
			step := func(i int) time.Duration {
				f, n := faces, levels
				switch mode {
				case "Lamp":
					lights[0].Position[0] = matrix.Float(i%17)*.125 - 1
				case "DoorCached", "DoorEvicted":
					if i%2 == 1 {
						f, n = closed, closedLevels
					}
				case "DoorSweep":
					f, n = closed, closedLevels
					for k, item := range door {
						for j, p := range item.P {
							f[k+3].P[j][0] = p[0] - matrix.Float(i%13)*.25
						}
					}
				case "ReceiverBend":
					f[0].P[0][2] = matrix.Float(i%13) * .025
				}
				// The benchmark clock uses QueryPerformanceCounter on Windows.
				// time.Now can quantize an entire short update to zero.
				start := b.Elapsed()
				v, changed, err := d.Update(f, n, lights)
				elapsed := b.Elapsed() - start
				if err != nil || len(v) == 0 || changed != (mode != "Idle" || i == 0) {
					b.Fatalf("update %d: changed=%v err=%v", i, changed, err)
				}
				return elapsed
			}
			const warm = 32
			for i := range warm {
				step(i)
			}
			before, reused := d.Revisions()
			samples := make([]time.Duration, b.N)
			b.ReportAllocs()
			b.ResetTimer()
			for i := range b.N {
				samples[i] = step(i + warm)
			}
			b.StopTimer()
			builds, returns := d.Revisions()
			count := uint64(b.N)
			if (mode == "DoorCached" && returns-reused != count) || ((mode == "DoorEvicted" || mode == "DoorSweep" || mode == "ReceiverBend") && builds-before != count) {
				b.Fatalf("unexpected revisions %d builds, %d returns", builds-before, returns-reused)
			}
			var sum time.Duration
			for _, sample := range samples {
				sum += sample
			}
			slices.Sort(samples)
			b.ReportMetric(float64(sum)/float64(b.N), "wall-ns/op")
			b.ReportMetric(float64(samples[(95*b.N-1)/100]), "p95-ns/op")
			b.ReportMetric(float64(builds-before)/float64(b.N), "builds/op")
			b.ReportMetric(float64(returns-reused)/float64(b.N), "returns/op")
			b.ReportMetric(float64(d.Bytes()), "retained-B")
		})
	}
}
