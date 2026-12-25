// Copyright (c) 2015-present Brent Farris. MIT License.
package rendering

import (
	"os"
	"runtime"
	"testing"
	"unsafe"
	"weak"

	"kaijuengine.com/rendering/spirv"
)

func TestStationaryTilePipeline(t *testing.T) {
	prefix := os.Getenv("KAIJU_GI_TILE_MODULES")
	if prefix == "" {
		t.Skip("set KAIJU_GI_TILE_MODULES to the cooked pair's path prefix")
	}
	tilePassOptions(t)
	p := tilePassFixture(t)
	defer runtime.KeepAlive(p)
	read := func(stage string) []byte {
		b, err := os.ReadFile(prefix + stage + ".spv")
		if err != nil {
			t.Fatal(err)
		}
		return b
	}
	v, f := read("Vertex"), read("Fragment")
	d := ShaderData{Name: "tile"}
	if err := ReflectShader(&d, map[string][]byte{"Vertex": v, "Fragment": f}); err != nil {
		t.Fatal(err)
	}
	s := NewShader(d.Compile())
	s.pipelineInfo = new(ShaderPipelineDataCompiled)
	s.renderPass = weak.Make(p)
	s.RenderId.tileReader = spirv.TileReader(v, f)
	s.RenderId.graphicsPipeline.Handle = unsafe.Pointer(new(int))
	check := func(want bool) {
		t.Helper()
		id, shadow := stationaryPipeline(s, v, f)
		if (id != 0) != want || shadow {
			t.Fatalf("stationary pipeline %d shadow=%v want=%v inputs=%v", id, shadow, want, s.data.drawInputs)
		}
	}
	check(true)
	s.RenderId.tileReader = false
	check(false)
	s.RenderId.tileReader = true
	s.data.drawInputs[0].binding = 14
	check(false)
	s.data.drawInputs[0].binding = 15
	p.drawInputs = nil
	check(false)
}
