// Copyright (c) 2015-present Brent Farris. MIT License.

package materialstudio

import (
	"os/exec"
	"slices"
	"testing"

	"kaijuengine.com/materials"
	"kaijuengine.com/rendering"
	"kaijuengine.com/rendering/materialbuild"
)

func TestLibraryPortableGraphs(t *testing.T) {
	catalog := Library()
	if len(catalog) < 24 {
		t.Fatal("missing studio presets")
	}
	ids := map[string]bool{}
	used := map[string]bool{}
	for _, p := range catalog {
		if p.ID == "" || p.Name == "" || p.Category == "" || p.Description == "" || ids[p.ID] {
			t.Fatalf("bad preset %+v", p)
		}
		ids[p.ID] = true
		t.Run(p.ID, func(t *testing.T) {
			d, err := NewPreset(p.ID)
			if err != nil {
				t.Fatal(err)
			}
			if d.Name != p.Name {
				t.Fatalf("preset %q created %q", p.Name, d.Name)
			}
			for _, l := range Layers(d) {
				used[l.Function] = true
			}
			program, err := materials.Compile(d)
			if err != nil {
				t.Fatal(err)
			}
			if _, err = program.Emit(materials.RendererGLSL{PBR: p.PBR, Blend: p.Blend}); err != nil {
				t.Fatal(err)
			}
			// Portable targets do not own engine PBR. Inspect the same graph
			// with its color and opacity outputs before lighting.
			for name := range d.Outputs {
				switch name {
				case "color", "position", "opacity", "surface":
				default:
					delete(d.Outputs, name)
				}
			}
			portable, err := materials.Compile(d)
			if err != nil {
				t.Fatal(err)
			}
			for _, backend := range []materials.Backend{materials.GLSL{}, materials.WGSL{}} {
				if _, err = portable.Emit(backend); err != nil {
					t.Fatal(err)
				}
			}
		})
	}
	seen := map[string]bool{}
	for _, e := range Effects() {
		if e.ID == "" || e.Name == "" || e.Category == "" || e.Description == "" || seen[e.ID] {
			t.Fatalf("bad effect %+v", e)
		}
		seen[e.ID] = true
		if !used["effect."+e.ID] {
			t.Errorf("effect %q is absent from the preset gallery", e.ID)
		}
	}
	if _, err := NewPreset("missing"); err == nil {
		t.Fatal("accepted missing preset")
	}
}

func TestLibraryBuildsVulkan(t *testing.T) {
	if _, err := exec.LookPath("glslc"); err != nil {
		t.Skip("requires glslc")
	}
	for _, p := range Library() {
		t.Run(p.ID, func(t *testing.T) {
			t.Parallel()
			d, err := NewPreset(p.ID)
			if err != nil {
				t.Fatal(err)
			}
			asset, err := materialbuild.Build(t.Context(), d, materialbuild.Options{
				ID: p.ID, IncludeDir: "../../editor_embedded_content/editor_content/renderer/src",
				PBR: p.PBR, Blend: p.Blend, Picking: true, CastShadows: p.Blend == "masked",
			})
			if err != nil {
				t.Fatal(err)
			}
			if err = asset.ValidateProgram(); err != nil {
				t.Fatal(err)
			}
			if asset.Program.Picking == nil || (asset.Program.Shadow != nil) != (p.Blend == "masked") {
				t.Fatal("missing required shader variant")
			}
			for _, control := range d.Parameters {
				if control.Asset != "" {
					continue
				}
				if !slices.ContainsFunc(asset.Program.Surface.Shader.Properties, func(p rendering.ShaderProperty) bool { return p.ID == control.ID }) {
					t.Errorf("control %q does not reach compiled surface", control.ID)
				}
			}
		})
	}
}
