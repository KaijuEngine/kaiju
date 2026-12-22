package meshgi

import (
	"math/rand/v2"
	"os"
	"testing"

	"kaijuengine.com/matrix"
)

const deltaProbeCount = 60

type deltaWall [deltaProbeCount]vec

// A power change can affect every channel independently. Start in darkness
// so no visible channel can be used as a divisor. Both caches trace the
// same paths and see the same motion, including a jump during blackout.
func TestDifferentialChannelLinearity(t *testing.T) {
	checkChannelLinearity(t, Config{Differential: true})
}

func TestSelectiveChannelLinearity(t *testing.T) {
	checkChannelLinearity(t, Config{Selective: true})
}

func checkChannelLinearity(t *testing.T, cfg Config) {
	scene, _ := makeRooms(t, 1, 1)
	c, l := pose(0)
	cfg.Pages, cfg.Width, cfg.Height, cfg.Spacing = 96, 24, 14, .35
	reference, candidate := NewSolver(scene, cfg), NewSolver(scene, cfg)
	l.Power = vec{1, 1, 1}
	for step, power := range []vec{{}, {1, 0, 0}, {0, 2, .5}, {}, {3, 2, 1}} {
		if step == 3 {
			l.Position[0] -= 1.5
		}
		testLight := l
		testLight.Power = power
		reference.Update(c, l)
		candidate.Update(c, testLight)
		lit := 0
		for i := range deltaProbeCount {
			hit := wallHit(i)
			unit, covered := reference.Lookup(hit)
			got, ok := candidate.Lookup(hit)
			want := unit.Multiply(power)
			if ok != covered || !(difference(want, got) < 1e-6) {
				t.Fatalf("step %d probe %d power %v got %v want %v", step, i, power, got, want)
			}
			if covered && luminance(unit) > 0 {
				lit++
			}
		}
		if step > 0 && lit == 0 {
			t.Fatal("reference never lit", step)
		}
	}
}

// Each launched hemisphere direction supplies at most one link. Check
// both the learned transport mass and the reverse index, including source
// changes in a room with no path to the camera.
func TestDifferentialIsolatedTransfer(t *testing.T) {
	m := room(1)
	start := uint32(len(m.Positions))
	m.Positions = append(m.Positions, vec{-3, 0, 2}, vec{3, 0, 2}, vec{3, 3, 2}, vec{-3, 3, 2})
	m.Indices = append(m.Indices, start, start+1, start+2, start, start+2, start+3)
	scene, err := NewScene([]Instance{placed(m, 0), placed(m, 6.2)})
	if err != nil {
		t.Fatal(err)
	}
	c, l := pose(0)
	c.Eye[2] = 1.8
	l.Position[0] += 6.2
	s := NewSolver(scene, Config{Differential: true, Pages: 200, Width: 32, Height: 18, Spacing: .32})
	for range 12 {
		s.Update(c, l)
	}
	d := s.graph.delta
	launches := 0
	for _, b := range d.bins {
		launches += b.launches
	}
	l.Position[0] -= 1.5
	r := s.UpdateBudget(c, l, Budget{Total: 1024})
	if r.Fresh != 0 || r.Replayed != 1024 || r.TransferEdges == 0 {
		t.Fatal("no pure replay event", r)
	}
	visible := s.Samples(nil)
	if len(visible) == 0 {
		t.Fatal("camera did not observe the dark room")
	}
	for _, p := range visible {
		if p.Instance != 0 || p.Indirect != (vec{}) {
			t.Fatal("transfer through a sealed wall", p)
		}
	}
	mass := make([]vec, len(d.bins))
	seen := make([]bool, len(d.links))
	for i, b := range d.bins {
		launches -= b.launches
		for j := b.first; j != 0; j = d.links[j-1].next {
			link := d.links[j-1]
			if seen[j-1] || int(link.source) != i {
				t.Fatal("incorrect reverse index", i, j)
			}
			seen[j-1] = true
			if d.bins[link.receiver].key.instance != b.key.instance {
				t.Fatal("cross-room link", link)
			}
			mass[link.receiver].AddAssign(link.sum)
		}
	}
	if launches != 0 {
		t.Fatal("replay changed transfer normalization", launches)
	}
	for j, ok := range seen {
		if !ok {
			t.Fatal("unreachable link", j)
		}
	}
	for i, weight := range mass {
		for _, v := range weight {
			if !(v >= 0 && v <= scalar(d.bins[i].launches)) {
				t.Fatal("invalid transfer mass", i, weight, d.bins[i].launches)
			}
		}
	}
}

