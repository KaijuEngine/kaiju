package meshgi

import (
	"fmt"
	"math"
	"math/rand/v2"
	"os"
	"runtime"
	"slices"
	"strings"
	"testing"
	"time"

	"kaijuengine.com/matrix"
)

func experiment27(t *testing.T) ([]string, *Scene, Camera, Light, Config) {
	t.Helper()
	if os.Getenv("KAIJU_GI_27") != "1" {
		t.Skip("set KAIJU_GI_27=1 for the operator comparison")
	}
	names := os.Getenv("KAIJU_GI_27_MODES")
	if names == "" {
		names = "energy,differential,indexed,sparsefull,sparse,compressed,preview,full,hybrid,fine,cascade,residual"
	}
	w, c, l, cfg, err := Demo(benchmarkGallery())
	if err != nil {
		t.Fatal(err)
	}
	t.Logf("DEVICE27,%s,%s,%s,%d,%d,%d,%d", runtime.GOOS, runtime.GOARCH, runtime.Version(), runtime.GOMAXPROCS(0), w.Triangles, len(w.Instances), w.Bytes)
	return strings.Split(names, ","), w, c, l, cfg
}

// Keep the independent screen grid and random stream of galleryQuality.
// Never give an operator the probe grid or path data during construction.
type reference27 struct {
	hit   Hit
	value vec
	noise scalar
}

func referenceGrid27(w *Scene, c Camera, l Light, walks int) []reference27 {
	return referenceStream27(w, c, l, walks, 42)
}

func referenceStream27(w *Scene, c Camera, l Light, walks int, seed uint64) []reference27 {
	ref := NewSolver(w, Config{Width: 32, Height: 18, Pages: 1})
	ref.discover(c)
	out := make([]reference27, len(ref.view))
	parallel(len(out), func(i int) {
		h := ref.view[i]
		out[i].hit = h
		if h.Instance < 0 || walks == 0 {
			return
		}
		rng := rand.New(rand.NewPCG(uint64(i), seed))
		var halves [2]vec
		for k := range halves {
			for range walks / 2 {
				halves[k].AddAssign(walk(ref, h, l, rng))
			}
			halves[k].ScaleAssign(2 / scalar(walks))
		}
		out[i].value = halves[0].Add(halves[1]).Scale(.5)
		out[i].noise = difference(halves[0], halves[1]) * .5
	})
	return out
}
func measureGrid27(t *testing.T, name, label string, step int, op Operator27, grid []reference27) {
	t.Helper()
	var ref, est, miss, deficit, excess, mae, noise scalar
	var n, m int
	for _, p := range grid {
		if p.hit.Instance < 0 {
			continue
		}
		v, ok := op.Lookup(p.hit)
		r := luminance(p.value)
		if !ok {
			v = vec{}
			m++
			miss += r
		} else {
			for _, x := range v {
				if !(x >= 0 && x < matrix.FloatMax) {
					t.Fatalf("%s %s invalid RGB %v", name, label, v)
				}
			}
			deficit += max(0, r-luminance(v))
			excess += max(0, luminance(v)-r)
		}
		ref += r
		est += luminance(v)
		n++
		mae += difference(v, p.value)
		noise += p.noise
	}
	if n == 0 || !(ref > 0) {
		t.Fatal("no reference")
	}
	t.Logf("QUALITY27,%s,%s,%d,%d,%d,%.9g,%.9g,%.9g,%.9g,%.9g,%.9g,%.9g,%.9g", name, label, step, n, m, est/ref, (miss+deficit+excess)/ref, mae/scalar(n), noise/scalar(n), miss/ref, deficit/ref, excess/ref, ref)
}

