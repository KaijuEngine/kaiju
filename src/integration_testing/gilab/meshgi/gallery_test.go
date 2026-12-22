package meshgi

import (
	"math"
	"math/rand/v2"
	"os"
	"testing"
	"time"

	"kaijuengine.com/matrix"
)

const galleryPath = "../../../../docs/examples/velvet/Content/models/Nocturne.glb"

func benchmarkGallery() string {
	if path := os.Getenv("KAIJU_GI_BENCH_GLB"); path != "" {
		return path
	}
	return galleryPath
}

// Independent random walks, no page table, history, interpolation or
// stored links. Only geometry and the point-light evaluation are shared.
func walk(s *Solver, h Hit, l Light, rng *rand.Rand) vec {
	return walkEnergy(s, h, l, rng, nil)
}

// Keep absolute per-bounce reference energy separate from the solver's
// reconstructed total, which may include a display filter or fallback.
func walkEnergy(s *Solver, h Hit, l Light, rng *rand.Rand, bounces *[depth]scalar) vec {
	var sum vec
	weight := h.Albedo
	for k := range depth {
		n := h.Normal
		a := vec{1, 0, 0}
		if matrix.Abs(n[0]) > .9 {
			a = vec{0, 1, 0}
		}
		b := n.Cross(a).Normal()
		u := scalar(rng.Float32())
		theta := scalar(rng.Float32() * 2 * math.Pi)
		d := b.Scale(matrix.Sqrt(u) * matrix.Cos(theta)).Add(n.Cross(b).Scale(matrix.Sqrt(u) * matrix.Sin(theta))).Add(n.Scale(matrix.Sqrt(1 - u)))
		var ok bool
		h, ok = s.scene.Trace(h.Position.Add(n.Scale(offset)), d, matrix.FloatMax)
		if !ok {
			break
		}
		v := weight.Multiply(s.Direct(h, l))
		sum.AddAssign(v)
		if bounces != nil {
			bounces[k] += luminance(v)
		}
		weight.MultiplyAssign(h.Albedo)
	}
	return sum
}

func galleryQuality(t *testing.T, s *Solver, cam Camera, l Light, label string, step int) {
	// Uniform screen grid offset from discovery rays. A failed lookup
	// counts as black. Split halves estimate reference sampling noise.
	q := NewSolver(s.scene, Config{Width: 32, Height: 18, Pages: 1})
	q.discover(cam)
	type measurement struct {
		estimate, ref, noise scalar
		error                scalar
		hit, miss            bool
		instance             int
		bounces              [depth]scalar
	}
	out := make([]measurement, len(q.view))
	parallel(len(out), func(i int) {
		h := q.view[i]
		if h.Instance < 0 {
			return
		}
		v, ok := s.Lookup(h)
		if !ok {
			v = vec{}
		}
		r := &out[i]
		rng := rand.New(rand.NewPCG(uint64(i), 42))
		var halves [2]vec
		for j := range halves {
			for range 512 {
				halves[j].AddAssign(walkEnergy(s, h, l, rng, &r.bounces))
			}
			halves[j].ScaleAssign(1. / 512)
		}
		ref := halves[0].Add(halves[1]).Scale(.5)
		r.estimate, r.ref = luminance(v), luminance(ref)
		r.noise, r.error = difference(halves[0], halves[1])*.5, difference(v, ref)
		r.hit, r.miss, r.instance = true, !ok, h.Instance
	})
	var mae, signal, estimate, noise scalar
	var n, miss int
	type budget struct {
		n, miss                                      int
		ref, missing, estimate, deficit, excess, mae scalar
		bounces                                      [depth]scalar
	}
	totals := make([]budget, len(s.scene.Instances)+1)
	for _, r := range out {
		if !r.hit {
			continue
		}
		n++
		if r.miss {
			miss++
		}
		mae += r.error
		signal += r.ref
		estimate += r.estimate
		noise += r.noise
		if !(r.estimate >= 0 && r.estimate < matrix.FloatMax && r.ref >= 0 && r.ref < matrix.FloatMax) {
			t.Fatal("invalid sample energy", r)
		}
		for _, i := range [2]int{r.instance, len(s.scene.Instances)} {
			b := &totals[i]
			b.n++
			b.ref += r.ref
			b.estimate += r.estimate
			b.mae += r.error
			if r.miss {
				b.miss++
				b.missing += r.ref
			} else {
				b.deficit += max(0, r.ref-r.estimate)
				b.excess += max(0, r.estimate-r.ref)
			}
			for k := range depth {
				b.bounces[k] += r.bounces[k] / 1024
			}
		}
	}
	if n == 0 || !(signal > 0) || !(estimate >= 0) {
		t.Fatal("invalid gallery samples")
	}
	t.Logf("QUALITY,%s,%d,%d,%d,%.9f,%.9f,%.9f,%.9f", label, step, n, miss, mae/scalar(n), signal/scalar(n), estimate/scalar(n), noise/scalar(n))
	// Sums permit exact partitioning by instance and coverage. A small
	// total error may hide large, mutually cancelling local errors.
	for i, b := range totals {
		if b.n == 0 {
			continue
		}
		name := "all"
		if i < len(s.scene.Instances) {
			name = s.scene.Instances[i].Mesh.Name
		} else {
			i = -1
		}
		t.Logf("ENERGY,%s,%d,%d,%s,%d,%d,%.9f,%.9f,%.9f,%.9f,%.9f,%.9f,%.9f,%.9f,%.9f,%.9f,%.9f", label, step, i, name, b.n, b.miss, b.ref, b.missing, b.estimate, b.deficit, b.excess, b.mae, b.bounces[0], b.bounces[1], b.bounces[2], b.bounces[3], b.bounces[4])
	}
}

