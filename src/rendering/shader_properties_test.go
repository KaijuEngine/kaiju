package rendering

import (
	"encoding/json"
	"math"
	"reflect"
	"slices"
	"testing"
	"unsafe"

	"kaijuengine.com/engine/assets"
	"kaijuengine.com/matrix"
)

func customProperties(t *testing.T) ShaderData {
	t.Helper()
	d := ShaderData{Name: "custom", LayoutVersion: ShaderLayoutVersion, LayoutGroups: []ShaderLayoutGroup{
		{Type: "Vertex", Layouts: []ShaderLayout{
			{Source: "in", Location: 8, Type: "mat4", Binding: -1},
			{Source: "in", Location: 12, Name: "Tint", Type: "vec4", Binding: -1},
			{Source: "in", Location: 13, Name: "Intensity", Type: "float", Binding: -1},
		}}, {Type: "Fragment"},
	}}
	if err := d.ResolveInstanceLayout(); err != nil {
		t.Fatal(err)
	}
	if err := d.resolveProperties(); err != nil {
		t.Fatal(err)
	}
	return d
}

func TestPropertyReflectionAndSerialization(t *testing.T) {
	binaries := map[string][]byte{"Vertex": stockStage(t, "basic.vert"), "Fragment": stockStage(t, "basic.frag")}
	d := ShaderData{Name: "custom"}
	if err := ReflectShader(&d, binaries); err != nil {
		t.Fatal(err)
	}
	if len(d.Properties) != 2 || d.Properties[0].ID != "loc12" || !d.Properties[0].Color || d.Properties[1].ID != "loc13" || d.Properties[1].Visible {
		t.Fatalf("expected custom color and hidden flags, got %+v", d.Properties)
	}
	d.Properties[0].Label = "Albedo"
	d.Properties[0].Default[1] = 0.5
	b, err := json.Marshal(d)
	if err != nil {
		t.Fatal(err)
	}
	var saved ShaderData
	if err := json.Unmarshal(b, &saved); err != nil {
		t.Fatal(err)
	}
	if err := ReflectShader(&saved, binaries); err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(saved.Properties, d.Properties) {
		t.Fatal("rebuild changed authored controls")
	}
	old := saved.Compile()
	saved.Properties[0].Default[1] = math.Inf(1)
	if err := ReflectShader(&saved, binaries); err == nil || old.Properties[0].Default[1] != 0.5 {
		t.Fatal("invalid default was accepted or changed the live schema")
	}
	for _, native := range []ShaderData{{Name: "basic"}, {Name: "custom", DrawInstanceData: "basic"}} {
		if err := ReflectShader(&native, binaries); err != nil || native.PropertyVersion != 0 || len(native.Properties) != 0 {
			t.Fatalf("registered draw gained dynamic properties: %v", err)
		}
	}
}

func TestPropertyDrawGroupsRequireMatchingRecordSize(t *testing.T) {
	data := customProperties(t)
	shader := NewShader(data.Compile())
	instance := shader.NewPropertyDrawInstance()
	mat, mesh := &Material{Shader: shader}, &Mesh{}
	group := NewDrawInstanceGroup(mesh, instance.Size(), nil)
	group.MaterialInstance = mat
	group.AddInstance(instance)
	sd := ShaderDraw{instanceGroups: []DrawInstanceGroup{group}}
	draw := Drawing{Material: mat, Mesh: mesh, ShaderData: shader.NewPropertyDrawInstance()}
	var draws Drawings
	if i := draws.matchGroup(&sd, &draw); i != 0 {
		t.Fatal("equal-sized instances should batch")
	}
	draw.ShaderData = &ShaderDataCombine{}
	if i := draws.matchGroup(&sd, &draw); i != -1 {
		t.Fatal("capture would read beyond the shorter instance record")
	}
}

