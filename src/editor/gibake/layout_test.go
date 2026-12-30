// Copyright (c) 2015-present Brent Farris. MIT License.

package gibake

import (
	"context"
	"errors"
	"slices"
	"testing"

	"kaijuengine.com/matrix"
	"kaijuengine.com/rendering/lighting"
	"kaijuengine.com/rendering/virtual_geometry"
)

func TestLayoutAutomaticAndOverrides(t *testing.T) {
	model := matrix.Mat4Identity()
	model.Translate(matrix.Vec3{10, 2, 0})
	scene := &Scene{
		Instances: []Instance{{Model: model, Vertices: []virtual_geometry.Vertex{
			{Position: matrix.Vec3{-2, 0, -2}}, {Position: matrix.Vec3{2, 0, 2}},
		}}},
		Lights: []Light{{Type: "point", Mode: "mixed", Position: matrix.Vec3{-2, 2, 1}}},
		Volumes: []Volume{
			{Mode: "include", Min: matrix.Vec3{20, 0, 0}, Max: matrix.Vec3{21, 2, 1}},
			{Mode: "density", Min: matrix.Vec3{9, 1, -1}, Max: matrix.Vec3{11, 3, 1}, Spacing: .25},
			{ID: "door", Mode: "exclude", Min: matrix.Vec3{8, 1, -1}, Max: matrix.Vec3{9, 3, 1}},
		},
	}
	settings := lighting.BakedGI{Spacing: 1, MemoryMiB: 1}
	p, err := Layout(t.Context(), scene, settings)
	if err != nil {
		t.Fatal(err)
	}
	if p.RegionCount < 4 || p.Grids[0].Spacing != .25 || len(p.Warnings) == 0 || p.MemoryBytes > 1<<20 {
		t.Fatalf("unexpected grids: %+v, warnings: %v", p.Grids, p.Warnings)
	}
	again, err := Layout(t.Context(), scene, settings)
	if len(p.Issues) < 2 || p.Issues[0].ID != "overlap/door" || p.Issues[1].ID != "exclude/door" || p.Issues[1].Center != (matrix.Vec3{8.5, 2, 0}) {
		t.Fatalf("missing volume diagnostics: %+v", p.Issues)
	}
	n := 0
	for i, r := range p.Regions {
		if r.Offset != n || r.Spacing != p.Grids[i].Spacing {
			t.Fatal("probe range does not match filtered layout")
		}
		n += r.Count
	}
	if n != len(p.Positions) {
		t.Fatal("excluded probes in overlay")
	}
	if err != nil || !slices.Equal(p.Grids, again.Grids) || !slices.Equal(p.Positions, again.Positions) {
		t.Fatal("nondeterministic layout", err)
	}
	excluded := bounds{scene.Volumes[2].Min, scene.Volumes[2].Max}
	for _, pos := range p.Positions {
		if excluded.contains(pos) {
			t.Fatal("tracing excluded position", pos)
		}
	}
	out := make([]Result, len(p.Positions))
	for i := range out {
		out[i].Coefficients[0] = matrix.Vec3{4, 2, .25}
		out[i].Visibility = [6]matrix.Float{2, 2, 2, 2, 2, 2}
	}
	raw, err := p.Encode(out)
	if err != nil {
		t.Fatal(err)
	}
	field, err := lighting.DecodeProbeField(raw)
	if err != nil {
		t.Fatal(err)
	}
	if 2*len(field.Words)*4 != p.MemoryBytes || len(raw) != p.ArchiveBytes || int(field.Words[0]) != p.RegionCount {
		t.Fatal("budget or region count mismatch")
	}
	for _, pos := range []matrix.Vec3{{10, 2, 0}, {20.5, 1, .5}, {-2, 2, 1}} {
		if rgb, w := field.Sample(pos, matrix.Vec3Up()); w != 1 || rgb != out[0].Coefficients[0] {
			t.Errorf("missing coverage at %v: %v, %v", pos, rgb, w)
		}
	}
}

func TestLayoutCoarsensToMemoryBudget(t *testing.T) {
	s := &Scene{Volumes: []Volume{{Mode: "include", Min: matrix.NewVec3XYZ(-100), Max: matrix.NewVec3XYZ(100)}}}
	p, err := Layout(t.Context(), s, lighting.BakedGI{Spacing: .01, MemoryMiB: 1})
	if err != nil {
		t.Fatal(err)
	}
	if p.MemoryBytes > 1<<20 || p.Spacing <= .01 || len(p.Warnings) == 0 {
		t.Fatalf("coarsening failed: %.4g m, %d bytes, %v", p.Spacing, p.MemoryBytes, p.Warnings)
	}
	if _, err := p.Encode(nil); err == nil {
		t.Fatal("accepted an incomplete trace")
	}
}

func TestLayoutBudgetsBothResidentCopies(t *testing.T) {
	// The initial 28^3 field fits on disk but exceeds 1 MiB with both copies.
	s := &Scene{Volumes: []Volume{{Mode: "include", Max: matrix.NewVec3XYZ(24)}}}
	p, err := Layout(t.Context(), s, lighting.BakedGI{Spacing: 1, MemoryMiB: 1})
	if err != nil {
		t.Fatal(err)
	}
	if p.Spacing <= 1 || p.MemoryBytes > 1<<20 || p.MemoryBytes != 2*(16+32+32*len(p.Positions)) {
		t.Fatalf("expected a coarsened CPU and GPU layout, got %g m, %d bytes", p.Spacing, p.MemoryBytes)
	}
}

