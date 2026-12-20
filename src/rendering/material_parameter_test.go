package rendering

import (
	"math"
	"slices"
	"testing"
	"unsafe"

	"kaijuengine.com/matrix"
)

func parameterShader(t testing.TB) *ShaderData {
	t.Helper()
	d := ShaderData{Name: "material/parameters", LayoutVersion: ShaderLayoutVersion,
		LayoutGroups: []ShaderLayoutGroup{{Type: "Vertex"}, {Type: "Fragment"}},
	}
	fields := []struct{ id, typ string }{
		{"charge", "float"}, {"frost", "float"}, {"glow.tint", "vec3"}, {"enabled", "uint"},
		{"phase-n", "int"}, {"mask", "uint"}, {"speed", "vec2"}, {"normal", "vec3"}, {"data", "vec4"},
		{"basis[0]", "vec3"}, {"basis[1]", "vec3"}, {"basis[2]", "vec3"},
		{"world[0]", "vec4"}, {"world[1]", "vec4"}, {"world[2]", "vec4"}, {"world[3]", "vec4"},
	}
	for i, f := range fields {
		v := &d.LayoutGroups[0]
		v.Layouts = append(v.Layouts, ShaderLayout{Source: "in", Location: i + 12, Type: f.typ, Binding: -1})
		d.Properties = append(d.Properties, ShaderProperty{
			ID: f.id, Location: uint32(i + 12), Label: f.id, Type: f.typ, Default: make([]float64, propertyWidth(f.typ)),
			Parameter: true, Boolean: f.id == "enabled", Color: f.id == "glow.tint",
		})
	}
	if err := d.ResolveInstanceLayout(); err != nil {
		t.Fatal(err)
	}
	if err := d.resolveProperties(); err != nil {
		t.Fatal(err)
	}
	return &d
}

func expectParameter(t *testing.T, d *PropertyDrawInstance, id string, want any) {
	t.Helper()
	if got, ok := d.Property(id); !ok || got != want {
		t.Fatalf("%s = %v, want %v", id, got, want)
	}
}

func TestMaterialParameterWrites(t *testing.T) {
	d := NewShader(parameterShader(t).Compile()).NewPropertyDrawInstance()
	basis := matrix.Mat3{1, 2, 3, 4, 5, 6, 7, 8, 9}
	world := matrix.Mat4{1, 2, 3, 4, 5, 6, 7, 8, 9, 10, 11, 12, 13, 14, 15, 16}
	for _, err := range []error{
		d.SetFloat("charge", 0.5), d.SetInt("phase-n", math.MinInt32), d.SetUint("mask", math.MaxUint32),
		d.SetBool("enabled", true), d.SetColor("glow.tint", matrix.Color{1, 0, 0, 0.3}),
		d.SetVec2("speed", matrix.Vec2{4, 5}), d.SetVec3("normal", matrix.Vec3{1, 0, 0}), d.SetVec4("data", matrix.Vec4{2, 3, 4, 5}),
		d.SetMat3("basis", basis), d.SetMat4("world", world),
	} {
		if err != nil {
			t.Fatal(err)
		}
	}
	expectParameter(t, d, "charge", float32(0.5))
	expectParameter(t, d, "phase-n", int32(math.MinInt32))
	expectParameter(t, d, "mask", uint32(math.MaxUint32))
	expectParameter(t, d, "enabled", uint32(1))
	expectParameter(t, d, "glow.tint", matrix.ColorRed())
	expectParameter(t, d, "speed", matrix.Vec2{4, 5})
	expectParameter(t, d, "normal", matrix.Vec3{1, 0, 0})
	expectParameter(t, d, "data", matrix.Vec4{2, 3, 4, 5})
	expectParameter(t, d, "basis[2]", matrix.Vec3{7, 8, 9})
	expectParameter(t, d, "world[3]", matrix.Vec4{13, 14, 15, 16})
	if d.InstanceBoundDataSize() != 0 || d.UpdateBoundData() || d.BoundDataPointer() != nil || d.SkinningHeader() != nil {
		t.Fatal("static shader allocated bones")
	}
	vals := unsafe.Slice((*uint32)(d.DataPointer()), d.Size()/4)
	if vals[16] != math.Float32bits(0.5) || vals[21] != 1 || vals[22] != 0x80000000 || vals[23] != 0xffffffff {
		t.Fatalf("incorrect GPU bytes %x", vals[16:24])
	}
	before := slices.Clone(d.record)
	world[1] = 9
	world[15] = matrix.Float(math.NaN())
	d.ClearDataChanged()
	var zero Parameter[matrix.Float]
	for i, err := range []error{
		d.SetFloat("missing", 1), d.SetFloat("charge", matrix.Float(math.Inf(1))), d.SetMat4("world", world),
		d.SetColor("normal", matrix.ColorBlue()), d.SetVec3("glow.tint", matrix.Vec3One()),
		d.SetBool("mask", true), d.SetUint("enabled", 3), d.SetProperty("enabled", 2),
		d.SetInt("charge", 1), d.ResetProperty("missing"), zero.Set(1),
	} {
		if err == nil || d.DataChanged() || !slices.Equal(before, d.record) {
			t.Fatalf("invalid parameter write %d accepted or partially applied", i)
		}
	}
}

