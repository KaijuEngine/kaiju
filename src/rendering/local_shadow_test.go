// Copyright (c) 2015-present Brent Farris. MIT License.

package rendering

import (
	"slices"
	"testing"
	"time"

	"kaijuengine.com/engine/cameras"
	"kaijuengine.com/engine/geometry"
	"kaijuengine.com/matrix"
)

type localShadowFixture struct {
	a      localShadowAtlas
	grid   LocalLightGrid
	lights LightsForRender
}

func newLocalShadowFixture(n int, kind LightType) *localShadowFixture {
	f := &localShadowFixture{}
	dev := &GPUDevice{}
	f.grid.Words = make([]uint32, localLightHeaderWords+n*localLightRecordWords)
	f.grid.Words[7] = uint32(len(f.grid.Words))
	for i := range n {
		l := NewLight(dev, nil, nil, kind)
		l.SetCastsShadows(true)
		l.SetStableID(uint64(i + 1))
		f.lights.Lights = append(f.lights.Lights, l)
		f.grid.Sources = append(f.grid.Sources, i)
	}
	return f
}

func (f *localShadowFixture) step(d localShadowDamage) []localShadowDraw {
	f.grid.Words = f.grid.Words[:f.grid.Words[7]]
	return f.a.prepare(&f.grid, f.lights, matrix.Vec3{}, d)
}

func TestLocalShadowProjection(t *testing.T) {
	p := localShadowProjection{position: matrix.Vec3{6, -2, 7}, far: 10}
	for i, dir := range []matrix.Vec3{{1, 0, 0}, {-1, 0, 0}, {0, 1, 0}, {0, -1, 0}, {0, 0, 1}, {0, 0, -1}} {
		m := p.clip(uint8(i), 256)
		for _, dist := range []matrix.Float{.05, 1, 10} {
			clip := matrix.Mat4MultiplyVec4(m, p.position.Add(dir.Scale(dist)).AsVec4WithW(1))
			z := clip[2] / clip[3]
			if matrix.Abs(clip[3]-dist) > .0001 || matrix.Abs(clip[0])+matrix.Abs(clip[1]) > .0001 ||
				z < -.0001 || z > 1.0001 || (dist == .05 && z > .0001) || (dist == 10 && z < .9999) {
				t.Fatalf("face %d distance %g clip %v", i, dist, clip)
			}
		}
		seam := dir
		seam[(i/2+1)%3] = 1
		q := matrix.Mat4MultiplyVec4(m, p.position.Add(seam).AsVec4WithW(1))
		if matrix.Abs(max(matrix.Abs(q[0]), matrix.Abs(q[1]))/q[3]-(1-4.0/256)) > .0001 {
			t.Fatalf("face %d seam lost guard texels: %v", i, q)
		}
	}
	p.direction = matrix.Vec3{0, 0, -1}
	p.cone = matrix.Cos(matrix.Deg2Rad(30))
	q := matrix.Mat4MultiplyVec4(p.clip(0, 128), p.position.Add(matrix.Vec3{0, .5, -1}).AsVec4WithW(1))
	if q[1] >= 0 || q[1] < -q[3] {
		t.Fatalf("spotlight Y or FOV incorrect: %v", q)
	}
}

func TestLocalShadowIdentityAndCache(t *testing.T) {
	f := newLocalShadowFixture(2, LightTypePoint)
	v := &RenderView{}
	d := localShadowDamage{view: v}
	jobs := f.step(d)
	if len(jobs) != 12 || v.LocalShadowStats().Draws != 12 {
		t.Fatalf("missing initial tiles: %+v", f.a.stats)
	}
	for slot, j := range jobs {
		if j.Offset != f.grid.Record(slot / 6)[27]+uint32(slot%6)*localShadowFaceWords ||
			f.grid.Words[j.Offset+25] != floatWord(1) || f.grid.Words[j.Offset+26] != 0 {
			t.Fatalf("invalid GPU address or flags: %+v", j)
		}
	}
	f.lights.Lights[0].SetIntensity(.5)
	f.lights.Lights[1].SetDiffuse(matrix.Vec3{1, 0, 0})
	slices.Reverse(f.grid.Sources)
	if n := len(f.step(d)); n != 0 || f.a.stats.Cached != 12 {
		t.Fatalf("flicker or sorting invalidated %d faces", n)
	}
	for _, power := range []float32{0, 1} {
		f.lights.Lights[0].SetIntensity(power)
		if n := len(f.step(d)); n != 0 {
			t.Fatalf("flickering to %g rebuilt %d faces", power, n)
		}
	}
	f.lights.Lights[0].SetPosition(matrix.Vec3{2, 0, 0})
	if j := f.step(d); len(j) != 6 || j[0].Offset != f.grid.Record(1)[27] {
		t.Fatalf("moved wrong light: %+v", j)
	}
	f.lights.Lights[0].SetStableID(3)
	if n := len(f.step(d)); n != 6 {
		t.Fatalf("recycled light inherited stale depth: %d", n)
	}
	f.grid.Record(0)[22] = floatWord(-10)
	f.a.invalidate()
	if n := len(f.step(d)); n != 12 || f.grid.Record(0)[27] == 0 {
		t.Fatalf("ray-selected light lost its raster fallback: %d", n)
	}
	f.a.clear(v)
	if v.LocalShadowStats() != (LocalShadowStats{}) {
		t.Fatal("stale stats after destroying atlas")
	}
}

