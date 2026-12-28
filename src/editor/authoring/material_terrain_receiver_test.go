package authoring

import (
	"os"
	"testing"

	ms "kaijuengine.com/editor/authoring/materialstudio"
	m "kaijuengine.com/materials"
	"kaijuengine.com/matrix"
)

// Run the preset's actual lookup, height decode and blend nodes against
// known page contents. The bake dispatch supplies already transformed
// positions to the graph in place of the vertex pipeline.
func TestTerrainReceiverVulkan(t *testing.T) {
	if os.Getenv("KAIJU_TEST_VULKAN") != "1" {
		t.Skip("set KAIJU_TEST_VULKAN=1")
	}
	d, err := ms.NewPreset("terrain-vt-receiver")
	if err != nil {
		t.Fatal(err)
	}
	p, err := m.Compile(d)
	if err != nil {
		t.Fatal(err)
	}
	layout, err := p.RendererLayout()
	if err != nil || len(layout.Samplers) != 2 || layout.Samplers[0].Texture.Name != "vt0Table" || layout.Samplers[0].Sampler.Asset != "nearest" || layout.Samplers[1].Texture.Name != "vt1Atlas" || layout.Samplers[1].Sampler.Asset != "linear" {
		t.Fatal("receiver ABI", layout, err)
	}
	params := []m.Parameter{{ID: "testPosition", Type: m.ObjectPosition}}
	for i, n := range d.Nodes {
		switch n.Op {
		case "world_position":
			d.Nodes[i] = m.Node{ID: n.ID, Op: "param", Ref: "testPosition"}
		case "param":
			param := ms.Parameter(&d, n.Ref)
			if param.Type == m.Sampler || param.Type == m.Texture2D {
				params = append(params, *param)
			} else {
				d.Nodes[i] = m.Constant(n.ID, param.Type, param.Default...)
			}
		}
	}
	d.Domain, d.Parameters = m.DomainCompute, params
	d.Nodes = append(d.Nodes, m.Apply("r", "x", d.Outputs["color"]), m.Apply("g", "y", d.Outputs["color"]),
		m.Apply("b", "z", d.Outputs["color"]), m.Apply("result", "vec4", "r", "g", "b", d.Outputs["roughness"]))
	d.Outputs = map[string]string{"value": "result"}
	p, err = m.Compile(d)
	if err != nil {
		t.Fatal(err)
	}
	table, atlas := make([]float32, 32*32*4), make([]float32, 528*528*4)
	// XZ (8.5,-10.5) lies at (0.25,0.75) inside virtual page (20,10).
	// Physical page (3,6) maps it to (215,445) between four texel centers.
	for _, page := range []int{20, 31} {
		copy(table[(10*32+page)*4:], []float32{3. / 255, 6. / 255, 1, 0})
	}
	for _, x := range []int{214, 215, 262, 263} {
		for _, y := range []int{444, 445} {
			copy(atlas[(y*528+x)*4:], []float32{.8, .3, .1, 128. / 255})
		}
	}
	positions := []float32{
		8.5, 0, -10.5, 0, 8.5, .5, -10.5, 0, 8.5, -1, -10.5, 0,
		8.9, 0, -10.5, 0, 6.5, 0, -10.5, 0, 32, 0, -10.5, 0, 33, 0, -10.5, 0,
	}
	width := len(positions) / 4
	target := m.BakeGLSL{Width: width, AtlasWidth: width, Height: 1,
		Images:  map[string]m.BakeImage{"vt0Table": {Width: 32, Height: 32, Levels: 1}, "vt1Atlas": {Width: 528, Height: 528, Levels: 1}},
		Nearest: map[[2]string]bool{{"vt0Table", "vtLookup"}: true},
	}
	pixels, err := dispatchBake(t.Context(), p, target, 1, [][]float32{positions, table, atlas})
	if err != nil {
		t.Fatal(err)
	}
	for i, weight := range []float32{1, .5, 0, 0, 0, 1, 0} {
		rock, surface := []float32{.26, .235, .2, .85}, []float32{.8, .3, .1, .58}
		for k, base := range rock {
			want := matrix.Lerp(base, surface[k], weight)
			if got := pixels[i*4+k]; !(matrix.Abs(got-want) < .0001) {
				t.Fatalf("sample %d channel %d got %g want %g", i, k, got, want)
			}
		}
	}
}