// TestMeshRelightQuality samples the native gimeshbench relight path
// separately so the independent walks never enter the driver timings.
func TestMeshRelightQuality(t *testing.T) {
	requireScale(t)
	scene, cam, light, _, err := Demo(benchmarkGallery())
	if err != nil {
		t.Fatal(err)
	}
	var control [120]Stats
	modes := []string{"e21", "e22", "e23", "bypass", "e24"}
	if selectiveRun() || indexedRun() {
		modes = append(modes, "bypass25", "e25")
	}
	if indexedRun() {
		modes = append(modes, "bypass26", "e26")
	}
	for _, mode := range modes {
		cfg := DefaultConfig()
		cfg.Persistent = mode == "e22"
		cfg.Energy = mode == "e23"
		cfg.Differential = mode == "bypass" || mode == "e24"
		cfg.Selective = mode == "bypass25" || mode == "e25"
		cfg.Indexed = mode == "bypass26" || mode == "e26"
		cfg.DisableDifferentialCorrection = mode == "bypass" || mode == "bypass25" || mode == "bypass26"
		s := NewSolver(scene, cfg)
		for range 32 {
			s.Update(cam, light)
		}
		for i := range control {
			lamp := light
			lamp.Position[0] += 2 * matrix.Sin(scalar(2*math.Pi)*scalar(i+1)/120)
			stats := s.Update(cam, lamp)
			if cfg.DisableDifferentialCorrection {
				control[i] = stats
			} else if mode == "e24" || mode == "e25" || mode == "e26" {
				b := control[i]
				if stats.Fresh != b.Fresh || stats.Replayed != b.Replayed || stats.Direct != b.Direct ||
					stats.Discovery != b.Discovery || stats.LightDiscovery != b.LightDiscovery {
					t.Fatalf("relight sample counts differ at step %d", i+1)
				}
			}
			if (i+1)%15 == 0 {
				galleryQuality(t, s, cam, lamp, mode, i+1)
			}
		}
	}
}

// Additional views change both the visible surfaces and the light.
// The "gallery" subtest reproduces the primary view in isolation.
// Keep "offaxis" separate from the development views for final evaluation.
func TestMeshEnergyValidation(t *testing.T) {
	validateEnergyViews(t, 0)
}

// Measure the compact phone profile separately from the matched controls.
func TestMeshEnergyCompact(t *testing.T) {
	validateEnergyViews(t, 64)
}

func TestMeshEnergyDense(t *testing.T) {
	validateEnergyViews(t, 80)
}

func validateEnergyViews(t *testing.T, compactWidth int) {
	requireScale(t)
	scene, cam, l, cfg, err := Demo(benchmarkGallery())
	if err != nil {
		t.Fatal(err)
	}
	cfg = workloadConfig(cfg)
	if compactWidth != 0 {
		cfg = Config{Energy: !cfg.Differential && !cfg.Selective && !cfg.Indexed, Indexed: cfg.Indexed, Differential: cfg.Differential, Selective: cfg.Selective, Pages: 384, Spacing: .16, Width: compactWidth, Height: compactWidth * 9 / 16, Rays: 3}
	}
	for _, v := range []struct {
		name              string
		eye, target, lamp vec
	}{
		{"gallery", cam.Eye, cam.Target, l.Position},
		{"side", vec{-3.2, 1.45, 3.1}, vec{.4, .7, -1.2}, vec{1.45, 1.8, .9}},
		{"high", vec{2.9, 2.8, 3.4}, vec{-.8, .15, -.65}, vec{-.3, 1.3, -2.2}},
		{"offaxis", vec{-1.35, .92, 3.75}, vec{.55, 1.1, -1.6}, vec{3.25, 2.1, -1.05}},
	} {
		t.Run(v.name, func(t *testing.T) {
			c, lamp := cam, l
			c.Eye, c.Target, lamp.Position = v.eye, v.target, v.lamp
			s := NewSolver(scene, cfg)
			for range 64 {
				s.Update(c, lamp)
			}
			galleryQuality(t, s, c, lamp, v.name, 63)
		})
	}
}