func TestLocalShadowWideSpot(t *testing.T) {
	f := newLocalShadowFixture(1, LightTypeSpot)
	for _, test := range []struct {
		outer float32
		faces int
	}{{.6, 1}, {0, 6}, {-.5, 6}, {.001, 6}, {.1, 1}} {
		f.lights.Lights[0].SetOuterCutoff(test.outer)
		f.step(localShadowDamage{})
		if f.a.stats.Faces != test.faces {
			t.Fatalf("outer cosine %g needs %d faces, got %d", test.outer, test.faces, f.a.stats.Faces)
		}
		checkLocalShadowTiles(t, &f.a)
	}
}

func TestLocalShadowSplitAndUpgrade(t *testing.T) {
	f := newLocalShadowFixture(65, LightTypeSpot)
	f.grid.Sources = f.grid.Sources[:64]
	f.step(localShadowDamage{})
	f.step(localShadowDamage{})
	if f.a.stats.Deferred != 0 || f.a.tile != 512 {
		t.Fatalf("expected full atlas: %+v", f.a.stats)
	}
	f.grid.Sources = f.grid.Sources[:65]
	// Downsizing one existing face should leave the other 63 tiles hot.
	if n := len(f.step(localShadowDamage{})); n != 2 || f.a.stats.Cached != 63 || f.a.stats.Deferred != 0 {
		t.Fatalf("lighting disruption on resize: %+v", f.a.stats)
	}
	checkLocalShadowTiles(t, &f.a)
	if n := len(f.step(localShadowDamage{})); n != 0 {
		t.Fatalf("wasted %d redraws on resized atlas", n)
	}
	f.grid.Sources = f.grid.Sources[:60]
	for range 120 {
		f.step(localShadowDamage{})
		checkLocalShadowTiles(t, &f.a)
		if f.a.stats.Deferred != 0 {
			t.Fatalf("refining a valid tile lost coverage: %+v", f.a.stats)
		}
	}
	if f.a.tile != 512 {
		t.Fatal("did not refine after pressure subsided")
	}
}

func checkLocalShadowTiles(t *testing.T, a *localShadowAtlas) {
	t.Helper()
	var used localShadowTiles
	for _, f := range a.faces {
		if f.tile < 0 {
			if f.valid {
				t.Fatal("shadow has no tile but is still marked valid")
			}
			continue
		}
		x, y := localShadowXY(f.tile)
		if x%f.size != 0 || y%f.size != 0 || x+f.size > localShadowAtlasSize || y+f.size > localShadowAtlasSize {
			t.Fatalf("invalid placement: %+v", f)
		}
		var mask localShadowTiles
		mask.occupy(f.tile, f.size)
		for i, row := range mask {
			if used[i]&row != 0 {
				t.Fatal("overlapping shadow tiles")
			}
		}
		used.occupy(f.tile, f.size)
	}
	if used != a.tiles {
		t.Fatal("atlas occupancy diverged from owned tiles")
	}
}

func TestLocalShadowTilePressure(t *testing.T) {
	f := newLocalShadowFixture(683, LightTypePoint) // 4098 faces in 4096 slots
	for range 32 {
		f.step(localShadowDamage{})
	}
	checkLocalShadowTiles(t, &f.a)
	if f.a.stats.Deferred != 2 {
		t.Fatalf("expected two excess faces: %+v", f.a.stats)
	}
	f.lights.Lights[682].SetShadowPriority(2)
	f.step(localShadowDamage{})
	checkLocalShadowTiles(t, &f.a)
	if f.a.stats.Evictions != 2 || f.a.stats.Deferred != 2 || f.a.stats.Draws != 2 || f.a.stats.Cached != 4094 {
		t.Fatalf("wrong eviction policy: %+v", f.a.stats)
	}
	for i := range uint8(6) {
		if !f.a.faces[localShadowKey{683, i}].valid {
			t.Fatalf("failed to prioritize last lamp, face %d", i)
		}
	}
}

