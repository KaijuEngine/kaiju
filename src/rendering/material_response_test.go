package rendering

import (
	"kaijuengine.com/materials"
	"kaijuengine.com/matrix"
	"math"
	"testing"
)

func responseShader(t testing.TB) *ShaderData {
	t.Helper()
	data := parameterShader(t)
	track := func(id, mode string, end ...matrix.Float) materials.ResponseTrack {
		return materials.ResponseTrack{Parameter: id, Keys: []materials.ResponseKey{{Value: make([]matrix.Float, len(end))}, {Position: 1, Mode: mode, Value: end}}}
	}
	data.Responses = []Response{
		{ID: "power", Type: "float", Range: &[2]matrix.Float{0, 100}, Tracks: []materials.ResponseTrack{
			track("charge", "linear", 4), track("speed", "smooth", 4, 8), track("normal", "linear", 2, 4, 6), track("data", "linear", 8, 6, 4, 2),
			track("glow.tint", "smooth", 1, 0, 0), track("phase-n", "step", 3), track("enabled", "step", 1),
		}},
		{ID: "isFrozen", Type: "bool", Tracks: []materials.ResponseTrack{track("frost", "step", 1)}},
	}
	return data
}

func BenchmarkResponseSevenTracks(b *testing.B) {
	d := NewShader(responseShader(b).Compile()).NewPropertyDrawInstance()
	h, err := d.Response("power")
	if err != nil {
		b.Fatal(err)
	}
	x := matrix.Float(0)
	b.ReportAllocs()
	for b.Loop() {
		x++
		if x > 100 {
			x = 0
		}
		if err := h.Set(x); err != nil {
			b.Fatal(err)
		}
	}
}

func TestResponseInstanceReloadAndOwnership(t *testing.T) {
	data := responseShader(t)
	shader := NewShader(data.Compile())
	parent := shader.NewPropertyDrawInstance()
	if parent == nil {
		t.Fatal("invalid schema")
	}
	d := parent.NewChild()
	must := func(err error) {
		t.Helper()
		if err != nil {
			t.Fatal(err)
		}
	}
	must(parent.SetFloat("charge", .75))
	must(d.SetVec2("speed", matrix.Vec2{1, 1}))
	input, err := d.Response("power")
	must(err)
	if input.SetBool(true) == nil || input.SetInt(1) == nil || input.Set(matrix.Float(math.NaN())) == nil {
		t.Fatal("accepted invalid input")
	}
	must(input.Set(50))
	expectParameter(t, d, "charge", float32(2))
	expectParameter(t, d, "speed", matrix.Vec2{2, 4})
	expectParameter(t, d, "normal", matrix.Vec3{1, 2, 3})
	expectParameter(t, d, "data", matrix.Vec4{4, 3, 2, 1})
	expectParameter(t, d, "phase-n", int32(0))
	expectParameter(t, d, "enabled", uint32(0))
	must(input.Set(101))
	expectParameter(t, d, "phase-n", int32(3))
	expectParameter(t, d, "enabled", uint32(1))
	expectParameter(t, d, "glow.tint", matrix.ColorRed())
	x := matrix.Float(0)
	if n := testing.AllocsPerRun(500, func() {
		x = 100 - x
		if err := input.Set(x); err != nil {
			panic(err)
		}
	}); n != 0 {
		t.Fatalf("%v allocs/update", n)
	}
	ice, err := d.Response("isFrozen")
	must(err)
	must(ice.SetBool(true))
	expectParameter(t, d, "frost", float32(1))
	if ice.Set(.1) == nil {
		t.Fatal("accepted fractional boolean")
	}
	must(ice.Reset())
	data.Responses[1].Type = "int"
	shader.Reload(data.Compile())
	if ice.SetBool(true) == nil {
		t.Fatal("stale boolean response handle")
	}
	counter, err := d.Response("isFrozen")
	must(err)
	must(counter.SetInt(1))
	expectParameter(t, d, "frost", float32(1))
	must(counter.Reset())
	must(parent.SetFloat("charge", .9))
	data.Responses[0].Tracks = data.Responses[0].Tracks[:1]
	data.Responses[0].Tracks[0].Keys[1].Value[0] = 2
	shader.Reload(data.Compile())
	must(input.Set(50))
	expectParameter(t, d, "speed", matrix.Vec2{1, 1})
	expectParameter(t, d, "charge", float32(1))
	must(input.Reset())
	expectParameter(t, d, "charge", float32(.9))
	if d.PropertyOverridden("charge") || !d.PropertyOverridden("speed") {
		t.Fatal("inheritance lost")
	}
	must(input.Set(50))
	must(d.SetFloat("charge", 8))
	must(input.Reset())
	expectParameter(t, d, "charge", float32(8))
	must(input.Set(50))
	data.Responses = nil
	shader.Reload(data.Compile())
	if input.Set(20) == nil {
		t.Fatal("stale response")
	}
	expectParameter(t, d, "charge", float32(8))
}
