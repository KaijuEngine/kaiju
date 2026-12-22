package meshgi

import (
	"os"
	"slices"
	"testing"
	"time"

	"kaijuengine.com/matrix"
)

// The same world placements are used for untimed parity checks and timing.
// The large diagonal reflector spans the room in all axes. Its AABB
// deliberately leaves little opportunity for a spatial index to prune.
type indexedFixture struct {
	scene    *Scene
	camera   Camera
	light    Light
	config   Config
	mover    int
	original matrix.Mat4
	span     scalar
}

func indexedWorkload(t testing.TB, name string) indexedFixture {
	t.Helper()
	var f indexedFixture
	var err error
	if name == "sentry" {
		f.scene, f.camera, f.light, f.config, err = Demo(benchmarkGallery())
		if err != nil {
			t.Fatal(err)
		}
		f.mover = -1
		for i, p := range f.scene.Instances {
			if p.Mesh.Name == "Sentry" {
				f.mover = i
				break
			}
		}
		if f.mover < 0 {
			t.Fatal("missing Sentry")
		}
		f.span = -2.5
	} else {
		p := auditPanel()
		switch name {
		case "local":
			p.Positions = []vec{{-.1, .95, -.4}, {.1, .95, -.4}, {.1, 1.2, -.4}, {-.1, 1.2, -.4}}
			f.span = .25
		case "wide":
			p.Positions = []vec{{-3, 0, -2}, {3, 0, 2}, {3, 3, 2}, {-3, 3, -2}}
			f.span = .25
		default:
			t.Fatal("unknown indexed fixture", name)
		}
		f.camera, f.light = pose(0)
		f.config = Config{Spacing: .2, Pages: 512}
		f.mover = 1
		f.scene, err = NewScene([]Instance{placed(room(1), 0), placed(p, -.125)})
		if err != nil {
			t.Fatal(err)
		}
	}
	f.original = f.scene.Instances[f.mover].Transform
	return f
}

func (f indexedFixture) move(step int) error {
	x := step % 128
	tr := f.original
	tr.Translate(vec{f.span * scalar(min(x, 128-x)) / 64, 0, 0})
	return f.scene.SetTransform(f.mover, tr)
}

func (f indexedFixture) solver(indexed bool) *Solver {
	cfg := f.config
	cfg.Indexed = indexed
	cfg.Selective = !indexed
	return NewSolver(f.scene, cfg)
}

// Verify the full discovery image and every active cache ring, even for
// origins that are invisible to the wall probe grid. A reduced number of
// discovery queries is intentional. It must not change the result.
func checkIndexedState(t *testing.T, a, b *Solver, phase string, step int) {
	t.Helper()
	for i, h := range a.view {
		if h != b.view[i] {
			t.Fatalf("%s/%d camera ray %d differs: %+v vs %+v", phase, step, i, h, b.view[i])
		}
	}
	if !slices.Equal(a.graph.jobs, b.graph.jobs) {
		t.Fatalf("%s/%d active slots differ", phase, step)
	}
	for _, id := range a.graph.jobs {
		p, q := &a.graph.nodes[id], &b.graph.nodes[id]
		if p.seq != q.seq || p.rays != q.rays || p.Sample != q.Sample || p.history != q.history {
			t.Fatalf("%s/%d cell %d rays %v vs %v, sample %+v vs %+v", phase, step, id, p.rays, q.rays, p.Sample, q.Sample)
		}
	}
	ar, br := a.stats, b.stats
	if ar.Invalidated != br.Invalidated || ar.Fresh != br.Fresh || ar.Replayed != br.Replayed || ar.LightDiscovery != br.LightDiscovery || ar.RaySlots != br.RaySlots || ar.RayChecks != ar.RaySlots || br.RayChecks > br.RaySlots {
		t.Fatalf("%s/%d work differs: %+v vs %+v", phase, step, ar, br)
	}
}

func logIndexed(t *testing.T, mode, phase string, step int, r Stats) {
	t.Helper()
	t.Logf("INDEX26,%s,%s,%d,%d,%d,%d,%d,%d,%d,%d,%d,%d,%d,%d,%d,%d,%d,%.6f,%.6f,%.6f,%.6f",
		mode, phase, step, r.RaySlots, r.RayChecks, r.CameraChecks, r.IndexBytes, r.IndexFallbacks, r.Bytes, r.Invalidated, r.Fresh, r.Replayed, r.Direct, r.Discovery, r.LightDiscovery, r.RetainedLinks, r.InvalidatedLinks,
		ms(r.DiscoverTime), ms(r.TraceTime), ms(r.LightingTime), ms(r.Total))
}

