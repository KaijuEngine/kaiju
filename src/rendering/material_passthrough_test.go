// Copyright (c) 2015-present Brent Farris. MIT License.

package rendering

import (
	"encoding/json"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"testing"

	"kaijuengine.com/rendering/gpu_enums"
	"kaijuengine.com/rendering/spirv"
	vk "kaijuengine.com/rendering/vulkan"
)

func TestMaterialPassthroughSelection(t *testing.T) {
	var p GPUPhysicalDevice
	p.Properties = GPUPhysicalDeviceProperties{VendorID: 0x1002, DeviceID: 0x164e, DriverVersion: vk.MakeVersion(2, 0, 331)}
	p.Features.GeometryShader = true
	s := Shader{pipelineInfo: &ShaderPipelineDataCompiled{}}
	s.pipelineInfo.InputAssembly.Topology = gpu_enums.PrimitiveTopologyTriangleList
	s.data.modules = &materialModules{opaqueDepth: true}
	if p.needsMaterialPassthrough(&s) != (runtime.GOOS == "windows") {
		t.Fatal("wrong platform selection")
	}
	for _, field := range []*uint32{&p.Properties.VendorID, &p.Properties.DeviceID, &p.Properties.DriverVersion} {
		*field++
		if p.needsMaterialPassthrough(&s) {
			t.Fatal("unrelated GPU or driver selected")
		}
		*field--
	}
	s.data.Geometry = "custom.geom.spv"
	if p.needsMaterialPassthrough(&s) {
		t.Fatal("replacing an existing geometry shader")
	}
	s.data.Geometry = ""
	s.data.modules.opaqueDepth = false
	if p.needsMaterialPassthrough(&s) {
		t.Fatal("non-surface program selected")
	}
}

func TestMaterialPassthroughInterface(t *testing.T) {
	for _, name := range []string{"Nocturne", "Marble", "Treasure"} {
		t.Run(name, func(t *testing.T) {
			data, err := os.ReadFile("../../docs/examples/velvet/Content/Looks/" + name + ".material")
			if err != nil {
				t.Fatal(err)
			}
			var material MaterialData
			if err := json.Unmarshal(data, &material); err != nil {
				t.Fatal(err)
			}
			vertex := material.Program.Surface.Vertex
			m, err := spirv.Parse(vertex)
			if err != nil {
				t.Fatal(err)
			}
			if m.TrianglePassthrough(4) != nil {
				t.Fatal("generated a partial interface")
			}
			code := m.TrianglePassthrough(128)
			geometry, err := reflectStage("Geometry", spirv.Geometry, code)
			if err != nil {
				t.Fatal(err)
			}
			vs, err := reflectStage("Vertex", spirv.Vertex, vertex)
			if err != nil {
				t.Fatal(err)
			}
			for _, out := range vs.Layouts {
				if out.Source != "out" {
					continue
				}
				var input, output bool
				for _, v := range geometry.Layouts {
					if v.Location == out.Location && v.Type == out.Type && v.Flat == out.Flat {
						input = input || v.Source == "in"
						output = output || v.Source == "out"
					}
				}
				if !input || !output {
					t.Fatalf("missing passthrough for location %d (%s)", out.Location, out.Type)
				}
			}
			if tool, err := exec.LookPath("spirv-val"); err == nil {
				path := filepath.Join(t.TempDir(), "pass.geom.spv")
				if err := os.WriteFile(path, code, 0600); err != nil {
					t.Fatal(err)
				}
				if log, err := exec.Command(tool, "--target-env", "vulkan1.0", path).CombinedOutput(); err != nil {
					t.Fatalf("%v: %s", err, log)
				}
			}
		})
	}
}
