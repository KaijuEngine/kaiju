package engine_entity_data_material

import (
	"os/exec"
	"reflect"
	"testing"

	"kaijuengine.com/engine"
	"kaijuengine.com/engine/encoding/pod"
	"kaijuengine.com/materials"
	"kaijuengine.com/matrix"
	"kaijuengine.com/rendering"
	"kaijuengine.com/rendering/materialbuild"
)

func TestResponseInputReaders(t *testing.T) {
	type Counter uint8
	type Flag bool
	for _, value := range []any{Counter(1), Flag(true), float32(1), float64(1), int(1), int8(1), int16(1), int32(1), int64(1), uint(1), uint8(1), uint16(1), uint32(1), uint64(1)} {
		v := reflect.New(reflect.TypeOf(value)).Elem()
		read := fieldSampler(v)
		if read == nil || read() != 0 {
			t.Fatalf("bad initial %T", value)
		}
		v.Set(reflect.ValueOf(value))
		if read() != 1 {
			t.Fatalf("stale %T", value)
		}
	}
	if fieldSampler(reflect.Value{}) != nil || fieldSampler(reflect.ValueOf(new(string)).Elem()) != nil {
		t.Fatal("invalid source")
	}
}

type sourceData struct {
	Power float32 `field:"energy"`
}

func responseFixture(t testing.TB) (*engine.Host, *engine.Entity, *sourceData, *MaterialResponse, *rendering.PropertyDrawInstance, *rendering.Shader, rendering.ShaderData) {
	t.Helper()
	if _, err := exec.LookPath("glslc"); err != nil {
		t.Skip("Vulkan SDK required")
	}
	d := materials.New("Binding", materials.DomainUnlit)
	d.Parameters = []materials.Parameter{{ID: "tint", Type: materials.Color, Default: []matrix.Float{1, 0, 0}}}
	d.Nodes = []materials.Node{{ID: "tint", Op: "param", Ref: "tint"}}
	d.Outputs["color"] = "tint"
	data, err := materialbuild.Build(t.Context(), d, materialbuild.Options{ID: "response", IncludeDir: "../../editor/editor_embedded_content/editor_content/renderer/src"})
	if err != nil {
		t.Fatal(err)
	}
	sd := data.Program.Surface.Shader
	sd.Responses = []materials.Response{{ID: "power", Type: "float", Tracks: []materials.ResponseTrack{{Parameter: "tint", Keys: []materials.ResponseKey{
		{Position: 0, Value: []matrix.Float{1, 0, 0}}, {Position: 1, Mode: "linear", Value: []matrix.Float{0, 0, 1}},
	}}}}}
	shader := rendering.NewShader(sd.Compile())
	draw := shader.NewPropertyDrawInstance()
	if err := draw.SetColor("tint", matrix.ColorGreen()); err != nil {
		t.Fatal(err)
	}
	h := &engine.Host{Updater: engine.NewUpdater(), LateUpdater: engine.NewUpdater()}
	h.WorkGroup().Init()
	h.FixedClock().SetFixedTimeStep(.1)
	e := h.NewEntity()
	e.StoreShaderData(draw)
	source := engine.AddComponent(e, sourceData{Power: 100})
	b := Binding{Response: "power", Component: pod.QualifiedNameForLayout(sourceData{}), Field: "energy", Range: &[2]matrix.Float{0, 100}}
	links, err := Update("", b, false)
	if err != nil {
		t.Fatal(err)
	}
	driver := engine.AddComponent(e, MaterialResponse{Bindings: links})
	return h, e, source, driver, draw, shader, sd
}

func BenchmarkResponseComponent(b *testing.B) {
	h, e, source, driver, _, _, _ := responseFixture(b)
	h.AdvanceSimulation(.01)
	ctx := engine.Context{Host: h, Entity: e}
	b.ReportAllocs()
	for b.Loop() {
		source.Power++
		if source.Power > 100 {
			source.Power = 0
		}
		driver.LateUpdate(ctx, .01)
	}
}

func TestResponseComponentLifecycle(t *testing.T) {
	h, e, source, driver, draw, shader, sd := responseFixture(t)
	expect := func(want matrix.Color) {
		t.Helper()
		h.AdvanceSimulation(.01)
		value, ok := draw.Property("tint")
		if !ok || value != want {
			t.Fatalf("got %v expected %v", value, want)
		}
	}
	expect(matrix.ColorBlue())
	source.Power = 0
	expect(matrix.ColorRed())
	if allocs := testing.AllocsPerRun(100, func() { source.Power = 100 - source.Power; driver.LateUpdate(engine.Context{Host: h, Entity: e}, .01) }); allocs != 0 {
		t.Fatalf("%g allocations", allocs)
	}
	source.Power = 0
	dup := engine.AddComponent(e, sourceData{Power: 50})
	expect(matrix.ColorGreen())
	engine.RemoveComponent(e, dup)
	expect(matrix.ColorRed())
	ref := engine.RefComponentID(e, pod.QualifiedNameForLayout(sourceData{}))
	engine.RemoveComponent[sourceData](e)
	for range 4 {
		expect(matrix.ColorGreen())
		if _, ok := ref.Get(); ok {
			t.Fatal("removed source retained a live reference")
		}
	}
	engine.AddComponent(e, sourceData{Power: 100})
	expect(matrix.ColorBlue())
	shader.Reload(sd.Compile())
	expect(matrix.ColorBlue())
	engine.RemoveComponent[MaterialResponse](e)
	expect(matrix.ColorGreen())
}