func TestMaterialInheritanceAndReload(t *testing.T) {
	schema := parameterShader(t)
	s := NewShader(schema.Compile())
	root := s.NewPropertyDrawInstance()
	child := root.NewChild()
	grand := child.NewChild()
	handle, err := root.FloatParameter("charge")
	if err != nil {
		t.Fatal(err)
	}
	// An intentional override equal to the inherited value still pins it.
	if err := child.SetFloat("charge", 0); err != nil || !child.PropertyOverridden("charge") {
		t.Fatal(err)
	}
	if err := handle.Set(1); err != nil {
		t.Fatal(err)
	}
	expectParameter(t, grand, "charge", float32(0))
	if err := child.ResetProperty("charge"); err != nil || child.PropertyOverridden("charge") {
		t.Fatal(err)
	}
	expectParameter(t, grand, "charge", float32(1))
	if err := child.SetFloat("frost", 0.8); err != nil {
		t.Fatal(err)
	}
	dupe := ReflectDuplicateDrawInstance(child).(*PropertyDrawInstance)
	if err := dupe.ResetProperty("frost"); err != nil || !child.PropertyOverridden("frost") {
		t.Fatal("duplicate shared the original's override mask")
	}
	sibling := root.NewChild()
	prev := grand.DataPointer()
	// Identical ABI, but the parameters move between slots and the default changes.
	schema.Properties[0].ID, schema.Properties[1].ID = "frost", "charge"
	schema.Properties[0].Default[0] = 0.2
	slices.Reverse(schema.Properties)
	s.Reload(schema.Compile())
	if prev != grand.DataPointer() {
		t.Fatal("reload replaced the live record")
	}
	expectParameter(t, grand, "charge", float32(1))
	expectParameter(t, grand, "frost", float32(0.8))
	expectParameter(t, sibling, "frost", float32(0.2))
	expectParameter(t, dupe, "frost", float32(0.2))
	if err := handle.Set(0.75); err != nil {
		t.Fatal(err)
	}
	vals := unsafe.Slice((*float32)(grand.DataPointer()), grand.Size()/4)
	if vals[16] != 0.8 || vals[17] != 0.75 {
		t.Fatalf("reload used stale offsets: %v", vals[16:18])
	}
	schema.Properties[len(schema.Properties)-2].ID = "other"
	s.Reload(schema.Compile())
	if err := handle.Set(0.25); err == nil {
		t.Fatal("handle edited a replacement field")
	}
	expectParameter(t, grand, "other", float32(0))
}

func TestMaterialParameterValidation(t *testing.T) {
	for _, invalidate := range []func([]ShaderProperty){
		func(p []ShaderProperty) { p[0].ID = "" },
		func(p []ShaderProperty) { p[0].ID = "column[4]" },
		func(p []ShaderProperty) { p[0].ID = p[1].ID },
		func(p []ShaderProperty) { p[0].Boolean = true },
		func(p []ShaderProperty) { p[3].Default[0] = 2 },
		func(p []ShaderProperty) { p[2].Default = []float64{0, 0, 0, 1} },
	} {
		data := parameterShader(t)
		invalidate(data.Properties)
		if _, err := NewPropertyDrawInstance(data.Compile()); err == nil {
			t.Fatalf("accepted invalid schema %v", data.Properties)
		}
	}
}

