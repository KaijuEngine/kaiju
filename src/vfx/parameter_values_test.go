package vfx

import (
	"encoding/json"
	"math"
	"testing"

	"kaijuengine.com/matrix"
)

func TestBoundVelocityRange(t *testing.T) {
	e := parameterFixture()
	e.Layers[0].Bindings = []Binding{{"origin", "velocity"}, {"charge", "speed"}}
	plan := mustCompile(t, e)
	player, _ := plan.NewPool(1).Acquire()
	defer player.Release()
	huge := matrix.Vec3{matrix.FloatMax}
	values := ParameterValues{"origin": huge}
	if player.SetVector("origin", huge) || values.Validate(plan) == nil || len(values.Compatible(plan)) != 0 {
		t.Fatal("accepted velocity that would overflow at full charge")
	}
	e.Parameters[2].Vector = huge
	if _, err := Compile(e); err == nil {
		t.Fatal("accepted overflowing default velocity")
	}
}

func TestParameterValueSnapshots(t *testing.T) {
	data, err := PresetSource("arcane-charge")
	if err != nil {
		t.Fatal(err)
	}
	report, err := Validate(data)
	if err != nil || len(report.Parameters) != 3 || report.Layers[3].Peak != 576 {
		t.Fatalf("expected peak at maximum charge, got %+v, %v", report, err)
	}
	plan, err := Parse(data)
	if err != nil {
		t.Fatal(err)
	}
	h, _ := plan.NewPool(1).Acquire()
	defer h.Release()
	tint := []any{1, json.Number("0.2"), 0.1, 1.0}
	drift := []float64{0, 1, 0}
	values := ParameterValues{"charge": 0.5, "tint": tint, "drift": drift}
	copy := values.Clone()
	tint[0], drift[1] = -1, math.NaN()
	if err := copy.Apply(plan, h); err != nil {
		t.Fatal(err)
	}
	if got := copy.Value(report.Parameters[1]).Color; got != (matrix.Color{1, .2, .1, 1}) {
		t.Fatalf("preview color %v", got)
	}
	if got := copy.Value(report.Parameters[2]).Vector; got != matrix.Vec3Up() {
		t.Fatalf("preview drift %v", got)
	}
	if got := values.Compatible(plan); len(got) != 1 || got["charge"] != .5 {
		t.Fatalf("retained incompatible overrides %v", got)
	}
	for _, bad := range []ParameterValues{
		values, {"bad": 10}, {"charge": true}, {"charge": 2.1}, {"charge": math.Inf(1)},
		{"drift": []any{1, 2, "3"}}, {"tint": []any{1, 2, 3}}, {"tint": nil},
	} {
		if err := bad.Apply(plan, h); err == nil {
			t.Fatalf("accepted %+v", bad)
		}
	}
	h.Step(Tick, matrix.Vec3{})
	if h.Live(3) != 1 {
		t.Fatal("invalid input replaced half charge")
	}
	if err := (ParameterValues{}).Apply(plan, h); err != nil {
		t.Fatal(err)
	}
	h.Step(Tick, matrix.Vec3{})
	if h.Live(3) != 3 {
		t.Fatal("reset did not restore default charge")
	}
}