// Reference an absorbing shutter with actual black triangles. Independent
// paths can hit the panel before reaching a donor or on the shadow segment.
// These reference scenes never use the cached Screen visibility decisions.
func deltaReference(t *testing.T, l Light, panel Screen) deltaWall {
	t.Helper()
	items := []Instance{placed(room(1), 0)}
	if panel.Width > 0 {
		if panel.Axis != 2 {
			t.Fatal("expected a vertical panel")
		}
		x, y, z := panel.Width*.5, panel.Low, panel.Plane
		m := &Mesh{
			Positions: []vec{{-x, y, z}, {x, y, z}, {x, panel.High, z}, {-x, panel.High, z}},
			Indices:   []uint32{0, 1, 2, 0, 2, 3},
		}
		items = append(items, placed(m, panel.X))
	}
	world, err := NewScene(items)
	if err != nil {
		t.Fatal(err)
	}
	ref, signal, noise := wallReference(t, world, l)
	t.Logf("STEPREF,%g,%g,%g,%.9f,%.9f", l.Position[0], panel.Width, panel.X, signal, noise)
	return ref
}

func wallReference(t *testing.T, world *Scene, l Light) (deltaWall, scalar, scalar) {
	t.Helper()
	s := NewSolver(world, Config{Pages: 1})
	// Common random numbers across poses. Probe the same physical wall
	// behind the panel even when the eye cannot see it.
	var halves [deltaProbeCount][2]vec
	parallel(deltaProbeCount*2, func(i int) {
		h := wallHit(i / 2)
		rng := rand.New(rand.NewPCG(uint64(i), 24))
		var sum vec
		for range 1024 {
			sum.AddAssign(walk(s, h, l, rng))
		}
		halves[i/2][i%2] = sum.Scale(1. / 1024)
	})
	var ref deltaWall
	var signal, noise scalar
	for i, p := range halves {
		ref[i] = p[0].Add(p[1]).Scale(.5)
		noise += difference(p[0], p[1]) * .5
		signal += luminance(ref[i])
	}
	if !(signal > 0) {
		t.Fatal("unlit reference")
	}
	return ref, signal / deltaProbeCount, noise / deltaProbeCount
}

type deltaPhase struct {
	name      string
	frames    int
	lamp      Light
	panel     Screen
	reference deltaWall
}

func deltaSequence(t *testing.T, l Light) []deltaPhase {
	t.Helper()
	a := deltaReference(t, l, Screen{})
	jump := l
	jump.Position = vec{-1.8, 1.05, -.65}
	dim, off := l, l
	dim.Power = l.Power.Scale(.25)
	off.Power = vec{}
	quarter := a
	for i := range quarter {
		quarter[i].ScaleAssign(.25)
	}
	phases := []deltaPhase{
		{"static", 96, l, Screen{}, a},
		{"dim", 32, dim, Screen{}, quarter},
		{"restore", 32, l, Screen{}, a},
		{"off", 16, off, Screen{}, deltaWall{}},
		{"on", 64, l, Screen{}, a},
		{"jump", 32, jump, Screen{}, deltaReference(t, jump, Screen{})},
		{"return", 32, l, Screen{}, a},
	}
	// Move the absorbing shutter into the light path, hold, then remove it.
	for i := range 12 {
		panel := Screen{Axis: 2, Plane: -.5, X: scalar(i-11) * .25, Width: 1.65, Low: .05, High: 2.9}
		phases = append(phases, deltaPhase{"sweep", 1, l, panel, deltaReference(t, l, panel)})
	}
	last := phases[len(phases)-1]
	last.name, last.frames = "blocked", 32
	return append(phases, last, deltaPhase{"clear", 64, l, Screen{}, a})
}

