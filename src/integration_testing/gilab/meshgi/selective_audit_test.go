package meshgi

import (
	"os"
	"testing"

	"kaijuengine.com/matrix"
)

func auditPanel() *Mesh {
	return &Mesh{
		Positions: []vec{{-.7, .1, -.4}, {.7, .1, -.4}, {.7, 2, -.4}, {-.7, 2, -.4}},
		Indices:   []uint32{0, 1, 2, 0, 2, 3}, Albedo: vec{.71, .26, .18},
	}
}

func moveAuditPanel(t *testing.T, scene *Scene, id int, x scalar) {
	t.Helper()
	m := matrix.Mat4Identity()
	m.Translate(vec{x, 0, 0})
	if err := scene.SetTransform(id, m); err != nil {
		t.Fatal(err)
	}
}

// Identify links by world cell, since refits can compact or reuse indices.
// Matching addresses are an upper bound on retained links. A removed
// link can be learned again in the same update.
type auditPair struct{ source, receiver address }

func auditIndex(t *testing.T, d *differentialField) map[auditPair]struct{} {
	t.Helper()
	pairs := make(map[auditPair]struct{}, len(d.links))
	mass := make([]vec, len(d.bins))
	for i, b := range d.bins {
		for j := b.first; j != 0; j = d.links[j-1].next {
			link := d.links[j-1]
			k := auditPair{b.key, d.bins[link.receiver].key}
			if _, seen := pairs[k]; seen || int(link.source) != i {
				t.Fatalf("duplicate or misdirected reverse link %d, %v", j, k)
			}
			pairs[k] = struct{}{}
			mass[link.receiver].AddAssign(link.sum)
		}
	}
	if len(pairs) != len(d.links) {
		t.Fatalf("%d reachable links of %d", len(pairs), len(d.links))
	}
	for i, rgb := range mass {
		for _, v := range rgb {
			if !(v >= 0 && v <= scalar(d.bins[i].launches)) {
				t.Fatalf("row %d carries %v from %d launches", i, rgb, d.bins[i].launches)
			}
		}
	}
	return pairs
}

// A teleport changes paths near the old and new placement but leaves
// the gap between them untouched. Reopening a previously frozen row
// must preserve the normalized mass of the retained links.
func TestSelectiveTeleport(t *testing.T) {
	scene, err := NewScene([]Instance{placed(room(1), 0), placed(auditPanel(), -2)})
	if err != nil {
		t.Fatal(err)
	}
	s := NewSolver(scene, Config{Selective: true, Pages: 1})
	d := s.graph.delta
	d.bins = d.bins[:6]
	for i := range d.bins {
		d.bins[i].key.u = int32(i)
	}
	d.bins[5].key.instance = 1
	// A final batch of 16 after launch 8191 can overshoot the freeze threshold.
	const launches = 8191 + 16
	d.bins[4].launches = launches
	d.bins[5].launches = 1
	add := func(src, dst int32, x scalar) {
		index := d.deposit(src, dst, vec{1, .5, .25})
		d.selective.paths[index] = footprint{lo: vec{x, .5, -2}, hi: vec{x, .5, 1}}
	}
	add(0, 4, -2)
	add(1, 4, 2)
	add(2, 4, 0)
	add(3, 4, .5)
	add(5, 4, 0)
	add(4, 5, 0)
	moveAuditPanel(t, scene, 1, 2)
	d.repair(s)
	if s.stats.RetainedLinks != 2 || s.stats.InvalidatedLinks != 4 {
		t.Fatalf("wrong endpoint invalidation %+v", s.stats)
	}
	auditIndex(t, d)
	row := d.bins[4]
	if row.launches <= 0 || row.launches >= 8192 {
		t.Fatal("affected row still frozen", row.launches)
	}
	for j, e := range d.links {
		if e.source != 2 && e.source != 3 || e.receiver != 4 || d.selective.paths[j].lo[0] != scalar(e.source-2)*.5 {
			t.Fatalf("wrong survivor or footprint %d %+v", j, e)
		}
		normalized := e.sum.Scale(1 / scalar(row.launches))
		if normalized.Subtract(vec{1, .5, .25}.Scale(1./launches)).Length() > 1e-8 {
			t.Fatal("surviving transfer changed weight", normalized)
		}
		// A zero deposit still performs a full source-receiver index lookup.
		if d.deposit(int32(e.source), 4, vec{}) != j {
			t.Fatal("broken index after compaction")
		}
	}
}