func TestMeshGallery(t *testing.T) {
	requireScale(t)
	start := time.Now()
	scene, cam, l, cfg, err := Demo(benchmarkGallery())
	if err != nil {
		t.Fatal(err)
	}
	build := time.Since(start)
	cfg = workloadConfig(cfg)
	for _, run := range []struct {
		label   string
		pages   int
		spacing scalar
	}{{"large", 1536, cfg.Spacing}, {"fine", 1536, .16}} {
		options := cfg
		options.Pages = run.pages
		options.Spacing = run.spacing
		s := NewSolver(scene, options)
		for j := range 64 {
			record(t, run.label, scene, build, j, s.Update(cam, l), 0, 0)
		}
		galleryQuality(t, s, cam, l, run.label, 63)
	}
	s := NewSolver(scene, cfg)
	mover := -1
	for i, p := range scene.Instances {
		if p.Mesh.Name == "Sentry" {
			mover = i
		}
	}
	if mover < 0 {
		t.Fatal("missing Sentry")
	}
	original := scene.Instances[mover].Transform
	move := movePlacement()
	sumInvalid := 0
	var samples []Sample
	for j := range 320 {
		label := "gallery"
		c := cam
		var refit time.Duration
		switch {
		case j >= 256:
			label = "stop"
		case j >= 192:
			label = "rigid"
			tr := original
			tr.Translate(vec{-2.5 * scalar(j-191) / 64, 0, 0})
			before := time.Now()
			if err := move(scene, mover, tr); err != nil {
				t.Fatal(err)
			}
			refit = time.Since(before)
		case j >= 128:
			label = "return"
		case j >= 64:
			label = "orbit"
			a := scalar(j-63) * math.Pi / 64
			c.Eye[0] = 4.9 * matrix.Sin(a)
			c.Eye[2] = 4.9 * matrix.Cos(a)
		}
		r := s.Update(c, l)
		record(t, label, scene, build, j, r, 0, 0)
		if label == "rigid" {
			sumInvalid += r.Invalidated
			n := 0
			var direct, indirect scalar
			samples = s.Samples(samples)
			for _, p := range samples {
				if p.Instance == mover {
					n++
					direct += luminance(p.Direct)
					indirect += reflectedIndirect(s, p)
				}
			}
			if (!cfg.Indexed && r.Discovery == 0) || n == 0 {
				t.Fatal("moving instance disappeared", j)
			}
			t.Logf("RIGID,%d,%.6f,%d,%.8f,%.8f", j, ms(refit), n, direct/scalar(n), indirect/scalar(n))
		}
		switch j {
		case 0, 63, 127, 128, 143, 191, 223, 255, 319:
			galleryQuality(t, s, c, l, label, j)
		}
	}
	if sumInvalid == 0 {
		t.Fatal("no invalidations during rigid motion")
	}
}
func TestMovedPaths(t *testing.T) {
	scene, _ := makeRooms(t, 1, 2)
	s := NewSolver(scene, Config{Pages: 4, Width: 1, Height: 1})
	s.frame = 1
	a := Hit{Position: vec{0, 1, 0}, Normal: vec{0, 1, 0}}
	b := a
	b.Instance = 1
	b.Position[0] = 10
	i, j := s.request(a, true), s.request(b, true)
	p := &s.tiles[i]
	p.next = 4
	p.links[0] = link{slot: int32(j), generation: s.pages[j/cells].generation, point: b.Position}
	p.links[1] = link{slot: -1, point: vec{0, 0, 1}}
	p.links[2] = link{slot: -1, point: vec{0, 0, -1}}
	p.links[3] = link{slot: int32(i), generation: s.pages[i/cells].generation, point: vec{0, 1, 1}}
	m := matrix.Mat4Identity()
	m.Translate(vec{0, 0, 5})
	if err := scene.SetTransform(1, m); err != nil {
		t.Fatal(err)
	}
	s.refit()
	if s.locate(b) >= 0 || s.valid(p.links[0]) || s.valid(p.links[1]) || !s.valid(p.links[2]) || !s.valid(p.links[3]) {
		t.Fatal("incorrect segment invalidation", p.links[:4])
	}
	if err := scene.SetTransform(1, matrix.Mat4Identity()); err != nil {
		t.Fatal(err)
	}
	if err := scene.SetTransform(0, m); err != nil {
		t.Fatal(err)
	}
	s.refit()
	if s.free != 0 || s.locate(a) >= 0 {
		t.Fatal("multiple changes must reset old endpoints")
	}
}
