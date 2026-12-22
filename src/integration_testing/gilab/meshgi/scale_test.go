package meshgi

import (
	"math"
	"os"
	"testing"
	"time"

	"kaijuengine.com/matrix"
)

// A five-sided open room. Changing subdivisions does not change the
// material, normals, camera, physical size or the intended illumination.
func room(n int) *Mesh {
	m := &Mesh{Albedo: vec{.64, .57, .53}, Positions: make([]vec, 0, 5*(n+1)*(n+1)), Indices: make([]uint32, 0, 30*n*n)}
	panel := func(o, x, y vec) {
		start := len(m.Positions)
		for j := 0; j <= n; j++ {
			for i := 0; i <= n; i++ {
				m.Positions = append(m.Positions, o.Add(x.Scale(scalar(i)/scalar(n))).Add(y.Scale(scalar(j)/scalar(n))))
				if i < n && j < n {
					a := uint32(start + j*(n+1) + i)
					b := a + uint32(n+1)
					m.Indices = append(m.Indices, a, a+1, b, b, a+1, b+1)
				}
			}
		}
	}
	x, y, z := vec{6, 0, 0}, vec{0, 3, 0}, vec{0, 0, 4}
	o := vec{-3, 0, -2}
	panel(o, x, y)
	panel(o, x, z)
	panel(o.Add(y), x, z)
	panel(o, y, z)
	panel(o.Add(x), y, z)
	return m
}
func placed(m *Mesh, x scalar) Instance {
	tr := matrix.Mat4Identity()
	tr.Translate(vec{x, 0, 0})
	return Instance{Mesh: m, Transform: tr}
}
func makeRooms(t *testing.T, n, count int) (*Scene, time.Duration) {
	t.Helper()
	m := room(n)
	items := make([]Instance, count)
	for i := range items {
		items[i] = placed(m, scalar(i)*10)
	}
	start := time.Now()
	scene, err := NewScene(items)
	if err != nil {
		t.Fatal(err)
	}
	return scene, time.Since(start)
}
func pose(i int) (Camera, Light) {
	x := scalar(i) * 10
	return Camera{Eye: vec{x, 1.45, 4.7}, Target: vec{x, 1.4, 0}, Up: vec{0, 1, 0}, FovY: 57, Aspect: 16. / 9}, Light{Position: vec{x + .35, 2.3, .65}, Power: vec{9, 8, 7}}
}
func requireScale(t *testing.T) {
	t.Helper()
	if os.Getenv("KAIJU_GI_MESH") != "1" {
		t.Skip("set KAIJU_GI_MESH=1 for mesh workloads")
	}
	t.Logf("WORKLOAD,persistent=%t", persistentRun())
	t.Logf("SOLVER,energy=%t", energyRun())
	t.Logf("DIFFERENTIAL,enabled=%t", differentialRun())
	t.Logf("SELECTIVE,enabled=%t", selectiveRun())
	t.Logf("INDEXED,enabled=%t", indexedRun())
}

// Keep the original fixtures, camera paths and request budgets identical.
// Neither the renderer nor the solver reads this environment switch.
func indexedRun() bool   { return os.Getenv("KAIJU_GI_INDEXED") == "1" }
func selectiveRun() bool { return !indexedRun() && os.Getenv("KAIJU_GI_SELECTIVE") == "1" }
func differentialRun() bool {
	return !indexedRun() && !selectiveRun() && os.Getenv("KAIJU_GI_DIFFERENTIAL") == "1"
}
func energyRun() bool {
	return !indexedRun() && !selectiveRun() && !differentialRun() && os.Getenv("KAIJU_GI_ENERGY") == "1"
}
func persistentRun() bool {
	return !indexedRun() && !selectiveRun() && !differentialRun() && !energyRun() && os.Getenv("KAIJU_GI_PERSISTENT") == "1"
}

func workloadConfig(cfg Config) Config {
	cfg.Persistent, cfg.Energy = persistentRun(), energyRun()
	cfg.Differential, cfg.Selective, cfg.Indexed = differentialRun(), selectiveRun(), indexedRun()
	return cfg
}

