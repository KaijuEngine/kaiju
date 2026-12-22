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

// Independent random walks, no page table, history, interpolation or
// stored links. Only geometry and the point-light evaluation are shared.
func walk(s *Solver, h Hit, l Light, rng *rand.Rand) vec {
	var sum vec
	weight := h.Albedo
	for range depth {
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
		sum.AddAssign(weight.Multiply(s.Direct(h, l)))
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
	}
	out := make([]measurement, len(q.view))
	parallel(len(out), func(i int) {
		h := q.view[i]
		if h.Instance < 0 {
			return
		}
		v, ok := s.Lookup(h)
		rng := rand.New(rand.NewPCG(uint64(i), 42))
		var halves [2]vec
		for j := range halves {
			for range 512 {
				halves[j].AddAssign(walk(s, h, l, rng))
			}
			halves[j].ScaleAssign(1. / 512)
		}
		ref := halves[0].Add(halves[1]).Scale(.5)
		out[i] = measurement{luminance(v), luminance(ref), difference(halves[0], halves[1]) * .5, difference(v, ref), true, !ok}
	})
	var mae, signal, estimate, noise scalar
	var n, miss int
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
	}
	if n == 0 || !(signal > 0) || !(estimate >= 0) {
		t.Fatal("invalid gallery samples")
	}
	t.Logf("QUALITY,%s,%d,%d,%d,%.9f,%.9f,%.9f,%.9f", label, step, n, miss, mae/scalar(n), signal/scalar(n), estimate/scalar(n), noise/scalar(n))
}

func TestMeshGallery(t *testing.T) {
	requireScale(t)
	start := time.Now()
	path := os.Getenv("KAIJU_GI_BENCH_GLB")
	if path == "" {
		path = galleryPath
	}
	scene, cam, l, cfg, err := Demo(path)
	if err != nil {
		t.Fatal(err)
	}
	build := time.Since(start)
	cfg.Persistent = persistentRun()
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
					indirect += luminance(p.Indirect)
				}
			}
			if r.Discovery == 0 || n == 0 {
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