func TestMaterialParameterConcurrentPublication(t *testing.T) {
	data := parameterShader(t)
	s := NewShader(data.Compile())
	d := s.NewPropertyDrawInstance()
	h, err := d.FloatParameter("charge")
	if err != nil {
		t.Fatal(err)
	}
	child := d.NewChild()
	done := make(chan struct{})
	// Publication occurs on the rendering thread. Only the gameplay thread
	// reads and writes a particular instance or its inherited property tree.
	go func() {
		defer close(done)
		for i := range 100 {
			data.Properties[1].Default[0] = float64(i)
			data.Properties[0].ID, data.Properties[1].ID = data.Properties[1].ID, data.Properties[0].ID
			s.Reload(data.Compile())
		}
	}()
	for i := range 1000 {
		if err := h.Set(matrix.Float(i)); err != nil {
			t.Fatal(err)
		}
		child.DataPointer()
		expectParameter(t, child, "charge", float32(i))
	}
	<-done
	expectParameter(t, child, "charge", float32(999))
	expectParameter(t, child, "frost", float32(99))
}

func TestMaterialSkinnedRecord(t *testing.T) {
	var data ShaderData
	data.Name = "material/skin"
	if err := ReflectShader(&data, map[string][]byte{"Vertex": stockStage(t, "basic_skinned.vert"), "Fragment": stockStage(t, "basic.frag")}); err != nil {
		t.Fatal(err)
	}
	shader := NewShader(data.Compile())
	d := shader.NewPropertyDrawInstance()
	if d == nil || d.SkinningHeader() == nil || d.InstanceBoundDataSize() != 0 {
		t.Fatal("unbound joint record")
	}
	h := d.SkinningHeader()
	h.CreateBones([]int32{7})
	joints := func() []gpuMat4 { return unsafe.Slice((*gpuMat4)(d.BoundDataPointer()), 1) }
	if joints()[0] != packMat4(matrix.Mat4Identity()) {
		t.Fatal("uninitialized skin should render at rest")
	}
	bone := h.FindBone(7)
	bone.Transform.SetupRawTransform()
	bone.Transform.SetPosition(matrix.Vec3{1, 2, 3})
	bone.Skin = matrix.Mat4Identity()
	if !d.UpdateBoundData() || joints()[0] != packMat4(bone.Transform.WorldMatrix()) {
		t.Fatal("joint pose was not uploaded")
	}
	copy := ReflectDuplicateDrawInstance(d).(*PropertyDrawInstance)
	if copy.BoundDataPointer() == d.BoundDataPointer() || !slices.Equal(copy.SkinningHeader().jointTransforms, h.jointTransforms) || d.NewChild().SkinningHeader() == h {
		t.Fatal("unexpectedly shared skeleton or lost pose")
	}
	ids := make([]int32, 513)
	for i := range ids {
		ids[i] = int32(i)
	}
	h.CreateBones(ids)
	last := h.FindBone(512)
	last.Transform.SetupRawTransform()
	last.Transform.SetPosition(matrix.Vec3{4, 5, 6})
	last.Skin = matrix.Mat4Identity()
	if !d.UpdateBoundData() || d.InstanceBoundDataSize() != len(ids)*mat4Size ||
		unsafe.Slice((*gpuMat4)(d.BoundDataPointer()), len(ids))[512] != packMat4(last.Transform.WorldMatrix()) {
		t.Fatal("last joint pose missing from the GPU record")
	}
}

func TestResolvedParameterAllocs(t *testing.T) {
	d := NewShader(parameterShader(t).Compile()).NewPropertyDrawInstance()
	p, _ := d.FloatParameter("charge")
	m, _ := d.Mat4Parameter("world")
	color, _ := d.ColorParameter("glow.tint")
	var n matrix.Float
	if allocs := testing.AllocsPerRun(1000, func() {
		n++
		if p.Set(n) != nil || m.Set(matrix.Mat4{n, n}) != nil || color.Set(matrix.Color{float32(n), 1, 1, 1}) != nil {
			t.Fatal("set")
		}
		d.DataPointer()
	}); allocs != 0 {
		t.Fatalf("parameter update and upload: %f allocations", allocs)
	}
}

func BenchmarkMaterialResolvedFloat(b *testing.B) {
	d := NewShader(parameterShader(b).Compile()).NewPropertyDrawInstance()
	p, err := d.FloatParameter("charge")
	if err != nil {
		b.Fatal(err)
	}
	var n matrix.Float
	b.ReportAllocs()
	for b.Loop() {
		n++
		if err := p.Set(n); err != nil {
			b.Fatal(err)
		}
	}
}
