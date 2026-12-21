package navdebug

import (
	"math"
	"testing"

	"kaijuengine.com/engine/cameras"
	nav "kaijuengine.com/engine/systems/navigation"
	"kaijuengine.com/engine/systems/navigation/agents"
	"kaijuengine.com/engine/systems/worldstream"
	"kaijuengine.com/matrix"
)

func fixture(t *testing.T) Frame {
	t.Helper()
	var source nav.Source
	for _, y := range []float32{0, 4} {
		a, b, c, d := pos{0, y, 0}, pos{32, y, 0}, pos{32, y, 5}, pos{0, y, 5}
		source.Faces = append(source.Faces, nav.Face{Area: nav.Walk, Points: [3]pos{a, c, b}}, nav.Face{Area: nav.Walk, Points: [3]pos{a, d, c}})
	}
	profile := nav.Profile{Name: "human", Radius: .2, Height: 1, Step: .11, Grade: 1.1, Speed: 2}
	mesh, err := (nav.TerrainBaker{}).Bake(t.Context(), source, []nav.Profile{profile}, nil)
	if err != nil {
		t.Fatal(err)
	}
	runtime, err := nav.Open(mesh, nil)
	if err != nil {
		t.Fatal(err)
	}
	return Frame{Runtime: runtime, Source: &source, Options: Options{Profile: "human", Visible: true}, SectorSize: 16, Sectors: []worldstream.Coord{{X: 0, Z: 0}}}
}

func collect(t *testing.T, f Frame) []Primitive {
	t.Helper()
	var list []Primitive
	Visit(f, pos{-1, -1, -1}, pos{33, 6, 8}, func(p Primitive) {
		for _, v := range []pos{p.A, p.B, p.C} {
			if math.IsNaN(float64(v.Length())) || math.IsInf(float64(v.Length()), 0) {
				t.Fatal("invalid vertex", p)
			}
		}
		list = append(list, p)
	})
	return list
}

func TestDiagnostics(t *testing.T) {
	f := fixture(t)
	nav.SetDebugSearch(f.Runtime, true)
	id, err := f.Runtime.Request(pos{1, 0, 2}, pos{30, 0, 2}, "human")
	if err != nil {
		t.Fatal(err)
	}
	f.Runtime.Step(128)
	if r := f.Runtime.Result(id); r.Status != nav.Ready {
		t.Fatal(r)
	}
	if len(collect(t, f)) != 0 {
		t.Fatal("empty overlay produced geometry")
	}
	o := &f.Options
	for name, option := range map[string]*bool{
		"walk": &o.Walk, "edges": &o.Edges, "tiles": &o.Tiles, "regions": &o.Regions, "portals": &o.Portals, "bvh": &o.BVTree, "nodes": &o.Nodes,
		"detail": &o.Detail, "cache": &o.TileCache, "contours": &o.Contours, "connectivity": &o.Connectivity, "sectors": &o.Sectors, "heightfield": &o.Heightfield, "compact": &o.Compact,
	} {
		t.Run(name, func(t *testing.T) {
			*option = true
			if len(collect(t, f)) == 0 {
				t.Error("no geometry")
			}
			*option = false
		})
	}
	nav.SetDebugSearch(f.Runtime, false)
	o.Nodes = true
	if len(collect(t, f)) != 0 {
		t.Fatal("retained disabled node pool")
	}
}

func TestFilterAndGate(t *testing.T) {
	f := fixture(t)
	o := &f.Options
	o.Walk = true
	all := collect(t, f)
	o.MinY, o.MaxY = -1, 1
	selected := collect(t, f)
	if len(selected) == 0 || len(selected) >= len(all) {
		t.Fatal("incorrect floor count")
	}
	for _, p := range selected {
		if p.A[1] > 1 {
			t.Fatal("wrong floor")
		}
	}
	box := nav.Box{Center: pos{16, .5, 2}, Half: pos{.2, 1, 3}}
	if err := f.Runtime.SetSilhouette("gate", box, true); err != nil {
		t.Fatal(err)
	}
	o.Walk, o.Dirty = false, true
	if len(collect(t, f)) == 0 {
		t.Fatal("pending cut missing")
	}
	if err := f.Runtime.ApplyChanges(); err != nil {
		t.Fatal(err)
	}
	if len(collect(t, f)) != 0 {
		t.Fatal("stale pending cut")
	}
	f.Silhouettes = []agents.Silhouette{{Box: box, Blocking: true}}
	o.MinY, o.MaxY = 0, 0
	o.Silhouettes = true
	closed := collect(t, f)
	f.Silhouettes[0].Blocking = false
	open := collect(t, f)
	if len(closed) != 24 || len(open) != 12 || open[0].Color == closed[0].Color {
		t.Fatal("gate appearance")
	}
	o.Visible = false
	if len(collect(t, f)) > 0 {
		t.Fatal("hidden geometry emitted")
	}
}