// E23 and later solvers store incident irradiance divided by pi until material evaluation.
// Always report outgoing indirect light for raw cache sample diagnostics.
func reflectedIndirect(s *Solver, p Sample) scalar {
	if s.cfg.Energy || s.cfg.Differential || s.cfg.Selective || s.cfg.Indexed {
		return luminance(p.Indirect.Multiply(p.Albedo))
	}
	return luminance(p.Indirect)
}

func ms(d time.Duration) float64 { return 1000 * d.Seconds() }
func record(t *testing.T, label string, scene *Scene, build time.Duration, j int, r Stats, delta scalar, misses int) {
	t.Helper()
	if r.Edges > r.Fresh+r.Replayed || r.FarEdges > r.Edges || r.Active > r.Resident || r.Resident > cells*r.Pages {
		t.Fatal("inconsistent sparse counters", r)
	}
	t.Logf("SCALE,%s,%d,%d,%d,%.5f,%d,%d,%d,%d,%d,%d,%d,%d,%d,%d,%d,%d,%d,%d,%d,%d,%d,%.9f,%d,%.6f,%.6f,%.6f,%.6f",
		label, scene.Triangles, len(scene.Instances), scene.Bytes, ms(build), j, r.Bytes, r.Pages, r.Resident, r.Active, r.Parents, r.Edges, r.FarEdges, r.Fresh, r.Replayed, r.Direct, r.Discovery, r.Visible, r.Misses, r.Dropped, r.Evicted, r.Invalidated, delta, misses, ms(r.DiscoverTime), ms(r.TraceTime), ms(r.LightingTime), ms(r.Total))
	t.Logf("DISCOVER,%s,%d,%d,%d,%d", label, scene.Triangles, len(scene.Instances), j, r.LightDiscovery)
	if indexedRun() {
		t.Logf("TRANSFER26,%s,%d,%d,%d,%d,%d,%d,%d,%d,%d,%d,%d,%d,%d,%d,%d,%d,%d,%d,%d,%d", label, scene.Triangles, len(scene.Instances), j,
			r.TransferEdges, r.ChangedSources, r.Corrected, r.TransferRegions, r.Rebuilt, r.Unmapped, r.TransferDropped,
			r.RetainedLinks, r.InvalidatedLinks, r.Pruned, r.ScannedLinks, r.AffectedJobs,
			r.RayChecks, r.RaySlots, r.CameraChecks, r.IndexBytes, r.IndexFallbacks)
	} else if selectiveRun() {
		t.Logf("SLOTS25,%s,%d,%d,%d,%d,%d,%d", label, scene.Triangles, len(scene.Instances), j, r.RayChecks, r.RaySlots, r.CameraChecks)
		t.Logf("TRANSFER25,%s,%d,%d,%d,%d,%d,%d,%d,%d,%d,%d,%d,%d,%d,%d,%d", label, scene.Triangles, len(scene.Instances), j,
			r.TransferEdges, r.ChangedSources, r.Corrected, r.TransferRegions, r.Rebuilt, r.Unmapped, r.TransferDropped,
			r.RetainedLinks, r.InvalidatedLinks, r.Pruned, r.ScannedLinks, r.AffectedJobs)
	} else if differentialRun() {
		t.Logf("TRANSFER24,%s,%d,%d,%d,%d,%d,%d,%d,%d,%d,%d", label, scene.Triangles, len(scene.Instances), j,
			r.TransferEdges, r.ChangedSources, r.Corrected, r.TransferRegions, r.Rebuilt, r.Unmapped, r.TransferDropped)
	}
}
func difference(a, b vec) scalar {
	d := a.Subtract(b)
	return (matrix.Abs(d[0]) + matrix.Abs(d[1]) + matrix.Abs(d[2])) / 3
}
func TestMeshScale(t *testing.T) {
	requireScale(t)
	const probes = 120
	var base [161][probes]vec
	var bytes int
	for _, run := range [][2]int{{10, 1}, {32, 1}, {100, 1}, {317, 1}, {10, 16}, {10, 256}, {10, 1024}} {
		scene, build := makeRooms(t, run[0], run[1])
		s := NewSolver(scene, workloadConfig(Config{Spacing: .2, Pages: 512}))
		c, l := pose(0)
		for j := range len(base) {
			label := "cold"
			if j > 0 {
				label = "steady"
			}
			if j > 64 {
				label = "motion"
				l.Position[0] = 1.6 * matrix.Sin(scalar(j-64)*math.Pi/48)
			}
			r := s.Update(c, l)
			if bytes == 0 {
				bytes = r.Bytes
			}
			// Report persistent coverage failures in scaling22.py so
			// a miss in one fixture cannot hide subsequent workloads.
			if r.Bytes != bytes || r.Pages > 512 || (s.graph == nil && r.Misses > 0) {
				t.Fatal("cache or camera coverage changed", r)
			}
			var d scalar
			misses := 0
			for i := range probes {
				x := scalar(i%12)*.41 - 2.25
				y := scalar(i/12%5)*.54 + .36
				h := Hit{Position: vec{x, y, -2}, Normal: vec{0, 0, 1}, Albedo: scene.Instances[0].Mesh.Albedo}
				if i >= probes/2 {
					h = Hit{Position: vec{x, 0, y - 1.4}, Normal: vec{0, 1, 0}, Albedo: scene.Instances[0].Mesh.Albedo}
				}
				v, ok := s.Lookup(h)
				if !ok {
					misses++
				}
				if run == [2]int{10, 1} {
					base[j][i] = v
				}
				d += difference(v, base[j][i])
			}
			record(t, label, scene, build, j, r, d/probes, misses)
		}
	}
}
func TestMeshStreaming(t *testing.T) {
	requireScale(t)
	scene, build := makeRooms(t, 10, 64)
	for _, pages := range []int{64, 160, 512} {
		s := NewSolver(scene, workloadConfig(Config{Spacing: .2, Pages: pages}))
		evicted := 0
		for j := range 256 {
			i := j / 2
			if i >= 64 {
				i = 127 - i
			}
			c, l := pose(i)
			r := s.Update(c, l)
			evicted += r.Evicted
			if r.Pages > pages {
				t.Fatal("page budget exceeded")
			}
			label := "stream"
			if pages == 64 {
				label = "pressure"
			} else if pages == 512 {
				label = "stream512"
				if s.graph == nil && r.Misses > 0 {
					t.Fatal("lost visible room under full budget", j, r)
				}
			}
			// Verify a sparse set of world-space probes independently
			// from the discovery rays, including the return after cuts.
			var missing int
			var signal scalar
			for p := range 60 {
				h := wallHit(p)
				h.Instance = i
				h.Position[0] += scalar(10 * i)
				v, ok := s.Lookup(h)
				if !ok {
					missing++
				}
				signal += luminance(v)
			}
			t.Logf("STREAMWALL,%s,%d,%d,%.9f", label, j, missing, signal/60)
			record(t, label, scene, build, j, r, 0, 0)
		}
		if evicted == 0 {
			t.Fatal("test never turned over pages")
		}
	}
}

