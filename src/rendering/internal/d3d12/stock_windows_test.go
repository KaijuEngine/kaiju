//go:build windows && amd64

// Copyright (c) 2015-present Brent Farris. MIT License.

package d3d12

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"kaijuengine.com/rendering/dxil"
	"kaijuengine.com/rendering/spirv"
)

// A successful DXC compile does not imply a valid pipeline. Ask the driver
// to validate stage linkage and root signature coverage for each stock pair.
// Only the actual draw tests verify channel layouts and attachment formats.
func TestWARPStockGraphicsPipelines(t *testing.T) {
	d, _ := warpWindow(t, 64, 64)
	const dir = "../../../editor/editor_embedded_content/editor_content/renderer"
	paths, err := filepath.Glob(dir + "/shaders/*.shader")
	if err != nil || len(paths) == 0 {
		t.Fatal("missing stock shaders", err)
	}
	for _, path := range paths {
		raw, err := os.ReadFile(path)
		if err != nil {
			t.Fatal(err)
		}
		var def struct{ VertexSpv, FragmentSpv, GeometrySpv string }
		if err := json.Unmarshal(raw, &def); err != nil {
			t.Fatal(err)
		}
		if def.GeometrySpv != "" || def.VertexSpv == "" || def.FragmentSpv == "" {
			continue
		}
		t.Run(filepath.Base(path), func(t *testing.T) {
			p := Program{DepthOnly: strings.HasPrefix(def.VertexSpv, "depth"), OIT: strings.Contains(path, "transparent")}
			b := Bindings{Textures: map[uint32][]*Texture{}, Cubes: map[uint32]int{}, Buffers: map[uint32][]byte{}}
			for _, name := range []string{def.VertexSpv, def.FragmentSpv} {
				spv, err := os.ReadFile(dir + "/spv/" + name)
				if err != nil {
					t.Fatal(err)
				}
				m, err := spirv.Parse(spv)
				if err != nil {
					t.Fatal(err)
				}
				model := spirv.Fragment
				if name == def.VertexSpv {
					model = spirv.Vertex
				}
				stage, err := m.Reflect("main", model)
				if err != nil {
					t.Fatal(err)
				}
				if model == spirv.Vertex {
					p.VS = dxil.Lookup(spv)
					for _, v := range stage.Inputs {
						if v.Location == nil {
							continue
						}
						format := uint32(2)
						typ := v.Type
						for typ.Element != nil {
							typ = typ.Element
						}
						switch typ.Kind {
						case spirv.Uint:
							format = 3
						case spirv.Int:
							format = 4
						}
						for i := range v.Locations {
							loc := *v.Location + i
							p.Inputs = append(p.Inputs, Input{Location: loc, Format: format, Offset: loc * 16})
						}
					}
				} else {
					p.PS = dxil.Lookup(spv)
				}
				for _, r := range stage.Descriptors {
					switch r.Kind {
					case spirv.StorageBuffer:
						b.Buffers[r.Binding] = nil
					case spirv.CombinedImageSampler, spirv.InputAttachment:
						if r.Image.Dim == "Cube" {
							b.Cubes[r.Binding] = int(r.Count)
						} else {
							b.Textures[r.Binding] = make([]*Texture, r.Count)
						}
					}
				}
			}
			k, err := d.graphics.keyFor(&p, b)
			if err != nil {
				t.Fatal(err)
			}
			if _, err := d.graphicsPipeline(&k, &p); err != nil {
				t.Fatal(err)
			}
		})
	}
}
