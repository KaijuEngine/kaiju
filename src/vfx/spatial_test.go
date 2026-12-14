package vfx

import (
	"testing"

	"kaijuengine.com/matrix"
)

func spatialPoint(name string) Layer {
	return pulse(name, 3, Appearance{Shape: "glow", Size: []matrix.Float{1}, Color: []string{"#ffffff"}})
}

func checkPosition(t *testing.T, got, want matrix.Vec3) {
	t.Helper()
	if !validVector(got) || got.Subtract(want).Length() > 0.0001 {
		t.Fatalf("position %v, want %v", got, want)
	}
}

func TestLocalAndWorldBirths(t *testing.T) {
	local := spatialPoint("local")
	local.Space = "local"
	local.Offset = matrix.Vec3{1, 2, 0}
	local.Velocity = matrix.Vec3Right()
	world := local.Clone("world")
	world.Space = "world"
	world.InheritTransform = true
	normal := world.Clone("normal")
	normal.InheritTransform = false
	h, _ := mustCompile(t, NewEffect("pose", local, world, normal)).NewPool(1).Acquire()
	m := matrix.Mat4Identity()
	m.Scale(matrix.Vec3{2, 3, 4})
	m.Rotate(matrix.Vec3{0, 0, 90})
	m.Translate(matrix.Vec3{10, 20, 30})
	h.StepTransform(Tick, m)
	start := m.TransformPoint(local.Offset)
	vel := m.TransformPoint(matrix.Vec3Right()).Subtract(m.ExtractPosition())
	for _, i := range []int{0, 1} {
		b := h.Sprites(i)[0]
		checkPosition(t, b.Position, start)
		checkPosition(t, b.Velocity, vel)
	}
	if b := h.Sprites(0)[0]; matrix.Abs(b.Width-2) > 1e-4 || matrix.Abs(b.Height-3) > 1e-4 {
		t.Fatalf("unscaled sprite %v", b)
	}
	checkPosition(t, h.Sprites(2)[0].Position, m.ExtractPosition().Add(normal.Offset))
	h.StepTransform(Tick, matrix.Mat4Identity())
	checkPosition(t, h.Sprites(0)[0].Position, local.Offset.Add(local.Velocity.Scale(Tick)))
	checkPosition(t, h.Sprites(1)[0].Position, start.Add(vel.Scale(Tick)))
	h.Step(Tick/2, matrix.Vec3Up())
	checkPosition(t, h.Sprites(0)[0].Position, local.Offset.Add(local.Velocity.Scale(Tick)).Add(matrix.Vec3Up()))
}

func TestDistanceVelocityAndCarry(t *testing.T) {
	trail := spatialPoint("trail")
	trail.Emission = Emission{}
	trail.Capacity = 10
	trail.RatePerUnit = 2
	trail.InheritVelocity = .5
	h, _ := mustCompile(t, NewEffect("travel", trail)).NewPool(1).Acquire()
	h.Step(Tick, matrix.Vec3{10, 0, 0})
	h.Step(Tick, matrix.Vec3{10.25, 0, 0})
	if h.Live(0) != 0 || h.Finished() {
		t.Fatal("emitted on first tick or stopped prematurely")
	}
	h.Step(Tick, matrix.Vec3{11.5, 0, 0})
	if h.Live(0) != 3 {
		t.Fatal(h.Live(0))
	}
	for i, b := range h.Sprites(0) {
		checkPosition(t, b.Position, matrix.Vec3{10.5 + .5*matrix.Float(i), 0, 0})
		checkPosition(t, b.Velocity, matrix.Vec3{37.5, 0, 0})
	}
	h.Step(Tick, matrix.Vec3{20, 0, 0})
	if h.Live(0) != 10 || h.Dropped(0) != 10 {
		t.Fatalf("live %d dropped %d", h.Live(0), h.Dropped(0))
	}
	h.Restart()
	h.Step(Tick, matrix.Vec3{})
	h.Step(2*Tick, matrix.Vec3{2, 0, 0})
	if h.Live(0) != 4 || h.Dropped(0) != 0 {
		t.Fatal("catch up", h.Live(0), h.Dropped(0))
	}
	checkPosition(t, h.Sprites(0)[0].Velocity, matrix.Vec3{30, 0, 0})
	h.Stop()
	h.Step(Tick, matrix.Vec3{10, 0, 0})
	if h.Live(0) != 4 {
		t.Fatal("emission after stop")
	}
}