func moved27(c Camera, l Light, phase string, i int) (Camera, Light) {
	theta := scalar(2*math.Pi) * scalar(i+1) / 120
	switch phase {
	case "orbit":
		c.Eye[0] += 4.5 * matrix.Sin(theta)
		c.Eye[2] = 4.5 * matrix.Cos(theta)
	case "relight":
		l.Position[0] += 2 * matrix.Sin(theta)
	}
	return c, l
}
func TestOperator27Gallery(t *testing.T) {
	names, w, c, l, cfg := experiment27(t)
	views := views27(c, l)
	pilot := os.Getenv("KAIJU_GI_27_PILOT") == "1"
	if pilot {
		views = views[:1]
	}
	var primary, orbit []reference27
	if !pilot {
		opposite := c
		opposite.Eye[0] = 4.9 * matrix.Sin(scalar(math.Pi))
		opposite.Eye[2] = 4.9 * matrix.Cos(scalar(math.Pi))
		orbit = referenceGrid27(w, opposite, l, 1024)
	}
	for _, v := range views {
		camera, lamp := c, l
		camera.Eye, camera.Target, lamp.Position = v.eye, v.target, v.light
		grid := referenceGrid27(w, camera, lamp, 1024)
		if v.name == "gallery" {
			primary = grid
		}
		for _, name := range names {
			op := NewOperator27(name, w, cfg)
			for j := range 64 {
				start := time.Now()
				r := op.Update(camera, lamp, Screen{})
				if j == 0 {
					t.Logf("BUILD27,%s,%s,%.6f,%d,%d,%d,%d,%d,%d", name, v.name, ms(time.Since(start)), r.Bytes, r.Fresh, r.Direct, r.Resident, r.Edges, r.Dropped)
				}
			}
			measureGrid27(t, name, v.name, 64, op, grid)
			if v.name == "gallery" && !pilot {
				for i := range 64 {
					a := scalar(i+1) * math.Pi / 64
					eye := c
					eye.Eye[0] = 4.9 * matrix.Sin(a)
					eye.Eye[2] = 4.9 * matrix.Cos(a)
					op.Update(eye, l, Screen{})
					if i == 63 {
						measureGrid27(t, name, "orbit", 64, op, orbit)
					}
				}
				for i := range 64 {
					op.Update(c, l, Screen{})
					if i == 0 || i == 3 || i == 63 {
						measureGrid27(t, name, "return", i+1, op, primary)
					}
				}
			}
		}
	}
	if pilot {
		return
	}
	var grids [8][]reference27
	for k := range grids {
		_, lamp := moved27(c, l, "relight", 15*k+14)
		grids[k] = referenceGrid27(w, c, lamp, 1024)
	}
	for _, name := range names {
		op := NewOperator27(name, w, cfg)
		for range 32 {
			op.Update(c, l, Screen{})
		}
		for i := range 120 {
			_, lamp := moved27(c, l, "relight", i)
			op.Update(c, lamp, Screen{})
			if (i+1)%15 == 0 {
				measureGrid27(t, name, "relight", i+1, op, grids[i/15])
			}
		}
		// Jump the lamp from the end of the sweep to its positive extreme.
		_, lamp := moved27(c, l, "relight", 29)
		for i := range 32 {
			start := time.Now()
			op.Update(c, lamp, Screen{})
			if i < 4 {
				t.Logf("STEP27,%s,%d,%.7f", name, i+1, ms(time.Since(start)))
			}
			if i == 0 || i == 3 || i == 31 {
				measureGrid27(t, name, "jump", i+1, op, grids[1])
			}
		}
	}
}

// Time the full external call, even for a stationary no-op. Log after the
// measured section. One separate lookup workload keeps lazy per-hit work
// visible. A rendered frame is outside the scope of this CPU measurement.
func TestOperator27Driver(t *testing.T) {
	names, w, c, l, cfg := experiment27(t)
	grid := referenceGrid27(w, c, l, 0)
	repeats := 3
	if os.Getenv("KAIJU_GI_27_PILOT") == "1" {
		repeats = 1
	}
	for run := range repeats {
		if run > 0 {
			slices.Reverse(names)
		}
		for _, name := range names {
			for _, phase := range []string{"stationary", "orbit", "relight"} {
				runtime.GC()
				var before, after runtime.MemStats
				runtime.ReadMemStats(&before)
				start := time.Now()
				op := NewOperator27(name, w, cfg)
				first := op.Update(c, l, Screen{})
				cold := time.Since(start)
				runtime.ReadMemStats(&after)
				warmRays := first.Fresh
				start = time.Now()
				for i := 1; i < 32; i++ {
					warmRays += op.Update(c, l, Screen{}).Fresh
				}
				warm := time.Since(start)
				var frames [120]Stats
				var spans [120]time.Duration
				start = time.Now()
				for i := range frames {
					view, lamp := moved27(c, l, phase, i)
					at := time.Now()
					frames[i] = op.Update(view, lamp, Screen{})
					spans[i] = time.Since(at)
				}
				elapsed := time.Since(start)
				var check vec
				queries := 0
				start = time.Now()
				for range 16 {
					for _, p := range grid {
						if p.hit.Instance >= 0 {
							v, _ := op.Lookup(p.hit)
							check.AddAssign(v)
							queries++
						}
					}
				}
				query := time.Since(start)
				if phase == "relight" {
					_, lamp := moved27(c, l, phase, len(frames)-1)
					for k := range 4 {
						at := time.Now()
						op.Update(c, lamp, Screen{})
						t.Logf("STOP27,%s,%d,%d,%.7f", name, run+1, k+1, ms(time.Since(at)))
					}
				}
				prefix := fmt.Sprintf("%s,%s,%d", name, phase, run+1)
				t.Logf("DRIVER27,%s,%.8f,%.8f,%d,%d,%d,%d,%.9f,%.9f,%.7g", prefix, ms(cold), ms(warm), first.Fresh, warmRays, first.Bytes, after.TotalAlloc-before.TotalAlloc, ms(elapsed)/120, ms(query)*1e6/float64(queries), luminance(check))
				for i, r := range frames {
					t.Logf("FRAME27,%s,%d,%.9f,%d,%d,%d,%d,%d,%d,%d,%d,%d", prefix, i+1, ms(spans[i]), r.Fresh, r.Replayed, r.Direct, r.Discovery, r.LightDiscovery, r.Active, r.Edges, r.Bytes, r.Dropped)
				}
			}
		}
	}
}

type view27 struct {
	name               string
	eye, target, light vec
}

func views27(c Camera, l Light) []view27 {
	return []view27{
		{"gallery", c.Eye, c.Target, l.Position},
		{"side", vec{-3.2, 1.45, 3.1}, vec{.4, .7, -1.2}, vec{1.45, 1.8, .9}},
		{"high", vec{2.9, 2.8, 3.4}, vec{-.8, .15, -.65}, vec{-.3, 1.3, -2.2}},
		{"offaxis", vec{-1.35, .92, 3.75}, vec{.55, 1.1, -1.6}, vec{3.25, 2.1, -1.05}},
	}
}