func TestLayoutRejectsInvalidInputs(t *testing.T) {
	settings := lighting.BakedGI{Spacing: 1, MemoryMiB: 1}
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	if _, err := Layout(ctx, &Scene{}, settings); !errors.Is(err, context.Canceled) {
		t.Fatal("missed cancellation")
	}
	for _, s := range []*Scene{
		nil, {}, {Volumes: []Volume{{Mode: "include"}}},
		{Volumes: []Volume{{Mode: "density", Max: matrix.Vec3One(), Spacing: matrix.NaN()}}},
		{Volumes: []Volume{{Mode: "include", Max: matrix.Vec3One()}, {Mode: "exclude", Min: matrix.NewVec3XYZ(-10), Max: matrix.NewVec3XYZ(10)}}},
	} {
		if _, err := Layout(t.Context(), s, settings); err == nil {
			t.Fatalf("accepted invalid scene: %+v", s)
		}
	}
}

func TestLayoutEncodesVisibilityAndInsideSolids(t *testing.T) {
	s := &Scene{Volumes: []Volume{{Mode: "include", Min: matrix.NewVec3XYZ(-1), Max: matrix.NewVec3XYZ(1)}}}
	p, err := Layout(t.Context(), s, lighting.BakedGI{Spacing: .5})
	if err != nil {
		t.Fatal(err)
	}
	out := make([]Result, len(p.Positions))
	for i, pos := range p.Positions {
		out[i].Visibility = [6]matrix.Float{1, 1, 1, 1, 1, 1}
		if pos[0] < 0 {
			out[i].Coefficients[0][0] = 4
			out[i].Visibility[0] = -pos[0]
		} else {
			out[i].Visibility[1] = pos[0]
		}
		out[i].Inside = pos[2] > .5
	}
	raw, err := p.Encode(out)
	if err != nil {
		t.Fatal(err)
	}
	f, err := lighting.DecodeProbeField(raw)
	if err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct {
		p      matrix.Vec3
		red, w matrix.Float
	}{
		{matrix.Vec3{-.2, 0, 0}, 4, 1},
		{matrix.Vec3{.2, 0, 0}, 0, 1},
		{matrix.Vec3{-.2, 0, 1}, 0, 0},
	} {
		rgb, w := f.Sample(tc.p, matrix.Vec3Up())
		if rgb[0] != tc.red || w != tc.w {
			t.Fatalf("wrong field at %v: %v, %g", tc.p, rgb, w)
		}
	}
}

func TestLayoutWarnsWhenLightExtendsOutsideCoverage(t *testing.T) {
	s := &Scene{Lights: []Light{{Mode: "baked", Type: "point", Range: 10}, {Mode: "real-time", Type: "point", Position: matrix.NewVec3XYZ(1000)}}}
	cfg := lighting.BakedGI{Spacing: 1}
	p, err := Layout(t.Context(), s, cfg)
	if err != nil {
		t.Fatal(err)
	}
	if len(p.Issues) != 1 || p.Issues[0].Extent.Length() == 0 {
		t.Fatalf("missing light focus: %+v", p.Issues)
	}
	if len(p.Warnings) == 0 || p.MemoryBytes > 1<<20 {
		t.Fatalf("live lamp altered coverage or range warning absent: %v", p.Warnings)
	}
	s.Volumes = []Volume{{Mode: "include", Min: matrix.NewVec3XYZ(-11), Max: matrix.NewVec3XYZ(11)}}
	p, err = Layout(t.Context(), s, cfg)
	if err != nil || len(p.Warnings) != 0 {
		t.Fatalf("covered light should no longer warn: %v, %v", err, p.Warnings)
	}
}

// Go through the actual CPU tracer, archive and surface lookup. The wall
// spans the full path of the directional light. No synthetic probe values.
func TestLayoutSealedPartition(t *testing.T) {
	partition := Instance{
		Mesh: "partition", Model: matrix.Mat4Identity(),
		Vertices: []virtual_geometry.Vertex{
			{Position: matrix.Vec3{0, -2, -2}}, {Position: matrix.Vec3{0, 2, -2}},
			{Position: matrix.Vec3{0, 2, 2}}, {Position: matrix.Vec3{0, -2, 2}},
		},
		Indices: []uint32{0, 1, 2, 0, 2, 3},
	}
	scene := &Scene{Instances: []Instance{partition}, Lights: []Light{{
		Mode: "baked", Type: "directional", Direction: matrix.Vec3{1, 0, 0}, Color: matrix.Vec3{1, 0, 0}, Intensity: 10, CastsShadows: true,
	}}}
	cfg := lighting.BakedGI{Spacing: 1, Backend: "cpu", Workers: 2, Samples: 8, Bounces: 1}
	bake, err := Run(t.Context(), scene, cfg, false, nil)
	if err != nil {
		t.Fatal(err)
	}
	raw, err := bake.Field.MarshalBinary()
	if err != nil {
		t.Fatal(err)
	}
	field, err := bake.Decode(raw)
	if err != nil {
		t.Fatal(err)
	}
	lit, a := field.Sample(matrix.Vec3{-.08, 0, 0}, matrix.Vec3Up())
	dark, b := field.Sample(matrix.Vec3{.08, 0, 0}, matrix.Vec3Up())
	if a != 1 || b != 1 || lit[0] < .5 || dark[0] > lit[0]*.01 {
		t.Fatalf("partition leak: lit=%v coverage=%.3g, dark=%v coverage=%.3g", lit, a, dark, b)
	}
}