func TestPropertyDrawDataCapture(t *testing.T) {
	data := customProperties(t)
	data.Properties[1].Default[0] = 0.5
	s := NewShader(data.Compile())
	a := s.NewPropertyDrawInstance()
	if a.Size() != 84 || a.DataChanged() {
		t.Fatal("unexpected initial record")
	}
	if err := a.SetProperty("loc12", []any{1, 0, 0, 1}); err != nil || !a.DataChanged() {
		t.Fatalf("set tint: %v", err)
	}
	b := ReflectDuplicateDrawInstance(a).(*PropertyDrawInstance)
	if err := b.SetProperty("loc12", matrix.Vec4{0, 0, 1, 1}); err != nil {
		t.Fatal(err)
	}
	if err := b.SetProperty("loc13", float32(0.25)); err != nil {
		t.Fatal(err)
	}
	b.ModelPtr().Translate(matrix.Vec3{1, 2, 3})
	if tint, ok := a.Property("loc12"); !ok || tint != matrix.ColorRed() {
		t.Fatalf("alias after duplicate: %v", tint)
	}
	group := NewDrawInstanceGroup(NewMesh("dynamic", testVerts(), []uint32{0, 1}), a.Size(), nil)
	group.MaterialInstance = &Material{Shader: s}
	group.AddInstance(a)
	group.AddInstance(b)
	group.AlterPadding(96)
	view := newRenderViewFrame(newRenderView(RenderViewOptions{}, 0))
	state := group.viewStateForView(view.Key())
	state.generatedSets = true
	state.instanceBuffer.size = 96
	state.instanceCapacity.Commit(2)
	var dst [2]struct {
		Model     gpuMat4
		Tint      matrix.Color
		Intensity float32
		Padding   [12]byte
	}
	state.rawData.byteMapping[0] = unsafe.Pointer(&dst[0])
	for _, capture := range []bool{false, true} {
		clear(dst[:])
		if capture {
			group.CaptureDataForView(LightsForRender{}, view)
		}
		group.UpdateDataForView(nil, 0, LightsForRender{}, view.Key())
		if dst[0].Model != packMat4(a.Model()) || dst[0].Tint != matrix.ColorRed() || dst[0].Intensity != 0.5 ||
			dst[1].Model != packMat4(b.Model()) || dst[1].Tint != matrix.ColorBlue() || dst[1].Intensity != 0.25 {
			t.Fatalf("wrong upload (capture=%v): %+v", capture, dst)
		}
	}
}

func TestPropertiesAcrossReload(t *testing.T) {
	d := customProperties(t)
	cache := NewShaderCache(nil, assets.NewMockDB(nil))
	s, _ := cache.Shader(d.Compile())
	draw := s.NewPropertyDrawInstance()
	if err := draw.SetProperty("loc13", 2); err != nil {
		t.Fatal(err)
	}
	rev := draw.PropertyRevision()
	inputs := d.LayoutGroups[0].Layouts
	d.LayoutGroups[0].Layouts = inputs[:2]
	inputs[1].Name = ""
	d.Properties[0].Label = "Surface color"
	d.Properties[0].Color = false
	d.Properties[1].Default[0] = 1
	rebuild := func() {
		t.Helper()
		if err := d.ResolveInstanceLayout(); err != nil {
			t.Fatal(err)
		}
		if err := d.resolveProperties(); err != nil {
			t.Fatal(err)
		}
		if err := cache.ValidateReload(d.Compile()); err != nil {
			t.Fatal(err)
		}
		cache.ReloadShader(d.Compile())
	}
	rebuild()
	p := draw.Properties()
	if draw.PropertyRevision() == rev || p[0].Label != "Surface color" || p[1].Active || draw.Size() != 84 {
		t.Fatalf("live metadata: %+v", p)
	}
	if tint, _ := draw.Property("loc12"); tint != (matrix.Vec4{1, 1, 1, 1}) {
		t.Fatalf("color toggle lost tint: %v", tint)
	}
	if n, _ := s.NewPropertyDrawInstance().Property("loc13"); n != float32(1) {
		t.Fatalf("new default %v", n)
	}
	d.LayoutGroups[0].Layouts = inputs
	inputs[2].Name = "renamed"
	rebuild()
	if n, _ := draw.Property("loc13"); n != float32(2) || !draw.Properties()[1].Active {
		t.Fatalf("lost inactive property: %v", n)
	}
	// A failed render-thread reload must never publish its inspector schema.
	cache.pendingShaders = nil
	s.RenderId.graphicsPipeline.Handle = testReadyMeshID().vertexBuffer.Handle
	rev = draw.PropertyRevision()
	next := d.Compile()
	next.Vertex = "missing"
	next.Properties[0].Label = "Unpublished"
	cache.ReloadShader(next)
	cache.CreatePending()
	if draw.PropertyRevision() != rev || draw.Properties()[0].Label != "Surface color" {
		t.Fatal("failed pipeline replacement changed live controls")
	}
	inputs[2].Type = "int"
	if err := d.ResolveInstanceLayout(); err == nil {
		t.Fatal("accepted incompatible live input")
	}
}

