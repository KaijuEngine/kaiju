package rendering

import (
	"encoding/json"
	"os"
	"slices"
	"testing"

	"kaijuengine.com/rendering/vulkan_const"
)

func TestPagedVertexWordAlignment(t *testing.T) {
	// The vertex shader uses (word & 0x7fffffff) >> 4 as a mat4 array
	// index. Vary the last leaf size to exercise all alignment paddings.
	for n := 1; n <= placementsPerLeaf+16; n++ {
		src := pageFixture(t, n)
		if err := src.packStaticSource(); err != nil {
			t.Fatal(err)
		}
		for _, b := range src.packed {
			at := b.Words[7]
			if at%16 != 0 || at+16*b.PlacementCount() != uint32(len(b.Words)) || uint32(len(b.Words)) >= hostLeaf {
				t.Fatalf("invalid vertex source for %d instances at word %d", n, at)
			}
		}
	}
}

func TestPagedVertexInput(t *testing.T) {
	const renderer = "../editor/editor_embedded_content/editor_content/renderer/"
	for name, want := range map[string]string{
		"pbr":                "pbr_paged.vert.spv",
		"pbr_opaque":         "pbr_paged.vert.spv",
		"pbr_masked":         "pbr_paged.vert.spv",
		"light_depth":        "depth_paged.vert.spv",
		"light_depth_masked": "depth_masked_paged.vert.spv",
		"light_cube_depth":   "",
		"pbr_skinned":        "",
		"pbr_transparent":    "",
	} {
		t.Run(name, func(t *testing.T) {
			data, err := os.ReadFile(renderer + "shaders/" + name + ".shader")
			if err != nil {
				t.Fatal(err)
			}
			var src ShaderData
			if err := json.Unmarshal(data, &src); err != nil {
				t.Fatal(err)
			}
			s := NewShader(src.Compile())
			s.DriverData.setup(&s.data)
			original := vertexGetAttributeDescription(s)
			path, bindings, attrs := pagedVertexInput(s)
			if path != want || !slices.Equal(original, vertexGetAttributeDescription(s)) {
				t.Fatalf("unexpected paged variant %q or changed ordinary layout", path)
			}
			if want == "" {
				return
			}
			if _, err := os.Stat(renderer + "spv/" + path); err != nil {
				t.Fatal(err)
			}
			if len(bindings) != 3 || bindings[1].Stride != 4 || bindings[1].InputRate != vulkan_const.VertexInputRateInstance ||
				bindings[2].Binding != 2 || bindings[2].Stride != 0 || bindings[2].InputRate != vulkan_const.VertexInputRateInstance {
				t.Fatalf("invalid compact bindings %+v", bindings)
			}
			if len(attrs) != len(original)-3 || !slices.Equal(attrs[:8], original[:8]) {
				t.Fatal("invalid mesh inputs")
			}
			if a := attrs[8]; a.Binding != 1 || a.Location != 8 || a.Offset != 0 || a.Format != vulkan_const.FormatR32Uint {
				t.Fatalf("invalid model word input %+v", a)
			}
			for i, a := range attrs[9:] {
				expected := original[i+12]
				expected.Binding, expected.Offset = 2, expected.Offset-64
				if a != expected {
					t.Fatalf("tail input %+v, want %+v", a, expected)
				}
			}
			if name == "light_depth" || name == "light_depth_masked" {
				masked := name == "light_depth_masked"
				tail := slices.Clone(attrs[baseVertexAttributeCount:])
				packed := shadowVertexInput(bindings, attrs, masked)
				n := len(packed) - len(tail)
				if bindings[0].Stride != 24 || packed[0] != original[0] || !slices.Equal(packed[n:], tail) {
					t.Fatalf("invalid depth stream: %+v, %+v", bindings, packed)
				}
				if masked {
					if n != 3 || packed[1].Location != 3 || packed[1].Offset != 16 || packed[2].Location != 4 || packed[2].Offset != 0 {
						t.Fatalf("masked UV or alpha moved: %+v", packed)
					}
				} else if n != 1 {
					t.Fatal("solid depth uses extra attributes")
				}
			}
			s.DriverData.AttributeDescriptions[0].Offset++
			if path, _, _ := pagedVertexInput(s); path != "" {
				t.Fatal("accepted mismatched model layout")
			}
		})
	}
}
