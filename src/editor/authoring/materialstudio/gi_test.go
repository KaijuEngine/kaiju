// Copyright (c) 2015-present Brent Farris. MIT License.
package materialstudio

import (
	"encoding/json"
	"reflect"
	"strings"
	"testing"

	m "kaijuengine.com/materials"
	"kaijuengine.com/matrix"
	"kaijuengine.com/rendering/terrainvt"
)

func TestGIBakeChannels(t *testing.T) {
	d := m.New("Lava", m.DomainSurface)
	d.Nodes = []m.Node{m.Constant("red", m.Color, .75, .25, .5), m.Apply("vertex", "vertex_color"), m.Apply("rgb", "rgb", "vertex"), m.Apply("wall", "mul", "red", "rgb"), m.Apply("clock", "time"), m.Apply("live", "color", "clock", "clock", "clock"), m.Constant("glow", m.Color, 4, 1, .5), m.Constant("seconds", m.Float, 2)}
	d.Outputs["color"], d.Outputs["emission"] = "wall", "live"
	state := State{Doc: d, Blend: "opaque", PBR: true}
	live, err := m.Compile(d)
	if err != nil {
		t.Fatal(err)
	}
	if _, _, err = m.CompileBake(d, nil); err == nil || !strings.Contains(err.Error(), "bake_time") {
		t.Fatal("live emission needs explicit resolution", err)
	}
	for _, tc := range []struct {
		pin, source string
		emission    matrix.Vec3
	}{
		{"bake_time", "seconds", matrix.Vec3{2, 2, 2}},
		{"bake_emission", "glow", matrix.Vec3{4, 1, .5}},
	} {
		s, err := Patch(state, []Edit{{Op: "connect", Target: GraphOutput, Pin: tc.pin, Source: tc.source}}, nil, nil)
		if err != nil {
			t.Fatal(err)
		}
		raw, err := json.Marshal(map[string]State{"Studio": s})
		if err != nil {
			t.Fatal(err)
		}
		got, err := ReadSource(raw)
		if err != nil || got.Doc.Outputs[tc.pin] != tc.source {
			t.Fatal("lost bake connection", err)
		}
		surface, err := m.Compile(got.Doc)
		if err != nil || !reflect.DeepEqual(live, surface) {
			t.Fatal("bake changed visible material", err)
		}
		b, slots, err := m.CompileBake(got.Doc, nil)
		if err != nil || len(slots) != 0 {
			t.Fatal(err)
		}
		w, err := terrainvt.CompileBakeWriter(&b, nil, nil)
		if err != nil {
			t.Fatal(err)
		}
		value := w(terrainvt.BakePoint{Color: matrix.Vec4{.5, 1, .5, 1}, Normal: matrix.Vec3Up()})
		if value.Emission != tc.emission || value.Color != (matrix.Vec3{.375, .25, .25}) || value.Normal != matrix.Vec3Up() || value.Opacity != 1 {
			t.Fatalf("wrong channels %+v", value)
		}
		s, err = Patch(got, []Edit{{Op: "disconnect", Target: GraphOutput, Pin: tc.pin}}, nil, nil)
		if err != nil || s.Doc.Outputs[tc.pin] != "" || s.Doc.Outputs["emission"] != "live" {
			t.Fatal("restore original graph", err)
		}
	}
	d.Outputs["bake_time"] = "clock"
	if _, err := m.Compile(d); err == nil {
		t.Fatal("time cannot be its own snapshot")
	}
}

func TestGIBakeResponseIsolation(t *testing.T) {
	d := m.New("Dynamic tint", m.DomainSurface)
	d.Parameters = []m.Parameter{{ID: "tint", Type: m.Color, Default: []matrix.Float{.5, .6, 1}}}
	d.Nodes = []m.Node{{ID: "color", Op: "param", Ref: "tint"}, m.Constant("stable", m.Color, .5, .5, .5)}
	d.Outputs["color"] = "color"
	dynamic := map[string]bool{"tint": true}
	if _, _, err := m.CompileBake(d, dynamic); err == nil || !strings.Contains(err.Error(), "bake_albedo") {
		t.Fatal("unresolved gameplay parameter", err)
	}
	d.Outputs["bake_albedo"] = "stable"
	if err := ConnectBakeOutput(&d); err != nil || d.Outputs["bake_albedo"] != "stable" {
		t.Fatal("overwrote explicit link", err)
	}
	if _, _, err := m.CompileBake(d, dynamic); err != nil {
		t.Fatal(err)
	}
}