func TestProbeAndAgent(t *testing.T) {
	f := fixture(t)
	a, b := pos{1, 0, 2}, pos{29, 0, 2}
	f.Start, f.Goal = &a, &b
	f.Probe = &nav.Route{Status: nav.Blocked}
	f.Options.Paths = true
	blocked := collect(t, f)
	f.Probe = &nav.Route{Status: nav.Ready, Points: []pos{a, b}}
	ready := collect(t, f)
	if len(blocked) <= len(ready) || ready[len(ready)-1].Color != path {
		t.Fatal("path appearance")
	}
	f.Options.Paths = false
	w, err := agents.New(f.Runtime, agents.Options{})
	if err != nil {
		t.Fatal(err)
	}
	f.World = w
	if err = w.MoveTo("walker", a, b, "human"); err != nil {
		t.Fatal(err)
	}
	if err = w.Step(1.0/60, 128); err != nil {
		t.Fatal(err)
	}
	f.Options.Clearance = true
	if len(collect(t, f)) < 52 {
		t.Fatal("agent clearance")
	}
	f.Options.Clearance, f.Options.Avoidance = false, true
	if len(collect(t, f)) == 0 {
		t.Fatal("steering vectors missing")
	}
}

func TestFloorClippingAndPrimitiveBudget(t *testing.T) {
	var list []Primitive
	p := painter{lo: pos{-2, 0, -2}, hi: pos{2, 1, 2}, limit: 4, emit: func(v Primitive) { list = append(list, v) }}
	p.line(pos{0, -1, 0}, pos{0, 2, 0}, 2, edge)
	p.tri(pos{0, -1, 0}, pos{1, 2, 0}, pos{0, .5, 1}, walk)
	if p.truncated || len(list) != 4 || list[0].A[1] != 0 || list[0].B[1] != 1 {
		t.Fatal("invalid clipped primitives", list)
	}
	for _, v := range list {
		for _, point := range []pos{v.A, v.B, v.C} {
			if point[1] < 0 || point[1] > 1 {
				t.Fatal("outside floor", point)
			}
		}
	}
	p.line(pos{}, pos{1, 1, 1}, 2, edge)
	if !p.truncated || len(list) != 4 {
		t.Fatal("budget overflow")
	}
}

func TestDenseOverlayCache(t *testing.T) {
	f := fixture(t)
	o := &f.Options
	o.Heightfield, o.Compact, o.TileCache, o.Contours, o.Regions = true, true, true, true, true
	cache := new(diagnosticCache)
	count := func() int {
		p := painter{limit: 65536, emit: func(Primitive) {}}
		p.visitFrame(f, pos{-2, -2, -2}, pos{33, 7, 7}, cache)
		if p.truncated || p.count == 0 {
			t.Fatal("unexpected dense primitive count", p.count)
		}
		return p.count
	}
	n := count()
	if n > 4096 || count() != n {
		t.Fatal("voxel row merging", n)
	}
	if err := f.Runtime.SetSilhouette("gate", nav.Box{Center: pos{6, .6, 2}, Half: pos{.5, 1, 3}}, true); err != nil {
		t.Fatal(err)
	}
	if count() == n {
		t.Fatal("stale cache after pending edit")
	}
}

func TestPlayCamera(t *testing.T) {
	eye := matrix.Vec3{12, 12, 14}
	camera := cameras.NewStandardCamera(1280, 720, 1280, 720, eye)
	camera.SetProperties(60, .01, 500, 1280, 720)
	direction := matrix.QuaternionFromEuler(matrix.Vec3{-45, 0, 0}).ToMat4().Forward()
	camera.SetPositionAndLookAtWithUp(eye, eye.Subtract(direction), matrix.Vec3Up())
	test := frustumFilter(camera.Frustum())
	start, end := pos{12, 0, 2}, pos{20, 0, 2}
	if !test(Primitive{A: start, B: end, C: end, Width: 4}) {
		t.Fatal("camera unexpectedly clips path", camera.Position(), camera.LookAt())
	}
	behind := pos{12, 15, 30}
	if test(Primitive{A: behind, B: behind, C: behind}) {
		t.Fatal("point behind the camera was not culled")
	}
}
