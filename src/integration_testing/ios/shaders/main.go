// Build single-sampler variants in the test bundle only. The simulator
// cannot use Metal texture arrays, even when the hardware supports them.
package main

import (
	"encoding/json"
	"os"
	"path/filepath"

	"kaijuengine.com/rendering"
	"kaijuengine.com/rendering/shaderbuild"
)

func check(err error) {
	if err != nil {
		panic(err)
	}
}

func main() {
	out := os.Args[1]
	const stock = "editor/editor_embedded_content/editor_content/renderer/src"
	for _, name := range []string{"basic", "combine"} {
		path := filepath.Join(out, name+".shader")
		raw, err := os.ReadFile(path)
		check(err)
		var shader rendering.ShaderData
		check(json.Unmarshal(raw, &shader))
		shader.FragmentFlags = "-I" + stock
		shader, bins, err := shaderbuild.Build(shader, func(stage string) string {
			if stage == shader.Fragment {
				return filepath.Join("integration_testing/ios/shaders", stage)
			}
			return filepath.Join(stock, stage)
		})
		check(err)
		for _, stage := range shaderbuild.Stages(&shader) {
			if code, ok := bins[stage.Name]; ok {
				check(os.WriteFile(filepath.Join(out, *stage.SPV), code, 0644))
			}
		}
		raw, err = json.Marshal(shader)
		check(err)
		check(os.WriteFile(path, raw, 0644))
	}
}
