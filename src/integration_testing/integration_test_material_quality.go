//go:build editor

package integration_testing

import (
	"context"
	"fmt"
	"image"
	"os"

	"kaijuengine.com/editor/authoring"
	ms "kaijuengine.com/editor/authoring/materialstudio"
	"kaijuengine.com/engine"
	m "kaijuengine.com/materials"
	"kaijuengine.com/matrix"
	"kaijuengine.com/rendering"
	"kaijuengine.com/rendering/materialbuild"
)

func init() {
	tests["material-bake"] = func(h *engine.Host) { compareMaterialBake(h, "uv") }
	tests["material-quality"] = func(h *engine.Host) { compareMaterialBake(h, "lut") }
}

// Render the original and optimized programs in succession at identical
// camera settings. Compare a central grid, including both gradient slopes.
func compareMaterialBake(h *engine.Host, kind string) {
	must := func(err error) {
		if err != nil {
			panic(err)
		}
	}
	ctx := context.Background()
	d := m.New("Gradient", m.DomainUnlit)
	d.Nodes = []m.Node{
		m.Apply("uv", "uv"), m.Apply("x", "x", "uv"),
		m.Constant("zero", m.Float, 0), m.Constant("one", m.Float, 1),
		m.Apply("a", "smoothstep", "zero", "one", "x"),
		m.Apply("b", "smoothstep", "zero", "one", "a"),
		m.Apply("c", "smoothstep", "zero", "one", "b"),
		m.Apply("t", "smoothstep", "zero", "one", "c"),
		m.Apply("inverse", "one_minus", "t"),
		m.Apply("color", "color", "t", "zero", "inverse"),
	}
	d.Outputs["color"] = "color"
	s := ms.State{Doc: d, Blend: "opaque"}
	r := ms.BakeRecipe{Kind: kind, Node: "color", Width: 256, Height: 17}
	if kind == "lut" {
		r.Axis = "x"
	}
	doc := &authoring.Document{}
	candidate, err := doc.BakeStudio(ctx, s, r, nil)
	must(err)
	src, err := candidate.SourceMaterial()
	must(err)
	if ms.Revision(s) != ms.Revision(src) {
		panic("bake source changed")
	}
	h.PrimaryCamera().SetPositionAndLookAt(matrix.Vec3{0, 0, 2}, matrix.Vec3Zero())
	var masterData rendering.MaterialData
	add := func(id string, state ms.State) rendering.DrawInstance {
		data, err := materialbuild.Build(ctx, state.Doc, materialbuild.Options{ID: id, IncludeDir: "src/editor/editor_embedded_content/editor_content/renderer/src"})
		must(err)
		program, err := m.Compile(state.Doc)
		must(err)
		profile, err := doc.MaterialProfile(state, program, "Mobile", data.Program)
		must(err)
		if profile.Instance != int(data.Program.Surface.Shader.InstanceLayout.Stride) || profile.Programs["surface"] == 0 {
			panic("wrong instance or shader cost")
		}
		if id == "alternative" && (profile.Samples != 1 || profile.Bytes <= 0) {
			panic("incorrect optimized sampler estimate")
		}
		if kind == "lut" {
			if id == "master" {
				masterData = data
				// Keep the reference in a different cache slot so the archived
				// master identity can be installed alongside it.
				data, err = materialbuild.Build(ctx, state.Doc, materialbuild.Options{ID: "reference", IncludeDir: "src/editor/editor_embedded_content/editor_content/renderer/src"})
				must(err)
			} else {
				data = packagedStudy(s, candidate, masterData, data)
			}
		}
		mat, err := h.MaterialCache().InstallProgram(data)
		must(err)
		draw, err := mat.NewInstance()
		must(err)
		h.Drawings.AddDrawing(rendering.Drawing{Material: mat, Mesh: rendering.NewMeshQuad(h.MeshCache()), ShaderData: draw})
		return draw
	}
	master := add("master", s)
	alt := add("alternative", candidate)
	alt.Deactivate()
	capture := func(suffix string) *image.RGBA {
		img, err := captureScreenshotImage(h)
		must(err)
		must(writeScreenshotImage(img, "integration_test_material_"+kind+"_"+suffix+".png"))
		return img
	}
	h.RunAfterFrames(8, func() {
		a := capture("master")
		master.Deactivate()
		alt.Activate()
		h.RunAfterFrames(8, func() {
			b := capture("candidate")
			x, y := a.Bounds().Dx()/2, a.Bounds().Dy()/2
			span := min(x, y) / 5
			warm, cool, peak := false, false, 0
			for j := y - span; j <= y+span; j += 5 {
				for i := x - span; i <= x+span; i += 5 {
					p, q := a.RGBAAt(i, j), b.RGBAAt(i, j)
					warm = warm || int(p.R) > int(p.B)+20
					cool = cool || int(p.B) > int(p.R)+20
					for _, diff := range []int{int(p.R) - int(q.R), int(p.G) - int(q.G), int(p.B) - int(q.B)} {
						peak = max(peak, diff, -diff)
					}
				}
			}
			// Eight-bit quantization at black can be amplified by display transfer.
			if !warm || !cool || peak > 18 {
				panic(fmt.Sprintf("%s bake comparison warm=%v cool=%v max channel delta=%d", kind, warm, cool, peak))
			}
			fmt.Printf("%s bake verified, peak channel difference %d\n", kind, peak)
			os.Exit(0)
		})
	})
}