func TestLocalShadowPressureWithContinuousDamage(t *testing.T) {
	f := newLocalShadowFixture(683, LightTypePoint) // two more faces than cells
	for range 32 {
		f.step(localShadowDamage{})
	}
	d := localShadowDamage{all: true}
	f.lights.Lights[682].SetShadowPriority(10)
	f.step(d)
	if f.a.stats.Evictions != 2 || f.a.stats.Draws != f.a.stats.Budget {
		t.Fatalf("pending owners blocked more important work: %+v", f.a.stats)
	}
	for side := range uint8(6) {
		if !f.a.faces[localShadowKey{683, side}].valid {
			t.Fatalf("priority lamp still missing face %d", side)
		}
	}
	// Under identical load all requests must eventually be serviced, even
	// those displaced by the priority change above.
	f.lights.Lights[682].SetShadowPriority(0)
	seen := make(map[uint32]bool)
	for range 64 {
		jobs := f.step(d)
		checkLocalShadowTiles(t, &f.a)
		var drawn localShadowTiles
		for _, job := range jobs {
			tile := (job.Y/localShadowCellSize)*localShadowCells + job.X/localShadowCellSize
			if drawn[tile/localShadowCells]&(1<<(tile%localShadowCells)) != 0 {
				t.Fatalf("overwrote a scheduled tile: %+v", job)
			}
			drawn.occupy(tile, job.Size)
			seen[job.Offset] = true
		}
	}
	if len(seen) != f.a.stats.Faces {
		t.Fatalf("serviced %d of %d faces under continuous damage", len(seen), f.a.stats.Faces)
	}
}

func TestLocalShadowBudgetAdapts(t *testing.T) {
	g := &GPUDevice{}
	a := localShadowAtlas{tile: 256}
	original := a.drawBudget(1, g)
	g.gpuTimer().latest = GPUFrameTiming{Sequence: 1, Duration: 20 * time.Millisecond}
	slow := a.drawBudget(1, g)
	if slow >= original || a.drawBudget(1, g) != slow {
		t.Fatalf("slow or repeated sample: %d -> %d", original, slow)
	}
	g.gpuTimer().latest = GPUFrameTiming{Sequence: 2, Duration: 5 * time.Millisecond}
	if a.drawBudget(1, g) <= slow || a.drawBudget(500, g) >= slow {
		t.Fatal("budget did not respond to timing recovery and geometry load")
	}
}

func TestLocalShadowMixedMotion(t *testing.T) {
	f := newLocalShadowFixture(32, LightTypePoint)
	for i := range 16 {
		f.lights.Lights[i*2].lightType = LightTypeSpot
	}
	for frame := range 4 {
		for i := range 16 {
			f.lights.Lights[i].SetPosition(matrix.Vec3{0, 1, matrix.Float(frame)})
		}
		// In addition to moving fixtures, broad caster damage can affect
		// the remaining 56 static faces.
		f.step(localShadowDamage{all: true, groups: 4})
		if f.a.stats.Deferred != 0 || f.a.stats.Draws != 112 {
			t.Fatalf("mixed motion exceeded budget: %+v", f.a.stats)
		}
	}
}

func TestLocalShadowDisjointCasterMotion(t *testing.T) {
	m0, m1 := matrix.Mat4Identity(), matrix.Mat4Identity()
	m1[12] = 80
	group := shadowDamageGroup(&maskedShadowShaderData{ShaderDataBase: NewShaderDataBase(), Opacity: 1, modelSource: &m0})
	group.AddInstance(&maskedShadowShaderData{ShaderDataBase: NewShaderDataBase(), Opacity: 1, modelSource: &m1})
	view := newRenderViewFrame(newRenderView(RenderViewOptions{}, 0))
	frame := &group.viewStateForView(view.Key()).frameData
	lights := newLocalShadowFixture(1, LightTypePoint).lights
	capture := func() { group.CaptureDataForView(lights, view) }
	capture()
	move := func() {
		m0[13], m1[13] = 1-m0[13], 1-m1[13]
		capture()
	}
	move()
	r := frame.damage.regions
	if !frame.damage.valid || r == nil || r.count != 2 || frame.damage.bounds != geometry.AABBUnion(r.boxes[0], r.boxes[1]) {
		t.Fatalf("expected two local boxes and one directional union: %+v, %+v", frame.damage, r)
	}
	for _, b := range r.boxes[:r.count] {
		if b.Contains(matrix.Vec3{40, 0, 0}) {
			t.Fatal("unrelated room included in damaged area")
		}
	}
	if n := testing.AllocsPerRun(100, move); n != 0 {
		t.Fatalf("disjoint motion allocated %g times per frame", n)
	}
	capture()
	if r.count != 0 || frame.damage.valid {
		t.Fatal("disjoint edits leaked to next capture")
	}
}

