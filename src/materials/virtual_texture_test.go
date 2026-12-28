package materials

import (
	"strings"
	"testing"
)

func TestVirtualTextureSampler(t *testing.T) {
	doc := meshFixture()
	if _, err := compileOK(t, doc).Emit(RendererGLSL{VirtualSamples: []VirtualSample{{Slot: 0}}}); err == nil {
		t.Fatal("interpolated vertex read accepted a page-streamed binding")
	}
	for i, node := range doc.Nodes {
		if node.ID == "w" {
			doc.Nodes[i] = Apply("w", "mul", "v", "t")
		}
	}
	p := compileOK(t, doc)
	samples := []VirtualSample{{Slot: 0, UDIMCols: 2, UDIMRows: 3}, {Slot: 1, Nearest: true}}
	for _, target := range []RendererGLSL{
		{VirtualSamples: samples, VirtualFeedback: true, PBR: true},
		{VirtualSamples: samples, Blend: "masked", Shadow: true},
		{VirtualSamples: samples, Blend: "masked", Picking: true},
		{VirtualSamples: samples, Blend: "transparent"},
	} {
		sources, err := p.Emit(target)
		if err != nil {
			t.Fatal(err)
		}
		for _, source := range sources {
			hasWrites := strings.Contains(source.Code, "atomicExchange")
			if hasWrites != (target.VirtualFeedback && source.Stage == Fragment) || !strings.Contains(source.Code, "#define SAMPLER_COUNT 6") {
				t.Fatalf("unexpected %s feedback or sampler layout", source.Stage)
			}
			if source.Stage == Fragment && !target.coverageOnly() {
				for _, expected := range []string{"dFdx(", "dFdy(", "decodeColor(kaijuVirtualSample(textures[0], textures[2], textures[3]", "kaijuVirtualSample(textures[1], textures[4], textures[5]", "vec2(2.0, 3.0)", "if (tableSize.x > 1)", "dx /= grid;", "dy /= grid;"} {
					if !strings.Contains(source.Code, expected) {
						t.Errorf("missing %s", expected)
					}
				}
			}
			validateRendererModule(t, source)
		}
	}
	for _, invalid := range [][]VirtualSample{{{Slot: 2}}, {{Slot: -1}}, {{Slot: 1}, {Slot: 1}}} {
		if _, err := p.Emit(RendererGLSL{VirtualSamples: invalid}); err == nil {
			t.Fatal("invalid sampler layout accepted", invalid)
		}
	}
}