// A tiny independent change should cost no edge traversal. A moving
// shutter in front of the same emitter still needs a visibility update.
func TestSelectivePruning(t *testing.T) {
	s := NewSolver(nil, Config{Selective: true, Pages: 1})
	d := s.graph.delta
	d.bins = d.bins[:4]
	for i := range d.bins {
		d.bins[i].inv = 1
	}
	d.deposit(0, 1, vec{1, 1, 1})
	d.deposit(1, 2, vec{.5, .5, .5})
	d.deposit(3, 2, vec{.5, .5, .5})
	d.bins[0].old[0] = vec{1, 2, 3}
	d.bins[0].center = vec{0, 0, 2}
	d.bins[0].delta[0] = vec{1e-9, 0, 0}
	d.bins[3].old[0] = vec{2, 0, 0}
	d.bins[3].delta[0] = vec{-2, 4, 1}
	d.scatter(s)
	if s.stats.ScannedLinks != 1 || s.stats.Pruned == 0 || d.bins[1].delta[1] != (vec{}) || d.bins[2].delta[1] != (vec{-1, 2, .5}) {
		t.Fatalf("wrong pruning %+v %+v", s.stats, d.bins)
	}
	for i := range d.bins {
		d.bins[i].delta = [3]vec{}
	}
	s.Screen = Screen{Axis: 2, Plane: 1, Width: 3, Low: -1, High: 1}
	d.scatter(s)
	if d.bins[1].delta[1] != (vec{-1, -2, -3}) || d.bins[2].delta[2] != (vec{-.5, -1, -1.5}) {
		t.Fatal("unchanged emitter lost shutter correction", d.bins)
	}
}

// Put the moving panel and source inside a separate sealed room. Exercise
// skipped revisions too, since only the last transform is available
// when the solver was absent for more than one edit.
func TestSelectiveIsolatedRefit(t *testing.T) {
	m := room(1)
	start := uint32(len(m.Positions))
	m.Positions = append(m.Positions, vec{-3, 0, 2}, vec{3, 0, 2}, vec{3, 3, 2}, vec{-3, 3, 2})
	m.Indices = append(m.Indices, start, start+1, start+2, start, start+2, start+3)
	scene, err := NewScene([]Instance{placed(m, 0), placed(m, 10), placed(auditPanel(), 10)})
	if err != nil {
		t.Fatal(err)
	}
	c, _ := pose(0)
	c.Eye[2] = 1.8
	_, l := pose(1)
	s := NewSolver(scene, Config{Selective: true, Pages: 200, Width: 32, Height: 18, Spacing: .32})
	for range 12 {
		s.Update(c, l)
	}
	retained, invalidated := 0, 0
	for step := range 16 {
		before := len(s.graph.delta.links)
		if step == 8 {
			moveAuditPanel(t, scene, 2, 11.1)
		}
		moveAuditPanel(t, scene, 2, 9+scalar(step%8)*.2)
		r := s.Update(c, l)
		links := auditIndex(t, s.graph.delta)
		if step == 8 {
			if r.Rebuilt != 1 || r.RetainedLinks != 0 {
				t.Fatal("skipped revisions did not reset", r)
			}
		} else {
			if r.Rebuilt != 0 || r.RetainedLinks+r.InvalidatedLinks != before {
				t.Fatal("unaccounted links", step, before, r)
			}
			retained += r.RetainedLinks
			invalidated += r.InvalidatedLinks
		}
		for k := range links {
			if (k.source.instance == 0) != (k.receiver.instance == 0) {
				t.Fatalf("cross-room transfer %+v", k)
			}
		}
		samples := s.Samples(nil)
		if len(samples) == 0 {
			t.Fatal("no dark-room samples")
		}
		for _, p := range samples {
			if p.Instance != 0 || p.Indirect != (vec{}) {
				t.Fatalf("light leak at step %d: %+v", step, p)
			}
		}
	}
	if retained == 0 || invalidated == 0 {
		t.Fatal("inactive selective repair", retained, invalidated)
	}
}