// Separate triangle count from visible surface area. All 64 rooms stay
// resident in the geometry structure. Only a single light moves, inside
// the first room. Zoom out to cover successively larger parts of the grid.
func roomGrid(t *testing.T) (*Scene, time.Duration) {
	t.Helper()
	mesh := room(10)
	items := make([]Instance, 64)
	for i := range items {
		items[i] = placed(mesh, scalar(i%8)*6.25)
		items[i].Transform.Translate(vec{0, scalar(i/8) * 3.25, 0})
	}
	start := time.Now()
	scene, err := NewScene(items)
	if err != nil {
		t.Fatal(err)
	}
	return scene, time.Since(start)
}

func TestMeshVisibleArea(t *testing.T) {
	requireScale(t)
	scene, build := roomGrid(t)
	var baseline [64][60]vec
	for _, run := range []struct {
		k       int
		label   string
		spacing scalar
	}{
		{1, "area1", .2}, {2, "area4", .2}, {4, "area16", .2}, {8, "area64", .2},
		{2, "coarse4", .4}, {4, "coarse16", .8}, {8, "coarse64", 1.6},
		{8, "large64", 1.6},
	} {
		k := run.k
		pages := 512
		if run.label == "large64" {
			pages = 1536
		}
		s := NewSolver(scene, workloadConfig(Config{Pages: pages, Spacing: run.spacing}))
		c, l := pose(0)
		c.Target = vec{scalar(k-1) * 3.125, 1.5 + scalar(k-1)*1.625, 0}
		// A narrow field of view keeps the outer rays in the gap
		// between neighboring rooms through the full four metre depth.
		c.Eye = c.Target.Add(vec{0, 0, 2 + scalar(k)*160})
		c.Aspect = 6.25 / 3.25
		c.FovY = 2 * matrix.Atan2(scalar(1.625), scalar(160)) * 180 / math.Pi
		// Independently verify framing even if the solver samples only
		// part of its discovery grid on a given update.
		witness := NewSolver(scene, Config{Pages: 1})
		witness.discover(c)
		for range 32 {
			s.Update(c, l)
		}
		for j := range 64 {
			l.Position[0] = 1.6 * matrix.Sin(scalar(j+1)*math.Pi/32)
			r := s.Update(c, l)
			observed := [64]bool{}
			for _, h := range witness.view {
				if h.Instance >= 0 {
					observed[h.Instance] = true
				}
			}
			seen := 0
			for _, v := range observed {
				if v {
					seen++
				}
			}
			if seen != k*k {
				t.Fatalf("camera framed %d rooms, expected %d", seen, k*k)
			}
			// Compare the same lit wall at every zoom. A missing point
			// contributes zero radiance and counts as a failed lookup.
			var delta, signal, base scalar
			missing := 0
			for i := range 60 {
				h := wallHit(i)
				v, ok := s.Lookup(h)
				if (j+1)%8 == 0 {
					t.Logf("WALLPROBE,%s,%d,%d,%t,%.9f,%.9f,%.9f", run.label, j, i, ok, v[0], v[1], v[2])
				}
				if !ok {
					missing++
				}
				if k == 1 {
					baseline[j][i] = v
				}
				delta += difference(v, baseline[j][i])
				signal += luminance(v)
				base += luminance(baseline[j][i])
			}
			t.Logf("WALL,%s,%d,%.9f,%.9f", run.label, j, signal/60, base/60)
			record(t, run.label, scene, build, j, r, delta/60, missing)
		}
	}
}
func TestPageIdentity(t *testing.T) {
	s := NewSolver(nil, Config{Pages: 1, Width: 1, Height: 1})
	s.frame = 1
	h := Hit{Position: vec{-.31, 0, -.84}, Normal: vec{0, 1, 0}, Instance: 70000}
	id := s.request(h, true)
	s.tiles[id].touched = 1
	s.tiles[id].age = 2
	s.tiles[id].Indirect = vec{.5, 0, 0}
	l := link{slot: int32(id), generation: s.pages[0].generation}
	if _, ok := s.Lookup(h); !ok {
		t.Fatal("missing own sample")
	}
	other := h
	other.Instance -= 65536
	if _, ok := s.Lookup(other); ok {
		t.Fatal("instance alias")
	}
	back := h
	back.Normal[1] = -1
	if _, ok := s.Lookup(back); ok {
		t.Fatal("opposite side leak")
	}
	s.frame++
	if s.request(other, true) < 0 || s.valid(l) || s.tiles[id].Indirect != (vec{}) {
		t.Fatal("stale link survived eviction")
	}
}
func TestSparseParents(t *testing.T) {
	s := NewSolver(nil, Config{Pages: 512, Width: 1, Height: 1})
	for i := range 512 {
		k := address{instance: int32(i)}
		if s.parent(k) != i || s.parent(k) != i {
			t.Fatal("parent collision", i)
		}
	}
}
func TestStreamingWork(t *testing.T) {
	scene, _ := makeRooms(t, 2, 8)
	s := NewSolver(scene, Config{Spacing: .4, Pages: 32, Width: 32, Height: 18})
	for j := range 16 {
		c, l := pose(j / 2)
		r := s.Update(c, l)
		if r.Pages > 32 || r.Active == 0 || r.Fresh+r.Replayed != r.Active*4 || (r.Discovery > 0) != (j%2 == 0) {
			t.Fatal(j, r)
		}
		for _, id := range s.active {
			v := s.tiles[id].Indirect
			for _, x := range v {
				if !(x >= 0 && x < 100) {
					t.Fatal("non-finite sample", v)
				}
			}
		}
	}
}