func TestLocalShadowRegionOverflow(t *testing.T) {
	d := shadowDamage{split: true, bounds: geometry.AABBFromWidth(matrix.Vec3{}, 1)}
	for i := 1; i < 80; i++ {
		d.separate(geometry.AABBFromWidth(matrix.Vec3{matrix.Float(i) * 10, 0, 0}, 1))
	}
	r := d.regions
	if r == nil || r.count != len(r.boxes) {
		t.Fatal("overflow discarded disjoint footprints")
	}
	for i := range 80 {
		found := false
		for _, b := range r.boxes {
			found = found || b.Contains(matrix.Vec3{matrix.Float(i) * 10, 0, 0})
			if b.Contains(matrix.Vec3{5, 0, 0}) {
				t.Fatal("overflow merged isolated rooms")
			}
		}
		if !found {
			t.Fatalf("lost caster %d", i)
		}
	}
}

func TestLocalShadowEyePlaneDamage(t *testing.T) {
	m := (localShadowProjection{direction: matrix.Vec3{0, 0, -1}, cone: .7071, far: 20}).clip(0, 512)
	var r localShadowRect
	r.include(m, geometry.AABB{Center: matrix.Vec3{1, 0, 0}, Extent: matrix.Vec3{.25, 1, 2}}, 512)
	if !r.active || r.depth != 0 || r.rect[0] <= 0 || r.rect[0] > .375 ||
		r.rect[1] > -1 || r.rect[2] < 1 || r.rect[3] < 1 {
		t.Fatalf("wrong eye-plane footprint: %+v", r)
	}
	r.include(m, geometry.AABB{Center: matrix.Vec3{-1, 0, 0}, Extent: matrix.Vec3{.25, 1, 2}}, 512)
	if r.rect[0] > -1 || r.rect[2] < 1 {
		t.Fatalf("lost prior footprint: %+v", r)
	}
}

func TestLocalShadowStaticDetailChanges(t *testing.T) {
	field, pass, _ := shadowLODFixture(t, 8, 0)
	field.SetShadowDetailScale(8)
	field.IncludeShadowPages(0, 32)
	camera := cameras.NewStandardCamera(800, 600, 800, 600, matrix.Vec3{.25, 0, 0})
	view := newRenderViewFrame(newRenderView(RenderViewOptions{Camera: camera}, 0))
	group := &pass.draws[0].instanceGroups[0]
	group.Mesh = field.mesh
	group.Mesh.MeshId.native = new(countingBackendResource)
	group.viewStateForView(view.Key()).frameData.ready = true
	var a localShadowAtlas
	a.damage(view, pass)
	checkClean := func() {
		t.Helper()
		if d := a.damage(view, pass); d.all || len(d.boxes) != 0 {
			t.Fatalf("unchanged caster selection invalidated local shadows: %+v", d)
		}
	}
	checkClean()
	// Rebuilding the same list advances its write version only.
	field.ResetPages()
	field.IncludeShadowPages(0, 32)
	checkClean()
	camera.SetPosition(matrix.Vec3{.75, 0, 0})
	checkClean()
	// Only the radius-five caster at X=6 crosses the eight-pixel threshold.
	camera.SetPosition(matrix.Vec3{1.25, 0, 0})
	if d := a.damage(view, pass); d.all || len(d.boxes) != 1 || d.boxes[0] != field.shadowPlacementBounds(5) {
		t.Fatalf("expected damage at the changed placement: %+v", d)
	}
	checkClean()
	field.SetShadowDetailScale(4)
	if !a.damage(view, pass).all {
		t.Fatal("missed a changed shadow detail scale")
	}
	field.ResetPages()
	field.IncludeShadowPages(32, 32)
	if !a.damage(view, pass).all {
		t.Fatal("missed replacement shadow pages")
	}
	checkClean()
}