// TestMeshSelectiveAudit measures a reflective triangle panel, including
// both occlusion and changed indirect light. Independent walks trace the
// same moving geometry, without consulting either solver's cache. The
// probes always sample the physical rear wall, even behind the panel.
func TestMeshSelectiveAudit(t *testing.T) {
	if os.Getenv("KAIJU_GI_AUDIT") != "1" || (os.Getenv("KAIJU_GI_SELECTIVE") != "1" && !indexedRun()) {
		t.Skip("set KAIJU_GI_AUDIT=1 and KAIJU_GI_SELECTIVE=1")
	}
	scene, err := NewScene([]Instance{placed(room(1), 0), placed(auditPanel(), -1.5)})
	if err != nil {
		t.Fatal(err)
	}
	c, l := pose(0)
	type candidate struct {
		id    string
		s     *Solver
		links map[auditPair]struct{}
	}
	var modes []*candidate
	ids := []string{"e24", "e25"}
	if indexedRun() {
		ids = append(ids, "e26")
	}
	for _, id := range ids {
		s := NewSolver(scene, Config{Differential: id == "e24", Selective: id == "e25", Indexed: id == "e26", Spacing: .2, Pages: 512})
		for range 64 {
			s.Update(c, l)
		}
		modes = append(modes, &candidate{id, s, auditIndex(t, s.graph.delta)})
	}
	type ref struct {
		wall          deltaWall
		signal, noise scalar
	}
	refs := make(map[[2]scalar]ref)
	run := func(phase string, step int, panelX, lampX scalar) {
		t.Helper()
		prev := scene.revision
		if phase == "skipped" {
			moveAuditPanel(t, scene, 1, 1.9)
		}
		moveAuditPanel(t, scene, 1, panelX)
		edits := scene.revision - prev
		l.Position[0] = lampX
		key := [2]scalar{panelX, lampX}
		w, ok := refs[key]
		if !ok {
			w.wall, w.signal, w.noise = wallReference(t, scene, l)
			refs[key] = w
		}
		for _, m := range modes {
			r := m.s.Update(c, l)
			if indexedRun() && m.id != "e24" {
				logIndexed(t, m.id, phase, step, r)
			}
			before := len(m.links)
			current := auditIndex(t, m.s.graph.delta)
			common := 0
			for pair := range current {
				if _, ok := m.links[pair]; ok {
					common++
				}
			}
			m.links = current
			removed, retained := r.InvalidatedLinks, r.RetainedLinks
			if r.Rebuilt > 0 {
				removed = before
			}
			if retained > common || edits != 0 && removed+retained != before {
				t.Fatalf("%s %s %d old %d common %d retained %d removed %d", m.id, phase, step, before, common, retained, removed)
			}
			var mae, estimate scalar
			missed := 0
			for i, truth := range w.wall {
				value, found := m.s.Lookup(wallHit(i))
				if !found {
					missed++
					value = vec{}
				}
				mae += difference(value, truth) / deltaProbeCount
				estimate += luminance(value) / deltaProbeCount
			}
			t.Logf("PANEL25,%s,%s,%d,%g,%g,%d,%d,%d,%d,%d,%d,%d,%d,%d,%d,%d,%d,%d,%d,%d,%d,%d,%d,%d,%d,%d,%d,%.9f,%.9f,%.9f,%.9f,%.6f",
				m.id, phase, step, panelX, lampX, edits, before, len(current), common, retained, removed, r.Rebuilt, r.Invalidated,
				r.ScannedLinks, r.TransferEdges, r.Pruned, r.AffectedJobs, r.Corrected, r.Active, r.Fresh, r.Replayed, r.Direct,
				r.Discovery, r.LightDiscovery, r.Unmapped, r.TransferDropped, missed, w.signal, w.noise, estimate, mae, ms(r.Total))
		}
		if indexedRun() {
			checkIndexedState(t, modes[1].s, modes[2].s, phase, step)
		}
	}
	for i := range 12 {
		run("panel", i, scalar(i+1)*.25-1.5, .35)
	}
	for i := range 12 {
		run("both", i, 1.5-scalar(i+1)*.25, .35-scalar(i+1)*.15)
	}
	for i := range 16 {
		run("rapid", i, 1.25-scalar(i%2)*2.5, -1.45)
	}
	for i := range 32 {
		run("stop", i, -1.25, -1.45)
	}
	run("skipped", 0, 0, .35)
	for i := range 64 {
		run("recover", i, 0, .35)
	}
}