func TestMeshIndexedAudit(t *testing.T) {
	if os.Getenv("KAIJU_GI_AUDIT") != "1" || !indexedRun() {
		t.Skip("set KAIJU_GI_AUDIT=1 and KAIJU_GI_INDEXED=1")
	}
	for _, name := range []string{"sentry", "local", "wide"} {
		f := indexedWorkload(t, name)
		a, b := f.solver(false), f.solver(true)
		for range 64 {
			a.Update(f.camera, f.light)
			b.Update(f.camera, f.light)
		}
		for i := range 64 {
			if err := f.move(i + 1); err != nil {
				t.Fatal(err)
			}
			ar, br := a.Update(f.camera, f.light), b.Update(f.camera, f.light)
			logIndexed(t, "e25", name, i, ar)
			logIndexed(t, "e26", name, i, br)
			checkIndexedState(t, a, b, name, i)
		}
	}
}

// A spatial rejection is legal only when E25's padded infinite ray misses.
// Exercise all octants, parallel axes, diagonal ties, zero-thickness bounds
// and repeated writes to the same sixteen slots before testing real samples.
func TestIndexedPacketConservative(t *testing.T) {
	var p rayPacket
	var directions [window]vec
	for round := range 64 {
		o := vec{-.25, 1.125, 8.5}
		for j := range directions {
			k := (round*window + j) % 26
			if k >= 13 {
				k++ // omit the zero vector
			}
			d := vec{scalar(k%3) - 1, scalar(k/3%3) - 1, scalar(k/9) - 1}
			if round >= 4 {
				d = direction(d.Normal(), uint32(round), uint32(j))
			}
			p.record(j, d.Scale(-1))
			p.record(j, d)
			directions[j] = d
		}
		var rejected int
		for _, d := range directions {
			for _, w := range []scalar{0, offset * .5, offset, .25} {
				end := o.Add(d.Scale(3))
				lo := end.Add(vec{w, -w, 0})
				hi := end.Add(vec{w, w, w})
				set := p.candidates(o, lo, hi)
				for j, v := range directions {
					if set&(1<<j) == 0 {
						rejected++
						if overlaps(o, link{slot: -1, point: v}, lo, hi) {
							t.Fatalf("round %d rejected slot %d ray %v into %v..%v", round, j, v, lo, hi)
						}
					}
				}
			}
		}
		if rejected == 0 {
			t.Fatalf("round %d accepted every direction", round)
		}
	}
}

// Changing a camera partway through staggered discovery invalidates the
// previous camera rays. Reprojecting only the object is insufficient.
func TestIndexedCameraAndMotion(t *testing.T) {
	f := indexedWorkload(t, "local")
	f.config.Width, f.config.Height = 33, 17
	f.config.Pages = 72
	a, b := f.solver(false), f.solver(true)
	c := f.camera
	for i := range 32 {
		switch i {
		case 8, 9, 10:
			c.Eye[0] += .02
		case 12:
			// Leave the staggered point source only partially updated.
			f.light.Position[0] += .05
		case 14:
			c.Right = vec{1, 0, 0}
			c.CenterX = .36
			c.CenterY = .47
		case 19:
			c = f.camera
		case 23:
			c.Eye[2] = -.1
		case 26:
			c = f.camera
		}
		if i >= 6 && i != 8 && i != 9 && i != 12 && i != 14 {
			x := scalar(i%5)*.5 - 1
			if i == 29 {
				moveAuditPanel(t, f.scene, 1, 2)
			}
			moveAuditPanel(t, f.scene, 1, x)
		}
		ar, br := a.Update(c, f.light), b.Update(c, f.light)
		checkIndexedState(t, a, b, "camera", i)
		switch i {
		case 6:
			if br.CameraChecks >= ar.CameraChecks || br.RayChecks >= ar.RaySlots {
				t.Fatalf("no camera or packet pruning on local edit: %+v", br)
			}
		case 13:
			if ar.Direct != br.Direct {
				t.Fatalf("reused incomplete direct lighting: %d vs %d", ar.Direct, br.Direct)
			}
		case 15, 24, 29:
			if br.IndexFallbacks == 0 || br.CameraChecks != len(b.view) {
				t.Fatalf("frame %d expected full visibility fallback: %+v", i, br)
			}
		}
	}
}