func TestLocalShadowDamageAndRecovery(t *testing.T) {
	f := newLocalShadowFixture(2, LightTypePoint)
	f.lights.Lights[1].SetShadowPriority(1)
	f.step(localShadowDamage{})
	f.a.budget = 1
	box := geometry.AABB{Center: matrix.Vec3{3, 0, 0}, Extent: matrix.Vec3{.1, .4, .5}}
	d := localShadowDamage{boxes: []geometry.AABB{box}}
	jobs := f.step(d)
	if len(jobs) == 0 || !jobs[0].damage.active {
		t.Fatal("resident face lost its repair bounds")
	}
	if len(jobs) != 1 || jobs[0].Offset != f.grid.Record(1)[27] || f.a.stats.Deferred != 1 || f.a.stats.Cached != 10 {
		t.Fatalf("wrong priority or unrelated damage: %+v", f.a.stats)
	}
	q := f.a.faces[localShadowKey{1, 0}].damage
	if !q.active || q.rect[0] >= 0 || q.rect[2] <= 0 || q.rect[0] < -.5 || q.rect[2] > .5 || q.depth < .9 || q.depth >= 1 {
		t.Fatalf("bad conservative bounds: %+v", q)
	}
	base := f.grid.Record(0)[27]
	if f.grid.Words[base+25] != floatWord(1) || f.grid.Words[base+26] != floatWord(1) {
		t.Fatal("lost valid tile outside damaged region")
	}
	// A second edit must not erase the unserviced first edit.
	d.boxes[0].Center[1] = 1.5
	f.step(d)
	u := f.a.faces[localShadowKey{1, 0}].damage
	if !u.active || u.rect[1] >= q.rect[1] || u.rect[3] < q.rect[3] {
		t.Fatalf("lost pending area: %+v -> %+v", q, u)
	}
	if j := f.step(localShadowDamage{}); len(j) != 1 || j[0].Offset != base || f.grid.Words[base+26] != 0 {
		t.Fatalf("did not recover after door stopped: %+v", j)
	}
	if len(f.step(localShadowDamage{})) != 0 {
		t.Fatal("repair did not restore cache")
	}
}

func TestLocalShadowHistoryAndStarvation(t *testing.T) {
	v := &RenderView{}
	f := newLocalShadowFixture(1, LightTypePoint)
	step := func() int {
		return len(f.step(f.a.damage(newRenderViewFrame(v), &RenderPassGroup{})))
	}
	if step() != 6 || step() != 0 {
		t.Fatal("expected six cold, then six cached faces")
	}
	b := geometry.AABB{Center: matrix.Vec3{3, 3, 0}, Extent: matrix.Vec3{.15, .15, .15}}
	v.InvalidateShadowBounds(b)
	if step() != 2 {
		t.Fatalf("seam damage missed neighbor: %+v", f.a.stats)
	}
	for range 17 {
		v.InvalidateShadowBounds(b)
	}
	if step() != 6 {
		t.Fatal("lost edit history should invalidate all faces")
	}
	f.a.budget = 1
	seen := map[uint32]bool{}
	for range 6 {
		f.lights.Lights[0].SetPosition(matrix.Vec3{matrix.Float(len(seen) + 1), 0, 0})
		j := f.step(localShadowDamage{})
		if len(j) != 1 || seen[j[0].Offset] {
			t.Fatalf("pending face starved, seen %v jobs %v", seen, j)
		}
		seen[j[0].Offset] = true
	}
}

func TestLocalShadowWarehouse(t *testing.T) {
	f := newLocalShadowFixture(512, LightTypePoint)
	for i := range 8 {
		f.lights.Lights[i].lightType = LightTypeSpot
	}
	for range 64 {
		f.step(localShadowDamage{})
	}
	if f.a.stats.Cached != 512*6-8*5 || f.a.stats.Deferred != 0 || f.a.stats.TileSize != 64 {
		t.Fatalf("lost warehouse coverage: %+v", f.a.stats)
	}
	if n := testing.AllocsPerRun(5, func() { f.step(localShadowDamage{}) }); n != 0 {
		t.Fatalf("unexpected allocations per steady frame: %g", n)
	}
	for i := range 16 {
		f.lights.Lights[i].SetPosition(matrix.Vec3{1, 0, 0})
	}
	if n := len(f.step(localShadowDamage{})); n != 56 {
		t.Fatalf("8 spots + 8 point lights must refresh 56 faces, got %d", n)
	}
}
