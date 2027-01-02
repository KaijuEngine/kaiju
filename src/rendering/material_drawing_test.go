/******************************************************************************/
/* material_drawing_test.go                                                   */
/******************************************************************************/
/* MIT License, Copyright (c) 2015-present Brent Farris, (John 4:13-14)       */
/******************************************************************************/

package rendering

import (
	"slices"
	"testing"
	"weak"

	"kaijuengine.com/rendering/textures"
)

func TestMaterialIsTransparent(t *testing.T) {
	if !(&Material{Id: "ui_transparent"}).IsTransparent() {
		t.Fatalf("expected transparent suffix")
	}
	if (&Material{Id: "transparent_ui"}).IsTransparent() {
		t.Fatalf("suffix check should require _transparent")
	}
}

func TestMaterialSelectRoot(t *testing.T) {
	root := &Material{Id: "root"}
	child := &Material{Id: "child", Root: weak.Make(root)}
	if child.SelectRoot() != root {
		t.Fatalf("child should select root")
	}
	if root.SelectRoot() != root {
		t.Fatalf("root should select itself")
	}
}

func TestMaterialCreateInstance(t *testing.T) {
	root := &Material{Id: "root", Instances: make(map[MaterialInstanceKey]*Material)}
	textures := []*Texture{{Key: "a"}, {Key: "b"}}
	inst := root.CreateInstance(textures)
	if inst == root {
		t.Fatalf("CreateInstance should create a copy")
	}
	if inst.Root.Value() != root {
		t.Fatalf("instance root was not set")
	}
	if inst.Instances != nil {
		t.Fatalf("instances should not keep their own cache map")
	}
	if len(inst.Textures) != len(textures) || inst.Textures[0] != textures[0] {
		t.Fatalf("textures were not copied")
	}
	textures[0] = &Texture{Key: "changed"}
	if inst.Textures[0].Key != "a" {
		t.Fatalf("texture slice should be cloned")
	}
	if got := root.CreateInstance(inst.Textures); got != inst {
		t.Fatalf("same texture objects should reuse instance")
	}
	if got := root.CreateInstance([]*Texture{{Key: "a"}, {Key: "b"}}); got == inst {
		t.Fatalf("recreated texture objects with the same keys should get a fresh instance")
	}
}

func TestMaterialCreateInstanceWithPrepass(t *testing.T) {
	prepass := &Material{Id: "prepass", Instances: make(map[MaterialInstanceKey]*Material)}
	root := &Material{Id: "root", Instances: make(map[MaterialInstanceKey]*Material), PrepassMaterial: weak.Make(prepass)}
	tex := []*Texture{{Key: "a"}}
	inst := root.CreateInstance(tex)
	if inst.PrepassMaterial.Value() == nil {
		t.Fatalf("prepass instance was not created")
	}
	if inst.PrepassMaterial.Value() == prepass {
		t.Fatalf("prepass should point at a matching instance, not the root prepass")
	}
	if inst.PrepassMaterial.Value().Root.Value() != prepass {
		t.Fatalf("prepass instance root was not set")
	}
}

func TestMaterialInstanceCacheRetainsTextureIdentity(t *testing.T) {
	prepass := &Material{Id: "depth"}
	root := &Material{Id: "pbr", PrepassMaterial: weak.Make(prepass)}
	textures := []*Texture{{Key: "stone"}, {Key: "stone"}, {Key: "roughness"}, {Key: "emission"}}
	reversed := []*Texture{textures[1], textures[0], textures[2], textures[3]}
	a, b := root.CreateInstance(textures), root.CreateInstance(reversed)
	if a == b || a.PrepassMaterial.Value() == b.PrepassMaterial.Value() {
		t.Fatal("distinct texture slots with matching names shared an instance")
	}
	textures[0].Key = "renamed"
	if n := testing.AllocsPerRun(200, func() {
		if a.CreateInstance(reversed) != b || root.CreateInstance(textures) != a {
			t.Fatal("material cache failed to retain instances after texture rename")
		}
	}); n != 0 {
		t.Fatalf("warmed material lookup allocated %g times", n)
	}
	// Replacing an instance's textures must not return stale bindings.
	a.Textures[0] = textures[1]
	if fresh := root.CreateInstance(textures); fresh == a || fresh.Textures[0] != textures[0] {
		t.Fatal("reused an instance with different texture bindings")
	}
}

func TestMaterialTextureDataFilterToVK(t *testing.T) {
	cases := []struct {
		filter string
		want   textures.Filter
	}{
		{"Nearest", textures.TextureFilterNearest},
		{"Linear", textures.TextureFilterLinear},
		{"CubicImg", textures.TextureFilterLinear},
		{"", textures.TextureFilterLinear},
		{"bad", textures.TextureFilterLinear},
	}
	for _, c := range cases {
		if got := (&MaterialTextureData{Filter: c.filter}).FilterToVK(); got != c.want {
			t.Fatalf("FilterToVK(%q) = %v, want %v", c.filter, got, c.want)
		}
	}
}

func TestDrawingIsValid(t *testing.T) {
	if !(&Drawing{Material: &Material{}}).IsValid() {
		t.Fatalf("drawing with material should be valid")
	}
	if (&Drawing{}).IsValid() {
		t.Fatalf("drawing without material should be invalid")
	}
}