func TestSpatialPath(t *testing.T) {
	layer := spatialPoint("path")
	layer.Space = "local"
	layer.Offset = matrix.Vec3{0, 0, 1}
	layer.Emission.Shape = "path"
	layer.Emission.Path = []matrix.Vec3{{0, 0, 0}, {1, 0, 0}, {1, 3, 0}}
	layer.Capacity = 4096
	layer.Emission.Bursts[0].Count = layer.Capacity
	e := NewEffect("arc length", layer)
	layer.Emission.Path[0][0] = -100
	if e.Layers[0].Emission.Path[0][0] != 0 {
		t.Fatal("clone retained path")
	}
	raw, err := e.Encode()
	if err != nil {
		t.Fatal(err)
	}
	e, plan, err := DecodePlan(raw)
	if err != nil {
		t.Fatal(err)
	}
	e.Layers[0].Emission.Path[1][1] = -10
	h, _ := plan.NewPool(1).Acquire()
	m := matrix.Mat4Identity()
	m.Scale(matrix.Vec3{2, 2, 2})
	m.SetTranslation(matrix.Vec3{1, 2, 3})
	if n := testing.AllocsPerRun(20, func() {
		h.Restart()
		h.StepTransform(Tick, m)
	}); n != 0 {
		t.Fatalf("path allocated %g times", n)
	}
	first := 0
	for _, b := range h.Sprites(0) {
		p := b.Position
		if p[2] != 5 || p[0] < 1 || p[0] > 3 || p[1] < 2 || p[1] > 8 || p[0] != 3 && p[1] != 2 {
			t.Fatalf("point %v off path", p)
		}
		if p[1] == 2 {
			first++
		}
	}
	if len(h.Sprites(0)) != 4096 || first < 900 || first > 1150 {
		t.Fatalf("expected roughly 25%% on the short segment, got %d", first)
	}
	layer.Space = "world"
	if mustCompile(t, NewEffect("path", layer)).HasGPULayers(1, 1) {
		t.Fatal("GPU lacks path data")
	}
	for _, path := range [][]matrix.Vec3{nil, {{1, 0, 0}}, {{}, {}}, {{}, {matrix.NaN(), 1, 2}}, make([]matrix.Vec3, MaxPathPoints+1)} {
		layer.Emission.Path = path
		if _, err := Compile(NewEffect("bad", layer)); err == nil {
			t.Fatal("accepted malformed path", path)
		}
	}
}

func TestSpatialDependencyOrderAndPool(t *testing.T) {
	parent := spatialPoint("Orb")
	parent.Attach = "anchor:palm"
	parent.Space = "local"
	parent.Offset = matrix.Vec3Up()
	parent.Velocity = matrix.Vec3{60, 0, 0}
	halo := spatialPoint("halo")
	halo.Space = "local"
	halo.Attach = "particle:Orb"
	glow := halo.Clone("origin")
	glow.Attach = "layer:Orb"
	aim := halo.Clone("aim")
	aim.Attach = "target"
	beam := Beam("link")
	beam.Attach = "anchor:palm"
	beam.Space = "local"
	beam.Aim = "destination"
	end := halo.Clone("end")
	end.Attach = "end:link"
	e := NewEffect("chain", halo, glow, aim, end, beam, parent)
	raw, err := e.Encode()
	if err != nil {
		t.Fatal(err)
	}
	p, err := Parse(raw)
	if err != nil {
		t.Fatal(err)
	}
	if p.HasGPULayers(1, 1) {
		t.Fatal("spatial dependency cannot require GPU readback")
	}
	pool := p.NewGPUPool(1, 1)
	h, _ := pool.Acquire()
	palm := matrix.Mat4Identity()
	palm.SetTranslation(matrix.Vec3{4, 0, 0})
	dest := matrix.Mat4Identity()
	dest.SetTranslation(matrix.Vec3{6, 7, 8})
	if h.SetAnchor("unknown", palm) || h.SetAnchor("palm", matrix.Mat4{}) || !h.SetAnchor("palm", palm) || !h.SetAnchor("destination", dest) {
		t.Fatal("anchor validity")
	}
	h.Step(2*Tick, matrix.Vec3{})
	checkPosition(t, h.Sprites(0)[0].Position, matrix.Vec3{5, 1, 0})
	checkPosition(t, h.Sprites(1)[0].Position, matrix.Vec3{4, 1, 0})
	checkPosition(t, h.Sprites(3)[0].Position, dest.ExtractPosition())
	checkStrip(t, h.RenderSprites(4), palm.ExtractPosition(), dest.ExtractPosition(), 1)
	h.SetTarget(matrix.Vec3Up())
	for _, i := range []int{2, 3} {
		checkPosition(t, h.Sprites(i)[0].Position, matrix.Vec3Up())
	}
	h.ClearTarget()
	checkPosition(t, h.Sprites(3)[0].Position, dest.ExtractPosition())
	h.ClearAnchor("destination")
	checkPosition(t, h.Sprites(3)[0].Position, palm.ExtractPosition().Add(beam.Appearance.Target))
	h.Release()
	next, _ := pool.Acquire()
	if h.SetAnchor("palm", palm) || h.ClearAnchor("palm") {
		t.Fatal("stale lease")
	}
	next.Step(Tick, matrix.Vec3{})
	checkPosition(t, next.Sprites(0)[0].Position, matrix.Vec3Up())
}

