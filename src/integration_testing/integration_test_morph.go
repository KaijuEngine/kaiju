//go:build editor && debug

package integration_testing

import (
	"fmt"
	"os"
	"slices"

	"kaijuengine.com/engine"
	"kaijuengine.com/matrix"
	"kaijuengine.com/rendering"
)

func init() { tests["morph-gpu"] = testMorphGPU }

// Verify the live vertex buffers, not just shader compilation. Cross both a
// workgroup boundary and a frame-slot wrap, with two instances of one source.
func testMorphGPU(host *engine.Host) {
	cache := host.MeshCache()
	base, indices := rendering.MeshQuadData()
	base = append(slices.Clone(base), make([]rendering.Vertex, 127)...)
	targets := make([]rendering.MorphTarget, 6)
	for j := range targets {
		t := &targets[j]
		t.Positions = make([]matrix.Vec3, len(base))
		t.Normals = make([]matrix.Vec3, len(base))
		t.Tangents = make([]matrix.Vec3, len(base))
		for i := range base {
			base[i].Tangent = matrix.Vec4{1, 0, 0, -1}
			base[i].Normal = matrix.Vec3Up()
			base[i].JointIds = matrix.Vec4i{2, 3, 4, 5}
			t.Positions[i] = matrix.Vec3{matrix.Float(i) / 128, matrix.Float(j), 0}
			t.Normals[i] = matrix.Vec3{.1, 0, .2}
			t.Tangents[i] = matrix.Vec3{0, .3, .5}
		}
	}
	// A position-only key must restore the original normal and tangent.
	base[0].Tangent[0] = 2
	base[0].Normal[1] = 2
	targets[0].Normals, targets[0].Tangents = nil, nil
	targets[1].DefaultWeight = .5
	src := cache.CharacterMesh("gpu-morph", base, indices, nil, nil, targets)
	a, b := cache.Instantiate(src, nil, nil, nil), cache.Instantiate(src, nil, nil, nil)
	checked := 0
	for _, weights := range [][]matrix.Float{nil, {1, 0, 0, 0, 0, 0}, {0, 0, 0, 0, 0, 1}, {-.25, .5, .2, 0, .3, 1}, {0, 0, 0, 0, 0, 0}, nil} {
		if err := cache.SetMorphWeights(a, weights); err != nil {
			panic(err)
		}
		host.RunOnRenderThread(func(g *rendering.GPUDevice) {
			cache.ProcessPending()
			for _, mesh := range []*rendering.Mesh{a, b} {
				if !mesh.UsesGPUMorphs() {
					panic("morph kernel did not run")
				}
				wantWeights := weights
				if mesh == b {
					wantWeights = nil
				}
				want, err := rendering.BlendMorphs(base, targets, wantWeights)
				if err != nil {
					panic(err)
				}
				got, idx, err := g.MeshRead(mesh.MeshId)
				if err != nil {
					panic(err)
				}
				if !slices.Equal(idx, indices) || len(got) != len(want) {
					panic("wrong topology")
				}
				for i, v := range got {
					w := want[i]
					if !matrix.Vec3ApproxTo(v.Position, w.Position, 1e-5) || !matrix.Vec3ApproxTo(v.Normal, w.Normal, 1e-5) || !matrix.Vec4ApproxTo(v.Tangent, w.Tangent, 1e-5) || v.JointIds != w.JointIds || v.Color != w.Color {
						panic(fmt.Sprintf("blend %d vertex %d: got %v want %v", checked, i, v, w))
					}
				}
				checked++
			}
		})
	}
	if checked != 12 {
		panic("missing readbacks")
	}
	fmt.Println("morph-gpu passed", checked, "readbacks")
	os.Exit(0)
}