func TestNewDrawings(t *testing.T) {
	drawings := NewDrawings()
	if drawings.HasDrawings() || len(drawings.backDraws) != 0 || len(drawings.renderPassGroups) != 0 {
		t.Fatalf("new drawings should be empty: %+v", &drawings)
	}
}

func TestDrawingsAddDrawing(t *testing.T) {
	prepass := &Material{}
	mat := &Material{PrepassMaterial: weak.Make(prepass)}
	mesh := NewMesh("mesh", testVerts(), []uint32{0, 1})
	drawings := NewDrawings()
	valid := Drawing{Material: mat, Mesh: mesh, ShaderData: newTestDrawInstance()}
	drawings.AddDrawing(valid)
	if len(drawings.backDraws) != 2 {
		t.Fatalf("prepass should add two pending drawings, got %d", len(drawings.backDraws))
	}
	if drawings.backDraws[0].Material != prepass || drawings.backDraws[1].Material != mat {
		t.Fatalf("unexpected pending materials")
	}
	for _, tc := range []struct {
		invalid Drawing
		want    string
	}{
		{Drawing{Material: mat, ShaderData: newTestDrawInstance()}, "drawing requires a mesh"},
		{Drawing{Mesh: mesh, ShaderData: newTestDrawInstance()}, "drawing requires a material"},
	} {
		if got := assertPanics(t, func() { drawings.AddDrawing(tc.invalid) }); got != tc.want {
			t.Errorf("AddDrawing panic = %v, want %q", got, tc.want)
		}
		if got := assertPanics(t, func() { drawings.AddDrawings([]Drawing{valid, tc.invalid}) }); got != tc.want {
			t.Errorf("AddDrawings panic = %v, want %q", got, tc.want)
		}
		if len(drawings.backDraws) != 2 {
			t.Fatalf("rejected submission changed the pending queue, got %d drawings", len(drawings.backDraws))
		}
	}
}

func TestDrawingsPreparePendingGroups(t *testing.T) {
	rp := &RenderPass{}
	mat := &Material{renderPass: rp, Instances: make(map[MaterialInstanceKey]*Material), Textures: []*Texture{{Key: "t"}}}
	mesh := NewMesh("mesh", testVerts(), []uint32{0, 1})
	drawings := NewDrawings()
	drawings.AddDrawing(Drawing{Material: mat, Mesh: mesh, ShaderData: newTestDrawInstance(), Sort: 5})
	drawings.AddDrawing(Drawing{Material: mat, Mesh: mesh, ShaderData: newTestDrawInstance(), Sort: 5})
	drawings.PreparePending(0)
	if len(drawings.backDraws) != 0 {
		t.Fatalf("pending drawings were not cleared")
	}
	if !drawings.HasDrawings() || len(drawings.renderPassGroups) != 1 {
		t.Fatalf("render pass group was not created")
	}
	group := drawings.renderPassGroups[0]
	if group.renderPass != rp || len(group.draws) != 1 || len(group.draws[0].instanceGroups) != 1 {
		t.Fatalf("unexpected grouping: %+v", group)
	}
	instances := group.draws[0].instanceGroups[0]
	if instances.Mesh != mesh || len(instances.Instances) != 2 || instances.sort != 5 ||
		instances.MaterialInstance.Textures[0].Key != "t" {
		t.Fatalf("unexpected instance group: %+v", instances)
	}
}

func TestPassPlanStableOrderAndGrowth(t *testing.T) {
	d := NewDrawings()
	mesh := NewMesh("mesh", testVerts(), []uint32{0, 1})
	add := func(name string, order int) {
		rp := &RenderPass{construction: RenderPassDataCompiled{Name: name, Sort: order}}
		d.AddDrawing(Drawing{Material: &Material{renderPass: rp}, Mesh: mesh, ShaderData: newTestDrawInstance()})
	}
	add("opaque", 3)
	add("light_offscreen_csm1", 1)
	d.PreparePending(0)
	add("overlay", 3)
	add("light_offscreen", 0)
	d.PreparePending(0)
	want := []passStep{{3, true, 0}, {1, true, 1}, {0, false, -1}, {2, false, -1}}
	if !slices.Equal(d.plan, want) {
		t.Fatalf("got pass plan %+v, want %+v", d.plan, want)
	}
	if n := testing.AllocsPerRun(100, func() { d.PreparePending(0) }); n != 0 {
		t.Fatalf("unchanged pass plan allocated %g times", n)
	}
}

func TestDrawingsClear(t *testing.T) {
	rp := &RenderPass{}
	mat := &Material{renderPass: rp, Instances: make(map[MaterialInstanceKey]*Material)}
	mesh := NewMesh("mesh", testVerts(), []uint32{0, 1})
	inst := newTestDrawInstance()
	drawings := NewDrawings()
	drawings.AddDrawing(Drawing{Material: mat, Mesh: mesh, ShaderData: inst})
	drawings.PreparePending(0)
	drawings.Clear()
	if !inst.IsDestroyed() {
		t.Fatalf("Clear should destroy draw instances")
	}
	if len(drawings.renderPassGroups) != 1 {
		t.Fatalf("Clear should keep render pass groups")
	}
}

func assertPanics(t *testing.T, fn func()) (value any) {
	t.Helper()
	defer func() { value = recover() }()
	fn()
	t.Fatal("expected panic")
	return nil
}