func TestWorldAttachmentGPUScheduling(t *testing.T) {
	base := spatialPoint("Base")
	base.Offset = matrix.Vec3Up()
	satellite := spatialPoint("Satellite")
	satellite.Attach = "layer:Base"
	satellite.Offset = matrix.Vec3Right()
	tip := spatialPoint("Tip")
	tip.Attach = "anchor:socket"
	impact := spatialPoint("Impact")
	impact.Attach = "target"
	head := spatialPoint("Head")
	tail := spatialPoint("Tail")
	tail.Attach = "particle:Head"
	local := spatialPoint("Local")
	local.Space = "local"
	trail := spatialPoint("Trail")
	trail.RatePerUnit = 10
	plan := mustCompile(t, NewEffect("mixed", base, satellite, tip, impact, tail, head, local, trail))
	h, _ := plan.NewGPUPool(1, 1).Acquire()
	m := matrix.Mat4Identity()
	m.SetTranslation(matrix.Vec3{2, 3, 4})
	if allocs := testing.AllocsPerRun(100, func() {
		h.Restart()
		h.SetAnchor("socket", m)
		h.SetTarget(matrix.Vec3{5, 6, 7})
		h.Step(Tick, matrix.Vec3{1, 0, 0})
	}); allocs != 0 {
		t.Fatalf("mixed schedule allocated %v times", allocs)
	}
	for i, pos := range []matrix.Vec3{{1, 1, 0}, {2, 1, 0}, {2, 3, 4}, {5, 6, 7}, {1, 0, 0}} {
		g := h.GPUStream(i)
		if g == nil || g.Live != 1 {
			t.Fatalf("missing GPU birth on %s", plan.LayerName(i))
		}
		ticks, _ := g.History()
		checkPosition(t, ticks[0].Origin, pos)
	}
	for i := 5; i < plan.Layers(); i++ {
		if h.GPUStream(i) != nil || len(h.Sprites(i)) != 1 {
			t.Fatalf("expected CPU layer %s", plan.LayerName(i))
		}
	}
}

func TestInvalidAttachments(t *testing.T) {
	a, b := spatialPoint("a"), spatialPoint("b")
	b.Attach = "layer:a"
	b.Capacity = 2
	for _, change := range []func(*Layer){
		func(l *Layer) { l.Attach = "layer:b" },
		func(l *Layer) { l.Attach = "particle:b" },
		func(l *Layer) { l.Attach = "end:b" },
		func(l *Layer) { l.Attach = "anchor:" },
		func(l *Layer) { l.Attach = "layer:unknown" },
		func(l *Layer) { l.Aim = "point" },
		func(l *Layer) { l.Space = "unknown" },
		func(l *Layer) { l.InheritVelocity = matrix.NaN() },
		func(l *Layer) { l.RatePerUnit = -1 },
	} {
		c := a
		change(&c)
		if _, err := Compile(NewEffect("bad", c, b)); err == nil {
			t.Fatalf("accepted %+v", c)
		}
	}
}

func TestHelixImpactRetarget(t *testing.T) {
	plan, err := CompilePreset("helix-conduit")
	if err != nil {
		t.Fatal(err)
	}
	pool := plan.NewPool(1)
	var impact, fragments, cinders int
	for i := range plan.Layers() {
		switch plan.LayerName(i) {
		case "Impact":
			impact = i
		case "Crystal fragments":
			fragments = i
		case "Cinders":
			cinders = i
		}
	}
	target := matrix.Vec3{.1, 2.4, 0}
	if n := testing.AllocsPerRun(50, func() {
		h, _ := pool.Acquire()
		h.Step(.25, matrix.Vec3{})
		h.Step(.25, matrix.Vec3{})
		h.SetTarget(target)
		if h.Sprites(impact)[0].Position != target {
			t.Fatal("paused impact detached")
		}
		h.Step(Tick, matrix.Vec3{})
		if h.Sprites(fragments)[0].Position.Subtract(target).Length() > .23 || h.Sprites(cinders)[0].Position.Subtract(target).Length() > .1 {
			t.Fatal("burst missed contact")
		}
		h.ClearTarget()
		if h.Sprites(impact)[0].Position.Subtract(matrix.Vec3{1.65, 1.52, 0}).Length() > 1e-5 {
			t.Fatal("wrong fallback")
		}
		if h.Sprites(cinders)[0].Position.Subtract(target).Length() > .1 {
			t.Fatal("world-space cinders moved")
		}
		for i := range plan.Layers() {
			h.RenderSprites(i)
		}
		h.Restart()
		h.Release()
	}); n != 0 {
		t.Fatalf("%g allocations", n)
	}
}
