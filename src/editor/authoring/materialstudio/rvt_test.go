// Copyright (c) 2015-present Brent Farris. MIT License.
package materialstudio

import (
	"encoding/json"
	"strings"
	"testing"

	m "kaijuengine.com/materials"
	"kaijuengine.com/matrix"
	"kaijuengine.com/rendering/terrainvt"
)

func TestRVTWriterRoundTrip(t *testing.T) {
	d, err := NewPreset("rvt-writer")
	if err != nil {
		t.Fatal(err)
	}
	d.Nodes = append(d.Nodes, m.Constant("v", m.Color, .125, .25, .75), m.Apply("paint", "vertex_color"), m.Apply("rgb", "rgb", "paint"), m.Apply("blend", "mul", "v", "rgb"))
	d.Outputs["rvt_color"] = "blend"
	if err := ConnectRVTOutput(&d); err != nil || d.Outputs["rvt_color"] != "blend" {
		t.Fatal("custom color lost")
	}
	p, err := m.Compile(d)
	if err != nil {
		t.Fatal(err)
	}
	l, err := p.RendererLayout()
	if err != nil {
		t.Fatal(err)
	}
	w, err := p.RVTWriter(l)
	if err != nil {
		t.Fatal(err)
	}
	raw, err := json.Marshal(w)
	if err != nil {
		t.Fatal(err)
	}
	var saved m.RVTProgram
	if err = json.Unmarshal(raw, &saved); err != nil {
		t.Fatal(err)
	}
	write, err := terrainvt.CompileWriter(&saved, func(name string) (any, bool) {
		v, ok := map[string]matrix.Float{"elevation": .5, "roughness": .2, "specular": .85, "mask": .36, "displacement": .41}[name]
		return v, ok
	}, nil)
	if err != nil {
		t.Fatal(err)
	}
	got := write(terrainvt.Sample{Position: matrix.Vec3{2, -1, 4}, Normal: matrix.Vec3Up(), Color: matrix.Color{1, 0, .5, 1}})
	if got.Color != (matrix.Color{.125, 0, .375, 1}) || got.Position.Y() != -.5 || got.Specular != .85 || got.Roughness != .2 || got.Normal != matrix.Vec3Up() || got.Mask != .36 || got.Displacement != .41 {
		t.Fatal(got)
	}
	saved.Outputs["rvt_height"] = len(saved.Instructions)
	if _, err := terrainvt.CompileWriter(&saved, nil, nil); err == nil {
		t.Fatal("accepted bad writer index")
	}
}

func TestRVTWriterEnvironmentPresets(t *testing.T) {
	for _, name := range []string{"metal", "fabric", "snow", "dust", "moss", "wet", "ice", "plastic", "terrain-weights", "pbr"} {
		t.Run(name, func(t *testing.T) {
			s, err := FromPreset(name)
			if err != nil {
				t.Fatal(err)
			}
			if err = ConnectRVTOutput(&s.Doc); err != nil {
				t.Fatal(err)
			}
			if err = ValidateSource(s); err != nil {
				t.Fatal(err)
			}
			compiled, err := m.Compile(s.Doc)
			if err != nil {
				t.Fatal(err)
			}
			layout, err := compiled.RendererLayout()
			if err != nil {
				t.Fatal(err)
			}
			writer, err := compiled.RVTWriter(layout)
			if err != nil {
				t.Fatal(err)
			}
			// Bind each sampler to a small synthetic image. This checks
			// liveness and instruction support independently of asset size.
			images := make([]terrainvt.GPUWriterTexture, len(layout.Samplers))
			reads := make([]terrainvt.TextureSample, len(images))
			for slot := range images {
				images[slot] = terrainvt.GPUWriterTexture{Width: 1, Height: 1}
				reads[slot] = func(matrix.Vec2, matrix.Float) matrix.Vec4 { return matrix.Vec4{.3, .4, .5, 1} }
			}
			property := func(id string) (any, bool) {
				p := Parameter(&s.Doc, id)
				if p == nil {
					return nil, false
				}
				var v matrix.Vec4
				copy(v[:], p.Default)
				if p.Type == m.Float {
					return v[0], true
				}
				return v, true
			}
			_, gpu, err := terrainvt.CompileWriters(writer, property, reads, images)
			if err != nil || gpu == nil || gpu.Unsupported != "" || len(gpu.Words) == 0 {
				t.Fatal("GPU writer", gpu, err)
			}
		})
	}
}

func TestRVTSourceRejectsRecursiveWriter(t *testing.T) {
	s, err := FromPreset("rvt-receiver")
	if err != nil {
		t.Fatal(err)
	}
	if err := ValidateSource(s); err != nil {
		t.Fatal(err)
	}
	s.Doc.Outputs["rvt_color"] = "rvtColor"
	if err := ValidateSource(s); err == nil || !strings.Contains(err.Error(), "rvt_sample") {
		t.Fatalf("expected invalid writer dependency, got %v", err)
	}
}

func TestRVTReceiverBindings(t *testing.T) {
	d, err := NewPreset("pbr")
	if err != nil {
		t.Fatal(err)
	}
	for _, id := range []string{"bank", "path"} {
		if _, err := AddRVTSample(&d, id, nil); err != nil {
			t.Fatal(err)
		}
	}
	d.Outputs["roughness"] = "bankRoughness"
	d.Outputs["emission"] = "pathColor"
	p, err := m.Compile(d)
	if err != nil {
		t.Fatal(err)
	}
	l, err := p.RendererLayout()
	if err != nil || len(l.Samplers) < 3 || l.Samplers[0].Texture.Name != "vt0Table" || l.Samplers[1].Texture.Name != "vt1Atlas" {
		t.Fatal(err, l.Samplers)
	}
	out, err := p.Emit(m.RendererGLSL{PBR: true})
	if err != nil {
		t.Fatal(err)
	}
	if strings.Count(out[1].Code, "uintBitsToFloat(packUnorm4x8(") != 6 {
		t.Fatal("lookup shared by color and surface was emitted more than once")
	}
	Parameter(&d, "vtLookup").Asset = "linear"
	p, err = m.Compile(d)
	if err == nil {
		_, err = p.RendererLayout()
	}
	if err == nil {
		t.Fatal("accepted filtered page table")
	}
}