func warmDeltaAudit(t *testing.T, scene *Scene, c Camera, l Light, id, phase string, fresh int) (*Solver, deltaWall) {
	t.Helper()
	var previous deltaWall
	s := NewSolver(scene, Config{
		Spacing: .2, Pages: 512, Energy: id == "e23", Differential: id == "e24" || id == "bypass",
		Selective: id == "e25", Indexed: id == "e26",
		DisableDifferentialCorrection: id == "bypass",
	})
	var warm Stats
	var target scalar
	for j := range 96 {
		r := s.Update(c, l)
		warm.Fresh += r.Fresh
		warm.Replayed += r.Replayed
		warm.Direct += r.Direct
		warm.Discovery += r.Discovery
		warm.LightDiscovery += r.LightDiscovery
		warm.Total += r.Total
		if j >= 80 {
			for i := range previous {
				previous[i], _ = s.Lookup(wallHit(i))
				target += luminance(previous[i]) / (16 * deltaProbeCount)
			}
		}
	}
	t.Logf("STEPWARM,%s,%s,%d,%d,%d,%d,%d,%d,%.6f,%.9f", id, phase, fresh, warm.Fresh, warm.Replayed, warm.Direct, warm.Discovery, warm.LightDiscovery, warm.Total.Seconds()*1000, target)
	if !(target > 0) {
		t.Fatal("empty warm-up signal", id, phase)
	}
	return s, previous
}

func logDeltaStep(t *testing.T, s *Solver, id string, p deltaPhase, step int, r Stats, previous *deltaWall) {
	t.Helper()
	var ref, estimate, mae, change scalar
	missed := 0
	for i, old := range previous {
		actual, ok := s.Lookup(wallHit(i))
		if !ok {
			missed++
			actual = vec{}
		}
		for _, v := range actual {
			if !(v >= 0 && v < matrix.FloatMax) {
				t.Fatalf("%s %s %d invalid light %v", id, p.name, step, actual)
			}
		}
		ref += luminance(p.reference[i])
		estimate += luminance(actual)
		mae += difference(actual, p.reference[i])
		change += difference(actual, old)
		previous[i] = actual
	}
	if p.name == "off" && estimate != 0 {
		t.Fatalf("%s retained %.9f light with source off on update %d", id, estimate, step)
	}
	work := r.Fresh + r.Replayed + r.Direct + r.Discovery + r.LightDiscovery
	t.Logf("STEP24,%s,%s,%d,%d,%d,%d,%d,%d,%d,%d,%d,%d,%d,%d,%d,%d,%d,%d,%.9f,%.9f,%.9f,%.9f,%.6f",
		id, p.name, step, r.Fresh, r.Replayed, r.Direct, r.Discovery, r.LightDiscovery, work,
		r.Edges, r.TransferEdges, r.ChangedSources, r.Corrected, r.TransferRegions, r.Rebuilt, r.Bytes, r.Invalidated, missed,
		ref/deltaProbeCount, estimate/deltaProbeCount, mae/deltaProbeCount, change/deltaProbeCount, r.Total.Seconds()*1000)
}

// TestMeshDifferentialAudit separates signed correction from scheduling
// with a no-correction control. The first mode holds the hemisphere budget
// fixed. Replay-only removes fresh-sample noise to expose drift in the
// transport state. Each experiment restarts with 96 ordinary updates,
// preventing blackout lag from contaminating jump or shutter results.
// Direct evaluations can stop before a shadow query. Work counts sample
// operations, with regional edge visits logged separately.
func TestMeshDifferentialAudit(t *testing.T) {
	if os.Getenv("KAIJU_GI_AUDIT") != "1" {
		t.Skip("set KAIJU_GI_AUDIT=1 for the differential audit")
	}
	scene, _ := makeRooms(t, 1, 1)
	c, l := pose(0)
	phases := deltaSequence(t, l)
	modes := []string{"e23", "bypass", "e24"}
	if os.Getenv("KAIJU_GI_SELECTIVE") == "1" || indexedRun() {
		modes = append(modes, "e25")
	}
	if indexedRun() {
		modes = append(modes, "e26")
	}
	for _, fresh := range []int{256, 0} {
		for _, id := range modes {
			var s *Solver
			var previous deltaWall
			b := Budget{Total: 2048, Fresh: fresh}
			var phase string
			var step int
			for _, p := range phases {
				if p.name != phase {
					phase, step = p.name, 0
					switch phase {
					case "static", "dim", "off", "jump", "sweep":
						s, previous = warmDeltaAudit(t, scene, c, l, id, phase, fresh)
					}
				}
				s.Screen = p.panel
				for range p.frames {
					step++
					r := s.UpdateBudget(c, p.lamp, b)
					if r.Fresh != fresh || r.Fresh+r.Replayed != b.Total {
						t.Fatalf("%s %s %d budget %+v vs fresh %d replay %d", id, p.name, step, b, r.Fresh, r.Replayed)
					}
					logDeltaStep(t, s, id, p, step, r, &previous)
				}
			}
		}
	}
}
