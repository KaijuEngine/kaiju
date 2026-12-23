// Copied into the disposable compiler checkout by dedicated.py.
package materialbuild

import (
	"bytes"
	"encoding/json"
	"testing"

	"kaijuengine.com/rendering"
	vc "kaijuengine.com/rendering/vulkan_const"
)

func TestDedicatedReceiver(t *testing.T) {
	opt := Options{ID: "dedicated", IncludeDir: renderer + "/src", PBR: true, CastShadows: true, Picking: true}
	data, err := Build(t.Context(), testSurface(), opt)
	if err != nil {
		t.Fatal(err)
	}
	raw, err := json.Marshal(data)
	if err != nil {
		t.Fatal(err)
	}
	var saved rendering.MaterialData
	if err := json.Unmarshal(raw, &saved); err != nil {
		t.Fatal(err)
	}
	p := saved.Program
	if p.ProbeRemap == nil || p.ProbeLookup == nil {
		t.Fatal("missing variant")
	}
	if !bytes.Equal(p.ProbeRemap.Vertex, p.ProbeLookup.Vertex) || bytes.Equal(p.Surface.Vertex, p.ProbeLookup.Vertex) ||
		bytes.Equal(p.ProbeRemap.Fragment, p.ProbeLookup.Fragment) {
		t.Fatal("wrong shader variant")
	}
	for i, m := range []rendering.MaterialModule{p.Surface, *p.ProbeRemap, *p.ProbeLookup} {
		p.Surface = m
		if err := saved.ValidateProgram(); err != nil {
			t.Fatal(err)
		}
		verifyModule(t, m, saved.RenderPass, saved.ShaderPipeline)
		sd := m.Shader.Compile()
		if (sd.DescriptorCount(12, vc.DescriptorTypeStorageBuffer) == 1) != (i != 0) ||
			(sd.DescriptorCount(13, vc.DescriptorTypeCombinedImageSampler) == 1) != (i == 2) ||
			sd.DescriptorCount(2, vc.DescriptorTypeCombinedImageSampler) != rendering.MaxLocalLights ||
			sd.DescriptorCount(3, vc.DescriptorTypeCombinedImageSampler) != rendering.MaxLocalLights {
			t.Fatalf("wrong layout in variant %d", i)
		}
	}
}