func TestPropertyValidation(t *testing.T) {
	d := customProperties(t)
	for _, mutate := range []func(*ShaderDataCompiled){
		func(data *ShaderDataCompiled) { data.Properties[0].ID = "loc8" },
		func(data *ShaderDataCompiled) { data.Properties[0].Type = "float" },
		func(data *ShaderDataCompiled) { data.Properties[1].Color = true },
		func(data *ShaderDataCompiled) { data.Properties[0].Default = []float64{0, 1} },
		func(data *ShaderDataCompiled) { data.Properties = append(data.Properties, data.Properties[0]) },
		func(data *ShaderDataCompiled) {
			data.InstanceLayout = &ShaderInstanceLayout{Stride: math.MaxUint32 - 3}
		},
		func(data *ShaderDataCompiled) { data.Properties[0].Active = false },
		func(data *ShaderDataCompiled) { data.PropertyVersion++ },
	} {
		sd := d.Compile()
		mutate(&sd)
		if _, err := NewPropertyDrawInstance(sd); err == nil {
			t.Fatalf("accepted corrupt schema %+v", sd.Properties)
		}
	}
	draw, err := NewPropertyDrawInstance(d.Compile())
	if err != nil {
		t.Fatal(err)
	}
	before := slices.Clone(draw.record)
	for _, bad := range []any{nil, []any{0, nil, 0, 0}, []any{1, 2, 3}, []any{1, 2, 3, math.NaN()}, []float64{0, 1, 0, math.MaxFloat64}, "blue"} {
		if err := draw.SetProperty("loc12", bad); err == nil || !slices.Equal(draw.record, before) || draw.DataChanged() {
			t.Fatalf("invalid edit %+v", bad)
		}
	}
	for _, tc := range []struct {
		typ              string
		value, want, bad any
	}{
		{"int", math.MinInt32, int32(math.MinInt32), 1.2},
		{"uint", float64(math.MaxUint32), uint32(math.MaxUint32), -1},
		{"vec2", []float64{2, 3}, matrix.Vec2{2, 3}, []int{1, 2, 3}},
		{"vec3", []any{2, 3, 4}, matrix.Vec3{2, 3, 4}, []any{0, true, 0}},
		{"vec4", matrix.ColorRed(), matrix.Vec4{1, 0, 0, 1}, 0.1},
	} {
		p := ShaderProperty{Type: tc.typ}
		if v, err := p.Value(tc.value); err != nil || v != tc.want {
			t.Errorf("%s = %v, %v", tc.typ, v, err)
		}
		if _, err := p.Value(tc.bad); err == nil {
			t.Errorf("%s accepted %v", tc.typ, tc.bad)
		}
	}
}
