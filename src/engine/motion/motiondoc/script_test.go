package motiondoc

import (
	"os"
	"testing"

	"kaijuengine.com/automation/scripting"
)

// Isolate the cost of a fresh, sandboxed frame and its shape conversion
// from tessellation, upload and drawing. Exercise actual MCP compositions.
func BenchmarkProceduralFrame(b *testing.B) {
	for _, shot := range []struct {
		name, source string
		start        float64
	}{
		{"Harmonics", "harmonics", 0},
		{"Opening", "showcase", 0},
		{"Chart", "showcase", 8},
		{"Wireframe", "showcase", 16},
	} {
		b.Run(shot.name, func(b *testing.B) {
			data, err := os.ReadFile("../../../../docs/examples/automation/motion-" + shot.source + ".lua")
			if err != nil {
				b.Fatal(err)
			}
			const bindings = `kaiju={motion={draw=function(d) drawing=d end, seek=function() end}}`
			src, _, err := scripting.Run(b.Context(), string(data)+"\nreturn drawing", bindings, nil)
			if err != nil {
				b.Fatal(err)
			}
			c, err := Build(src.(map[string]any))
			if err != nil {
				b.Fatal(err)
			}
			defer c.Close()
			if _, err := c.AtTime(shot.start); err != nil {
				b.Fatal(err)
			}
			b.ReportAllocs()
			i := 0
			for b.Loop() {
				if _, err := c.AtTime(shot.start + float64(i%120)/30); err != nil {
					b.Fatal(err)
				}
				i++
			}
		})
	}
}
