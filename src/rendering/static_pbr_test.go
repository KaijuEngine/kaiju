package rendering

import (
	"encoding/json"
	"os"
	"slices"
	"testing"

	"kaijuengine.com/engine/geometry"
	"kaijuengine.com/matrix"
	"kaijuengine.com/rendering/scene_visibility"
	"kaijuengine.com/rendering/vulkan_const"
)

func TestStaticPBRBindings(t *testing.T) {
	for _, name := range []string{"pbr", "pbr_opaque", "pbr_masked", "pbr_skinned", "pbr_transparent"} {
		t.Run(name, func(t *testing.T) {
			data, err := os.ReadFile("../editor/editor_embedded_content/editor_content/renderer/shaders/" + name + ".shader")
			if err != nil {
				t.Fatal(err)
			}
			var src ShaderData
			if err := json.Unmarshal(data, &src); err != nil {
				t.Fatal(err)
			}
			s := NewShader(src.Compile())
			s.DriverData.setup(&s.data)
			bindings := vertexGetBindingDescription(s)
			bindings[1].Stride = 256
			attrs := vertexGetAttributeDescription(s)
			result := staticPBRBindings(s, bindings, attrs)
			if name == "pbr_skinned" || name == "pbr_transparent" {
				if result != nil || bindings[1].Stride != 256 {
					t.Fatal("modified unsupported pipeline")
				}
				return
			}
			if len(result) != 3 || result[1].Stride != 64 || result[2].Binding != 2 ||
				result[2].Stride != 0 || result[2].InputRate != vulkan_const.VertexInputRateInstance {
				t.Fatalf("unexpected static bindings %+v", result)
			}
			ordinary := vertexGetAttributeDescription(s)
			for i, a := range attrs {
				want := ordinary[i]
				if i >= baseVertexAttributeCount+4 {
					want.Binding = 2
					want.Offset -= 64
				}
				if a != want {
					t.Fatalf("attribute %d got %+v, want %+v", i, a, want)
				}
			}
			ordinary[baseVertexAttributeCount].Offset++
			if staticPBRBindings(s, vertexGetBindingDescription(s), ordinary) != nil {
				t.Fatal("accepted mismatched model layout")
			}
		})
	}
}

func TestStaticPBRModelReuse(t *testing.T) {
	models := []matrix.Mat4{matrix.Mat4Identity(), matrix.Mat4Identity()}
	models[1][12] = 42
	src, err := NewStaticInstances(NewMesh("static", testVerts(), []uint32{0, 1, 0}), models)
	if err != nil {
		t.Fatal(err)
	}
	batches, err := src.index.DrawBatches([]geometry.Frustum{{}}, func(uint32) scene_visibility.DrawGeometry {
		return scene_visibility.DrawGeometry{IndexCount: 3}
	}, 32)
	if err != nil {
		t.Fatal(err)
	}
	for b := range batches {
		b.PackSourceTail(16)
		b.SplitStaticTail()
		frame := staticInstanceFrame{batch: b}
		key := staticInstanceKey{indexCount: 3, direct: true}
		tail := []uint32{1, 2, 3, 4}
		b.WriteStaticTail(tail)
		if !frame.update(key, nil) {
			t.Fatal("did not initialize static frame")
		}
		frame.compactCPU(src, src.index.NewView().Cull(key.frustum), scene_visibility.Result{}, 0, 16)
		compact := b.Words[b.InstanceOffset(0):b.InstanceOffset(1)]
		for i, id := range src.index.PlacementIDs() {
			if compact[i*16+12] != floatWord(models[id][12]) || compact[i*16+15] != floatWord(1) {
				t.Fatal("wrong model or stride")
			}
		}
		tail[0]++
		b.WriteStaticTail(tail)
		at := b.StaticTailOffset()
		if frame.update(key, nil) || b.Words[b.CommandOffset(0)+1] != 2 || !slices.Equal(b.Words[at:at+4], tail) {
			t.Fatal("material-only change invalidated the stream or reused stale material")
		}
	}
}