// Timings include scene placement, all incremental index maintenance and
// transport. Construction and 64 warm-up frames are reported separately.
func BenchmarkIndexedRefit(b *testing.B) {
	for _, name := range []string{"sentry", "local", "wide"} {
		for _, mode := range []string{"e25", "e26"} {
			b.Run(name+"/"+mode, func(b *testing.B) {
				f := indexedWorkload(b, name)
				start := time.Now()
				s := f.solver(mode == "e26")
				initTime := time.Since(start)
				start = time.Now()
				for range 64 {
					s.Update(f.camera, f.light)
				}
				warm := time.Since(start)
				var prepare, trace, gather time.Duration
				var slots, checks, camera, fallback, invalid, fresh, replay, direct, idxBytes, totalBytes, edges, kept, removed, n int
				b.ReportAllocs()
				for b.Loop() {
					n++
					if err := f.move(n); err != nil {
						b.Fatal(err)
					}
					r := s.Update(f.camera, f.light)
					prepare += r.DiscoverTime
					trace += r.TraceTime
					gather += r.LightingTime
					slots += r.RaySlots
					checks += r.RayChecks
					camera += r.CameraChecks
					fallback += r.IndexFallbacks
					invalid += r.Invalidated
					fresh += r.Fresh
					replay += r.Replayed
					direct += r.Direct
					edges += r.TransferEdges
					kept += r.RetainedLinks
					removed += r.InvalidatedLinks
					idxBytes = max(idxBytes, r.IndexBytes)
					totalBytes = max(totalBytes, r.Bytes)
				}
				count := float64(n)
				b.ReportMetric(ms(initTime), "init-ms")
				b.ReportMetric(ms(warm), "warm-ms")
				b.ReportMetric(float64(prepare.Microseconds())/count, "prepare-us/op")
				b.ReportMetric(float64(trace.Microseconds())/count, "trace-us/op")
				b.ReportMetric(float64(gather.Microseconds())/count, "gather-us/op")
				b.ReportMetric(float64(idxBytes), "index-B")
				b.ReportMetric(float64(totalBytes), "lighting-B")
				b.ReportMetric(float64(slots)/count, "slots/op")
				b.ReportMetric(float64(checks)/count, "checks/op")
				b.ReportMetric(float64(camera)/count, "camera/op")
				b.ReportMetric(float64(fallback)/count, "fallback/op")
				b.ReportMetric(float64(invalid)/count, "invalid/op")
				b.ReportMetric(float64(fresh)/count, "fresh/op")
				b.ReportMetric(float64(replay)/count, "replay/op")
				b.ReportMetric(float64(direct)/count, "direct/op")
				b.ReportMetric(float64(edges)/count, "edges/op")
				b.ReportMetric(100*float64(kept)/float64(max(1, kept+removed)), "retained-%")
			})
		}
	}
}

// Rotate alternating instances under a non-axis-aligned view. The fixed
// camera sees both vacated and newly covered pixels. A changed shutter
// or area source must still refresh direct lighting away from the edit.
func TestIndexedAlternatingInstances(t *testing.T) {
	scene, err := NewScene([]Instance{placed(room(1), 0), placed(auditPanel(), -.8), placed(auditPanel(), .8)})
	if err != nil {
		t.Fatal(err)
	}
	c, light := pose(0)
	c.Eye[0], c.Aspect = .43, 0
	f := indexedFixture{scene: scene, config: Config{Width: 49, Height: 31, Pages: 128, Spacing: .18}}
	a, b := f.solver(false), f.solver(true)
	point := light
	for i := range 52 {
		if i >= 12 {
			m := matrix.Mat4Identity()
			m.RotateY(scalar(i) * .28)
			m.Translate(vec{scalar(i%7)*.5 - 1.5, 0, scalar(i%3) * .35})
			if err := scene.SetTransform(1+i%2, m); err != nil {
				t.Fatal(err)
			}
		}
		switch i {
		case 20:
			a.Screen = Screen{Axis: 2, Plane: .3, Width: .8, Low: .2, High: 2}
			b.Screen = a.Screen
		case 26:
			a.Screen, b.Screen = Screen{}, Screen{}
		case 30:
			light.U, light.V, light.Normal = vec{.6, 0, 0}, vec{0, 0, .6}, vec{0, -1, 0}
		case 42:
			light = point
		}
		ar, br := a.Update(c, light), b.Update(c, light)
		checkIndexedState(t, a, b, "alternating", i)
		if (i == 20 || i == 26 || i >= 30 && i <= 42) && ar.Direct != br.Direct {
			t.Fatalf("frame %d reused a changing shadow sample", i)
		}
	}
}
